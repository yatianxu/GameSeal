// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package watermark

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
)

const (
	blockSize      = 8
	tilePeriod     = 16 // T = 16 blocks = 128px periodic tile
	codewordBits   = rsN * 8
	minDim         = 128
	minUniqueColor = 64
	minAlpha       = 250
	minVariance    = 12.0
	defaultMinPSNR = 38.0
)

// Mid-frequency symmetric DCT-II coefficient pair (resilient to JPEG 75-85).
const (
	dctU1, dctV1 = 3, 2
	dctU2, dctV2 = 2, 3
)

var (
	basis1 [8][8]float64
	basis2 [8][8]float64
	// diffBasis = basis1 - basis2, precomputed for exact spatial-domain updates.
	diffBasis [8][8]float64

	strengthTiers = []float64{18.0, 14.0, 10.0, 7.0}

	skipSuffixes = []string{
		"_normal", "_nrm", "_norm",
		"_mask", "_metallic", "_roughness", "_ao", "_orm",
		"_height", "_bump",
	}
)

func init() {
	for y := range 8 {
		for x := range 8 {
			basis1[y][x] = dctBasis(dctU1, dctV1, x, y)
			basis2[y][x] = dctBasis(dctU2, dctV2, x, y)
			diffBasis[y][x] = basis1[y][x] - basis2[y][x]
		}
	}
}

func dctBasis(u, v, x, y int) float64 {
	cu := 0.5
	if u == 0 {
		cu = math.Sqrt(0.125)
	}
	cv := 0.5
	if v == 0 {
		cv = math.Sqrt(0.125)
	}
	return cu * cv *
		math.Cos(float64(2*x+1)*float64(u)*math.Pi/16.0) *
		math.Cos(float64(2*y+1)*float64(v)*math.Pi/16.0)
}

// BuiltinProvider implements PRD §4.2: pure-Go 8x8 DCT + RS(16,8) blind
// watermark with the 4-layer game texture guard, 64-phase anti-crop search,
// and automatic PSNR step-down.
type BuiltinProvider struct{}

// NewBuiltinProvider returns the default pure-Go watermark provider.
func NewBuiltinProvider() *BuiltinProvider { return &BuiltinProvider{} }

// Name returns the canonical provider name recorded in evidence.seal.
func (*BuiltinProvider) Name() string { return "builtin-dct" }

type tileMap struct {
	bitIdx [tilePeriod][tilePeriod]int
	pol    [tilePeriod][tilePeriod]float64
}

func buildTileMap(kWM []byte) tileMap {
	var tm tileMap
	const cells = tilePeriod * tilePeriod // 256 cells -> each of 128 bits appears exactly twice
	order := make([]int, cells)
	for i := range cells {
		order[i] = i % codewordBits
	}
	var nonce [12]byte
	copy(nonce[:], "gs-dct-v1")
	stream, err := crypto.NewStream(kWM, nonce)
	if err == nil {
		for i := cells - 1; i > 0; i-- {
			j := stream.Intn(i + 1)
			order[i], order[j] = order[j], order[i]
		}
	}

	var buf [8]byte
	for ty := range tilePeriod {
		for tx := range tilePeriod {
			tm.bitIdx[ty][tx] = order[ty*tilePeriod+tx]
			binary.BigEndian.PutUint32(buf[0:4], uint32(tx)) //nolint:gosec // tile index in [0,15]
			binary.BigEndian.PutUint32(buf[4:8], uint32(ty)) //nolint:gosec // tile index in [0,15]
			mac := crypto.HMACSHA256(kWM, []byte("dct-pol/v1/"), buf[:])
			if mac[0]&1 == 0 {
				tm.pol[ty][tx] = 1.0
			} else {
				tm.pol[ty][tx] = -1.0
			}
		}
	}
	return tm
}

// CheckTextureGuard runs Layers 1 & 2 (naming, tangent-space normal map
// heuristic, min dimensions, pixel-art unique color count).
func CheckTextureGuard(img image.Image, relPath string) GuardReason {
	if relPath != "" {
		base := strings.ToLower(filepath.Base(relPath))
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		for _, suf := range skipSuffixes {
			if strings.HasSuffix(stem, suf) {
				return GuardNameOrMask
			}
		}
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < minDim || h < minDim {
		return GuardSmallOrPixelArt
	}

	colors := make(map[uint32]struct{}, minUniqueColor+1)
	opaque := 0
	normalLike := 0

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < minAlpha {
				continue
			}
			opaque++
			if len(colors) < minUniqueColor {
				rgb := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
				colors[rgb] = struct{}{}
			}
			if c.B > 200 && c.R >= 96 && c.R <= 160 && c.G >= 96 && c.G <= 160 {
				normalLike++
			}
		}
	}

	if opaque == 0 {
		return GuardAlphaInsufficient
	}
	if float64(normalLike)/float64(opaque) > 0.70 {
		return GuardNormalMapHeuristic
	}
	if len(colors) < minUniqueColor {
		return GuardSmallOrPixelArt
	}
	return GuardNone
}

