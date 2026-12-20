package main

import (
	"bytes"
	"embed"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

//go:embed assets/sounds/*.wav
var assetFS embed.FS

const (
	// coverMaxSide caps decoded cover resolution (px on longer side).
	// Cards render at ~200x300 DIP (up to ~400x600 physical px on high-DPI),
	// so 480px stays sharp while shrinking oversized covers by 6x-30x.
	coverMaxSide = 480

	// coverCacheLimit bounds total compressed cover bytes kept in RAM.
	// Released bitmaps keep only compressed bytes on CPU (~25-60 KB each).
	coverCacheLimit      = 12 << 20
	coverCacheMaxEntries = 64

	// backdropMaxSide is the max dimension of pre-blurred ambient cover backdrops.
	// Stretched with hardware bilinear filtering, 128px (~35-45 KB) looks smooth
	// at high blur radii while eliminating multi-megabyte full-window D3D11 blur targets.
	backdropMaxSide  = 128
	backdropCacheMax = 8

	// coverReleaseDelay waits past initial GPU texture upload before dropping CPU RGBA pixels.
	coverReleaseDelay = 500 * time.Millisecond

	// heapTidyDelay returns transient image-decode heap peaks to the OS once decoding settles.
	heapTidyDelay          = 3 * time.Second
	heapTidyPixelThreshold = 2 << 20

	missingCoverTTL = 5 * time.Second
)

type coverEntry struct {
	src  ui.ImageSource
	size int
	used time.Time
}

type backdropKey struct {
	path   string
	radius int
}

type backdropEntry struct {
	src  *ui.Bitmap
	used time.Time
}

var (
	uiLoopActive atomic.Bool

	coverMu      sync.Mutex
	coverCache   = make(map[string]*coverEntry)
	coverGone    = make(map[string]weak.Pointer[coverEntry])
	coverMissing = make(map[string]time.Time)
	coverBytes   int

	backdropMu    sync.Mutex
	backdropCache = make(map[backdropKey]*backdropEntry)

	tidyMu            sync.Mutex
	tidyDecodedPixels int
	tidyTimer         *time.Timer

	fontOnce   sync.Once
	fontFamily string
)

// resolveCoverPath resolves a cover_file entry from data.json.
// Relative paths (e.g. "covers/game-01.jpg") are resolved relative to roha's directory.
func resolveCoverPath(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if filepath.IsAbs(ref) || isWindowsDrivePathLoose(ref) {
		return hostPath(ref)
	}
	return filepath.Join(appDataDir(), filepath.FromSlash(ref))
}

func isWindowsDrivePathLoose(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z'))
}

// invalidateCover drops cached cover and pre-blurred backdrop entries for ref.
func invalidateCover(ref string) {
	full := resolveCoverPath(ref)
	if full == "" {
		return
	}
	coverMu.Lock()
	if e, ok := coverCache[full]; ok {
		coverBytes -= e.size
		delete(coverCache, full)
	}
	delete(coverGone, full)
	delete(coverMissing, full)
	coverMu.Unlock()

	backdropMu.Lock()
	for k := range backdropCache {
		if k.path == full {
			delete(backdropCache, k)
		}
	}
	backdropMu.Unlock()
}

// clearAllAssetCaches clears cover and backdrop caches (used in tests).
func clearAllAssetCaches() {
	coverMu.Lock()
	clear(coverCache)
	clear(coverGone)
	clear(coverMissing)
	coverBytes = 0
	coverMu.Unlock()

	backdropMu.Lock()
	clear(backdropCache)
	backdropMu.Unlock()
}

// coverImage loads a game cover from disk with bounded LRU caching, automatic
// downscaling of oversized source images, and GPU-only pixel retention.
func coverImage(ref string) ui.ImageSource {
	full := resolveCoverPath(ref)
	if full == "" {
		return nil
	}
	now := time.Now()

	coverMu.Lock()
	if e, ok := coverCache[full]; ok {
		e.used = now
		coverMu.Unlock()
		return e.src
	}
	if w, ok := coverGone[full]; ok {
		if e := w.Value(); e != nil {
			delete(coverGone, full)
			e.used = now
			putCoverLocked(full, e)
			coverMu.Unlock()
			return e.src
		}
		delete(coverGone, full)
	}
	if until, ok := coverMissing[full]; ok && now.Before(until) {
		coverMu.Unlock()
		return nil
	}
	coverMu.Unlock()

	data, err := os.ReadFile(full)
	if err != nil {
		coverMu.Lock()
		coverMissing[full] = now.Add(missingCoverTTL)
		coverMu.Unlock()
		return nil
	}

	src, keptBytes, decodedPixels, err := decodeCompactCover(data, coverMaxSide)
	if err != nil {
		coverMu.Lock()
		coverMissing[full] = now.Add(missingCoverTTL)
		coverMu.Unlock()
		return nil
	}

	entry := &coverEntry{
		src:  src,
		size: keptBytes,
		used: now,
	}

	coverMu.Lock()
	delete(coverMissing, full)
	putCoverLocked(full, entry)
	coverMu.Unlock()

	if bmp, ok := src.(*ui.Bitmap); ok {
		scheduleReleasePixels(bmp)
	}
	scheduleHeapTidy(decodedPixels)
	return src
}

func putCoverLocked(key string, e *coverEntry) {
	if prev, ok := coverCache[key]; ok {
		coverBytes -= prev.size
	}
	coverCache[key] = e
	coverBytes += e.size

	if coverBytes <= coverCacheLimit && len(coverCache) <= coverCacheMaxEntries {
		return
	}
	for k, p := range coverGone {
		if p.Value() == nil {
			delete(coverGone, k)
		}
	}
	keys := make([]string, 0, len(coverCache))
	for k := range coverCache {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return coverCache[a].used.Compare(coverCache[b].used)
	})
	targetBytes := coverCacheLimit * 3 / 4
	targetCount := coverCacheMaxEntries * 3 / 4
	for _, k := range keys {
		if coverBytes <= targetBytes && len(coverCache) <= targetCount {
			break
		}
		if k == key {
			continue
		}
		ev := coverCache[k]
		delete(coverCache, k)
		coverBytes -= ev.size
		coverGone[k] = weak.Make(ev)
	}
}

func decodeCompactCover(data []byte, maxSide int) (ui.ImageSource, int, int, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		if svg, serr := ui.ParseSVG(data); serr == nil {
			if w, h := ui.ImageSize(svg); w > 0 && h > 0 {
				return svg, len(data), 0, nil
			}
		}
		return nil, 0, 0, err
	}

	sz := img.Bounds().Size()
	decodedPixels := sz.X * sz.Y

	if maxSide > 0 && max(sz.X, sz.Y) > maxSide {
		if compact, serr := shrinkCoverBytes(img, maxSide); serr == nil {
			if bmp, berr := ui.DecodeBitmap(compact); berr == nil {
				return bmp, len(compact), decodedPixels, nil
			}
		}
	}

	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		// MyGo 1.0 DecodeBitmap accepts PNG, JPEG and GIF; re-encode WebP/BMP so ReleasePixels works.
		if compact, serr := shrinkCoverBytes(img, max(sz.X, sz.Y)); serr == nil {
			if bmp2, berr := ui.DecodeBitmap(compact); berr == nil {
				return bmp2, len(compact), decodedPixels, nil
			}
		}
		return ui.NewBitmap(img), len(data), decodedPixels, nil
	}
	return bmp, len(data), decodedPixels, nil
}

func shrinkCoverBytes(img image.Image, maxSide int) ([]byte, error) {
	small := scaleImageToMaxSide(img, maxSide, true)
	var buf bytes.Buffer
	if isOpaqueImage(small) {
		if err := jpeg.Encode(&buf, small, &jpeg.Options{Quality: 90}); err != nil {
			return nil, err
		}
	} else {
		if err := png.Encode(&buf, small); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func scaleImageToMaxSide(img image.Image, maxSide int, highQuality bool) *image.RGBA {
	sz := img.Bounds().Size()
	w, h := sz.X, sz.Y
	if w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	if max(w, h) > maxSide {
		if w >= h {
			h = max(h*maxSide/w, 1)
			w = maxSide
		} else {
			w = max(w*maxSide/h, 1)
			h = maxSide
		}
	}

	// Iteratively halve huge images first so CatmullRom stays fast and alias-free.
	cur := img
	curSz := sz
	for max(curSz.X, curSz.Y) >= 4*max(w, h) {
		half := image.NewRGBA(image.Rect(0, 0, max(curSz.X/2, 1), max(curSz.Y/2, 1)))
		draw.ApproxBiLinear.Scale(half, half.Bounds(), cur, cur.Bounds(), draw.Src, nil)
		cur = half
		curSz = half.Bounds().Size()
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if highQuality {
		draw.CatmullRom.Scale(dst, dst.Bounds(), cur, cur.Bounds(), draw.Src, nil)
	} else {
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), cur, cur.Bounds(), draw.Src, nil)
	}
	return dst
}

func isOpaqueImage(img *image.RGBA) bool {
	pix := img.Pix
	for i := 3; i < len(pix); i += 4 {
		if pix[i] != 255 {
			return false
		}
	}
	return true
}

func backdropBoxRadius(blurRadius float64) int {
	r := int(math.Round(blurRadius / 7.0))
	if r < 1 {
		r = 1
	}
	if r > 8 {
		r = 8
	}
	return r
}

// backdropImage returns a lightweight pre-blurred cover bitmap sized for ambient
// full-window backgrounds, avoiding full-screen real-time GPU backdrop blur targets.
func backdropImage(ref string, blurRadius float64) ui.ImageSource {
	full := resolveCoverPath(ref)
	if full == "" {
		return nil
	}
	r := backdropBoxRadius(blurRadius)
	key := backdropKey{path: full, radius: r}
	now := time.Now()

	backdropMu.Lock()
	if e, ok := backdropCache[key]; ok {
		e.used = now
		backdropMu.Unlock()
		return e.src
	}
	backdropMu.Unlock()

	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	sz := img.Bounds().Size()
	blurred := makeBlurredBackdrop(img, backdropMaxSide, r)
	bmp := ui.NewBitmap(blurred)

	backdropMu.Lock()
	backdropCache[key] = &backdropEntry{src: bmp, used: now}
	if len(backdropCache) > backdropCacheMax {
		var oldestKey backdropKey
		var oldestTime time.Time
		first := true
		for k, v := range backdropCache {
			if k == key {
				continue
			}
			if first || v.used.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.used
				first = false
			}
		}
		if !first {
			delete(backdropCache, oldestKey)
		}
	}
	backdropMu.Unlock()

	scheduleHeapTidy(sz.X * sz.Y)
	return bmp
}