// Embed injects the 64-bit payload (RS(16,8)-encoded to 128 bits) into src.
func (p *BuiltinProvider) Embed(src image.Image, relPath string, opts EmbedOptions) (EmbedResult, error) {
	if len(opts.KeyWM) != 32 {
		return EmbedResult{}, errors.New("watermark: K_wm must be 32 bytes")
	}
	rawPayload, err := opts.Payload.Encode()
	if err != nil {
		return EmbedResult{}, err
	}

	if reason := CheckTextureGuard(src, relPath); reason != GuardNone {
		return EmbedResult{Image: src, Skipped: true, GuardReason: reason}, nil
	}

	cw := RSEncode(rawPayload)
	var bits [codewordBits]float64
	for i := range codewordBits {
		if (cw[i/8]>>(7-(i%8)))&1 == 1 {
			bits[i] = 1.0
		} else {
			bits[i] = -1.0
		}
	}

	minPSNR := opts.MinPSNR
	if minPSNR <= 0 {
		minPSNR = defaultMinPSNR
	}
	tiers := strengthTiers
	if opts.Strength > 0 {
		tiers = []float64{opts.Strength, opts.Strength * 0.75, opts.Strength * 0.55}
	}

	tm := buildTileMap(opts.KeyWM)
	srcNRGBA := toNRGBA(src)

	var bestImg *image.NRGBA
	bestPSNR := 0.0
	bestBlocks := 0

	for _, strength := range tiers {
		out, blocks, psnr := embedAtStrength(srcNRGBA, tm, bits, strength)
		if blocks == 0 {
			return EmbedResult{Image: src, Skipped: true, GuardReason: GuardSmoothTexture}, nil
		}
		bestImg, bestPSNR, bestBlocks = out, psnr, blocks
		if psnr >= minPSNR {
			return EmbedResult{
				Image:      out,
				Skipped:    false,
				PSNR:       psnr,
				BlocksUsed: blocks,
			}, nil
		}
	}

	return EmbedResult{
		Image:      bestImg,
		Skipped:    false,
		PSNR:       bestPSNR,
		BlocksUsed: bestBlocks,
	}, nil
}

func embedAtStrength(src *image.NRGBA, tm tileMap, bits [codewordBits]float64, strength float64) (*image.NRGBA, int, float64) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	copy(dst.Pix, src.Pix)

	bxCount := w / blockSize
	byCount := h / blockSize
	blocksUsed := 0
	maxDelta := strength * 1.4

	for by := range byCount {
		ty := by % tilePeriod
		y0 := by * blockSize
		for bx := range bxCount {
			tx := bx % tilePeriod
			x0 := bx * blockSize

			var yBlock [8][8]float64
			if !loadValidBlock(src, x0, y0, &yBlock) {
				continue
			}

			bitSign := bits[tm.bitIdx[ty][tx]] * tm.pol[ty][tx]
			c1, c2 := dctPair(yBlock)
			diff := bitSign * (c1 - c2)
			if diff < strength {
				delta := (strength - diff) * 0.55
				if delta > maxDelta {
					delta = maxDelta
				}
				scale := bitSign * delta
				for dy := range 8 {
					rowOff := (y0 + dy) * dst.Stride
					for dx := range 8 {
						adj := scale * diffBasis[dy][dx]
						off := rowOff + (x0+dx)*4
						dst.Pix[off+0] = clampByte(float64(src.Pix[off+0]) + adj)
						dst.Pix[off+1] = clampByte(float64(src.Pix[off+1]) + adj)
						dst.Pix[off+2] = clampByte(float64(src.Pix[off+2]) + adj)
						// Alpha channel is untouched (Layer 3 zero pollution).
						dst.Pix[off+3] = src.Pix[off+3]
					}
				}
			}
			blocksUsed++
		}
	}

	return dst, blocksUsed, ComputePSNR(src, dst)
}

// Extract performs blind extraction with 64-phase pixel alignment search and
// periodic tile-offset search, surviving arbitrary unaligned crops and JPEG
// recompression (PRD §4.2).
func (p *BuiltinProvider) Extract(suspect image.Image, opts ExtractOptions) (ExtractResult, error) {
	if len(opts.KeyWM) != 32 {
		return ExtractResult{}, errors.New("watermark: K_wm must be 32 bytes")
	}
	img := toNRGBA(suspect)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w < 16 || h < 16 {
		return ExtractResult{Provider: p.Name()}, nil
	}

	tm := buildTileMap(opts.KeyWM)
	// Fast path: check (0, 0) phase first before full 64-phase search.
	type phase struct{ px, py int }
	phases := make([]phase, 0, 64)
	phases = append(phases, phase{0, 0})
	for py := range blockSize {
		for px := range blockSize {
			if px == 0 && py == 0 {
				continue
			}
			phases = append(phases, phase{px, py})
		}
	}

	var best ExtractResult
	best.Provider = p.Name()

	for _, ph := range phases {
		res, ok := extractAtPhase(img, tm, ph.px, ph.py, opts.ExpectedAuthorTag)
		if !ok {
			continue
		}
		res.Provider = p.Name()
		if !best.Matched || res.Confidence > best.Confidence {
			best = res
		}
		// High-confidence exact hit at (0,0) with expected author tag can return immediately.
		if ph.px == 0 && ph.py == 0 && res.ECCFixed == 0 && res.Confidence >= 0.85 &&
			(opts.ExpectedAuthorTag == 0 || res.Payload.AuthorTag == opts.ExpectedAuthorTag) {
			return best, nil
		}
	}
	return best, nil
}

func extractAtPhase(img *image.NRGBA, tm tileMap, px, py int, expectedAuthor uint32) (ExtractResult, bool) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	bxCount := (w - px) / blockSize
	byCount := (h - py) / blockSize
	if bxCount < 1 || byCount < 1 {
		return ExtractResult{}, false
	}

	// Accumulate signed differential DCT scores modulo T into a TxT grid.
	var gridScore [tilePeriod][tilePeriod]float64
	var gridCount [tilePeriod][tilePeriod]int
	const clip = 28.0

	for by := range byCount {
		gy := by % tilePeriod
		y0 := py + by*blockSize
		for bx := range bxCount {
			gx := bx % tilePeriod
			x0 := px + bx*blockSize
			var yBlock [8][8]float64
			if !loadValidBlock(img, x0, y0, &yBlock) {
				continue
			}
			c1, c2 := dctPair(yBlock)
			d := c1 - c2
			if d > clip {
				d = clip
			} else if d < -clip {
				d = -clip
			}
			gridScore[gy][gx] += d
			gridCount[gy][gx]++
		}
	}

	var best ExtractResult
	// Try tile offset (0,0) first, then all TxT shifts for arbitrary block crops.
	for oy := range tilePeriod {
		for ox := range tilePeriod {
			var votes [codewordBits]float64
			var counts [codewordBits]int
			for gy := range tilePeriod {
				ty := (gy + oy) % tilePeriod
				for gx := range tilePeriod {
					if gridCount[gy][gx] == 0 {
						continue
					}
					tx := (gx + ox) % tilePeriod
					idx := tm.bitIdx[ty][tx]
					votes[idx] += gridScore[gy][gx] * tm.pol[ty][tx]
					counts[idx] += gridCount[gy][gx]
				}
			}

			var cw [rsN]byte
			covered := 0
			for i := range codewordBits {
				if counts[i] > 0 {
					covered++
				}
				if votes[i] > 0 {
					cw[i/8] |= 1 << (7 - (i % 8))
				}
			}
			if covered < codewordBits/2 {
				continue
			}

			data, fixed, err := RSDecode(cw)
			if err != nil {
				continue
			}
			payload, err := Decode(data)
			if err != nil {
				continue
			}
			if expectedAuthor != 0 && payload.AuthorTag != expectedAuthor {
				continue
			}

			// Compute confidence from bit agreement with re-encoded valid codeword.
			cleanCW := RSEncode(data)
			agree := 0
			for i := range codewordBits {
				if counts[i] == 0 {
					continue
				}
				wantOne := (cleanCW[i/8]>>(7-(i%8)))&1 == 1
				gotOne := votes[i] > 0
				if wantOne == gotOne {
					agree++
				}
			}
			conf := float64(agree) / float64(covered)
			// Penalize heavily corrected codewords slightly to prefer exact phase.
			score := conf - float64(fixed)*0.04
			if !best.Matched || score > best.Confidence {
				best = ExtractResult{
					Matched:    true,
					Payload:    payload,
					Confidence: math.Max(0, math.Min(1, score)),
					PhaseX:     px,
					PhaseY:     py,
					ECCFixed:   fixed,
				}
			}
		}
	}

	return best, best.Matched
}