// makeBlurredBackdrop scales img down to maxSide and runs 3 separable sliding-window
// box-blur passes (approximating a smooth Gaussian blur) with subtle ambient vibrancy.
func makeBlurredBackdrop(img image.Image, maxSide, radius int) *image.RGBA {
	small := scaleImageToMaxSide(img, maxSide, false)
	w, h := small.Bounds().Dx(), small.Bounds().Dy()
	n := w * h
	px := make([][3]float32, n)
	tmp := make([][3]float32, n)

	for i := range n {
		r := float32(small.Pix[4*i])
		g := float32(small.Pix[4*i+1])
		b := float32(small.Pix[4*i+2])
		// Subtle ambient vibrancy lift so the frosted background stays luminous.
		l := 0.299*r + 0.587*g + 0.114*b
		px[i] = [3]float32{
			clamp255f(l + (r-l)*1.12),
			clamp255f(l + (g-l)*1.12),
			clamp255f(l + (b-l)*1.12),
		}
	}

	for range 3 {
		boxBlurSeparable(px, tmp, w, h, radius)
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, c := range px {
		out.Pix[4*i] = uint8(clamp255f(c[0]) + 0.5)
		out.Pix[4*i+1] = uint8(clamp255f(c[1]) + 0.5)
		out.Pix[4*i+2] = uint8(clamp255f(c[2]) + 0.5)
		out.Pix[4*i+3] = 255
	}
	return out
}

func boxBlurSeparable(px, tmp [][3]float32, w, h, radius int) {
	if radius <= 0 || w <= 0 || h <= 0 {
		return
	}
	inv := float32(1.0) / float32(2*radius+1)

	// Horizontal pass (O(w*h) sliding window)
	for y := range h {
		row := y * w
		var sr, sg, sb float32
		for k := -radius; k <= radius; k++ {
			c := px[row+clampInt(k, 0, w-1)]
			sr += c[0]
			sg += c[1]
			sb += c[2]
		}
		for x := range w {
			tmp[row+x] = [3]float32{sr * inv, sg * inv, sb * inv}
			rem := px[row+clampInt(x-radius, 0, w-1)]
			add := px[row+clampInt(x+radius+1, 0, w-1)]
			sr += add[0] - rem[0]
			sg += add[1] - rem[1]
			sb += add[2] - rem[2]
		}
	}

	// Vertical pass (O(w*h) sliding window)
	for x := range w {
		var sr, sg, sb float32
		for k := -radius; k <= radius; k++ {
			c := tmp[clampInt(k, 0, h-1)*w+x]
			sr += c[0]
			sg += c[1]
			sb += c[2]
		}
		for y := range h {
			px[y*w+x] = [3]float32{sr * inv, sg * inv, sb * inv}
			rem := tmp[clampInt(y-radius, 0, h-1)*w+x]
			add := tmp[clampInt(y+radius+1, 0, h-1)*w+x]
			sr += add[0] - rem[0]
			sg += add[1] - rem[1]
			sb += add[2] - rem[2]
		}
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clamp255f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func scheduleReleasePixels(bmp *ui.Bitmap) {
	if bmp == nil || !uiLoopActive.Load() {
		return
	}
	time.AfterFunc(coverReleaseDelay, func() {
		if !uiLoopActive.Load() {
			return
		}
		mygo.RunOnMain(bmp.ReleasePixels)
	})
}

func scheduleHeapTidy(pixels int) {
	if pixels <= 0 || !uiLoopActive.Load() {
		return
	}
	tidyMu.Lock()
	defer tidyMu.Unlock()
	tidyDecodedPixels += pixels
	if tidyDecodedPixels < heapTidyPixelThreshold {
		return
	}
	if tidyTimer != nil {
		tidyTimer.Reset(heapTidyDelay)
		return
	}
	var t *time.Timer
	t = time.AfterFunc(heapTidyDelay, func() {
		tidyMu.Lock()
		if tidyTimer != t {
			tidyMu.Unlock()
			return
		}
		tidyTimer = nil
		tidyDecodedPixels = 0
		tidyMu.Unlock()
		if uiLoopActive.Load() {
			debug.FreeOSMemory()
		}
	})
	tidyTimer = t
}

// importCoverToLocal copies a user-picked image into "<roha_dir>/covers/<gameID>.<ext>"
// and returns the portable relative path "covers/<gameID>.<ext>".
func importCoverToLocal(gameID, srcPath string) string {
	srcPath = strings.TrimSpace(srcPath)
	if srcPath == "" {
		return ""
	}
	// Already a portable relative path inside covers/
	if !filepath.IsAbs(srcPath) && !isWindowsDrivePathLoose(srcPath) {
		return filepath.ToSlash(srcPath)
	}
	fsSrc := hostPath(srcPath)
	ext := strings.ToLower(filepath.Ext(fsSrc))
	if ext == "" {
		ext = ".jpg"
	}
	rel := "covers/" + gameID + ext
	dst := filepath.Join(appDataDir(), filepath.FromSlash(rel))

	if filepath.Clean(fsSrc) == filepath.Clean(dst) {
		invalidateCover(dst)
		return rel
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return srcPath
	}
	in, err := os.Open(fsSrc)
	if err != nil {
		return srcPath
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return srcPath
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return srcPath
	}
	if err := out.Close(); err != nil {
		return srcPath
	}
	invalidateCover(dst)
	return rel
}

// loadPreferredFont follows mygo-music's approach:
// On Windows & macOS, leave Theme.Font empty ("") so native DirectWrite / CoreText
// handles Segoe UI + Microsoft YaHei UI / PingFang with native ClearType.
func loadPreferredFont() string {
	fontOnce.Do(func() {
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			fontFamily = ""
			return
		}
		candidates := []string{
			"/mnt/c/Windows/Fonts/msyh.ttc",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansSC-Regular.ttf",
		}
		for _, p := range candidates {
			data, err := os.ReadFile(p)
			if err != nil || len(data) == 0 {
				continue
			}
			if err := ui.RegisterFont(data, "RohaSans"); err == nil {
				fontFamily = "RohaSans"
				return
			}
		}
	})
	return fontFamily
}