// loadValidBlock reads luminance Y for an 8x8 block; returns false if Layer 3
// (any alpha < 250) or Layer 4 (variance < 12.0) rejects the block.
func loadValidBlock(img *image.NRGBA, x0, y0 int, out *[8][8]float64) bool {
	sum := 0.0
	sumSq := 0.0
	for dy := range 8 {
		rowOff := (y0 + dy) * img.Stride
		for dx := range 8 {
			off := rowOff + (x0+dx)*4
			if img.Pix[off+3] < minAlpha {
				return false
			}
			y := 0.299*float64(img.Pix[off+0]) +
				0.587*float64(img.Pix[off+1]) +
				0.114*float64(img.Pix[off+2])
			out[dy][dx] = y
			sum += y
			sumSq += y * y
		}
	}
	mean := sum / 64.0
	variance := sumSq/64.0 - mean*mean
	return variance >= minVariance
}

func dctPair(blk [8][8]float64) (float64, float64) {
	c1, c2 := 0.0, 0.0
	for y := range 8 {
		for x := range 8 {
			v := blk[y][x]
			c1 += v * basis1[y][x]
			c2 += v * basis2[y][x]
		}
	}
	return c1, c2
}

// ComputePSNR calculates RGB PSNR (dB) between two same-sized images.
func ComputePSNR(a, b image.Image) float64 {
	na := toNRGBA(a)
	nb := toNRGBA(b)
	w, h := na.Bounds().Dx(), na.Bounds().Dy()
	if w != nb.Bounds().Dx() || h != nb.Bounds().Dy() || w == 0 || h == 0 {
		return 0
	}
	var sumSq float64
	for y := range h {
		rowA := y * na.Stride
		rowB := y * nb.Stride
		for x := range w {
			oa := rowA + x*4
			ob := rowB + x*4
			for ch := range 3 {
				d := float64(na.Pix[oa+ch]) - float64(nb.Pix[ob+ch])
				sumSq += d * d
			}
		}
	}
	mse := sumSq / float64(w*h*3)
	if mse <= 1e-12 {
		return 99.99
	}
	return 10.0 * math.Log10((255.0*255.0)/mse)
}

// DiffHeatmap produces an amplified RGB difference heatmap (default gain=20.0
// for the Web UI Watermark Lab, PRD §6).
func DiffHeatmap(orig, modified image.Image, gain float64) *image.NRGBA {
	if gain <= 0 {
		gain = 20.0
	}
	na := toNRGBA(orig)
	nb := toNRGBA(modified)
	w, h := na.Bounds().Dx(), na.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		rowA := y * na.Stride
		rowB := y * nb.Stride
		rowO := y * out.Stride
		for x := range w {
			oa := rowA + x*4
			ob := rowB + x*4
			oo := rowO + x*4
			dr := math.Abs(float64(na.Pix[oa+0]) - float64(nb.Pix[ob+0]))
			dg := math.Abs(float64(na.Pix[oa+1]) - float64(nb.Pix[ob+1]))
			db := math.Abs(float64(na.Pix[oa+2]) - float64(nb.Pix[ob+2]))
			mag := math.Min(255.0, ((dr+dg+db)/3.0)*gain)
			// Thermal palette: deep slate -> cyan -> amber -> crimson.
			r, g, bVal := heatColor(mag / 255.0)
			out.Pix[oo+0] = r
			out.Pix[oo+1] = g
			out.Pix[oo+2] = bVal
			out.Pix[oo+3] = 255
		}
	}
	return out
}

func heatColor(t float64) (byte, byte, byte) {
	if t <= 0.01 {
		return 15, 23, 42
	}
	if t < 0.33 {
		u := t / 0.33
		return clampByte(15 + u*20), clampByte(23 + u*175), clampByte(42 + u*188)
	}
	if t < 0.66 {
		u := (t - 0.33) / 0.33
		return clampByte(35 + u*210), clampByte(198 - u*40), clampByte(230 - u*210)
	}
	u := (t - 0.66) / 0.34
	return clampByte(245 + u*10), clampByte(158 - u*120), clampByte(20 + u*30)
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Bounds().Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			dst.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return dst
}

func clampByte(v float64) byte {
	r := math.Round(v)
	if r < 0 {
		return 0
	}
	if r > 255 {
		return 255
	}
	return byte(r)
}
