// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package watermark

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"testing"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
)

func syntheticTexture(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Rich multi-frequency texture with >64 colors and variance > 12.
			v1 := math.Sin(float64(x)*0.11+float64(y)*0.07) * 55
			v2 := math.Cos(float64(x)*0.29-float64(y)*0.23) * 40
			v3 := math.Sin(float64(x*y)*0.003) * 30
			r := clampByte(128 + v1 + v2*0.6)
			g := clampByte(120 + v2 + v3*0.7)
			b := clampByte(110 + v3 - v1*0.5)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestRS16_8RoundTripAnd4ByteCorrection(t *testing.T) {
	data := [rsK]byte{0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC, 0xDE, 0xF0}
	cw := RSEncode(data)

	// Zero errors.
	got, fixed, err := RSDecode(cw)
	if err != nil || fixed != 0 || got != data {
		t.Fatalf("clean decode failed: got=%x fixed=%d err=%v", got, fixed, err)
	}

	// Up to 4 arbitrary byte errors across data + parity positions.
	errCases := [][]int{
		{0},
		{0, 15},
		{1, 5, 10},
		{0, 3, 9, 14},
		{2, 7, 11, 15},
	}
	for _, positions := range errCases {
		corrupt := cw
		for idx, p := range positions {
			corrupt[p] ^= byte(0x55 + idx*17)
		}
		got, fixed, err := RSDecode(corrupt)
		if err != nil || fixed != len(positions) || got != data {
			t.Fatalf("positions %v: got=%x fixed=%d err=%v", positions, got, fixed, err)
		}
	}

	// 5 byte errors must be rejected.
	corrupt5 := cw
	for i := range 5 {
		corrupt5[i*3] ^= 0xA5
	}
	if _, _, err := RSDecode(corrupt5); err == nil {
		t.Fatal("5 byte errors should fail RS(16,8)")
	}
}

func TestTextureGuards(t *testing.T) {
	tex := syntheticTexture(256, 256)

	// Layer 1: filename suffix.
	if r := CheckTextureGuard(tex, "Assets/hero_normal.png"); r != GuardNameOrMask {
		t.Fatalf("expected normal suffix guard, got %q", r)
	}
	if r := CheckTextureGuard(tex, "Assets/ui_mask.png"); r != GuardNameOrMask {
		t.Fatalf("expected mask suffix guard, got %q", r)
	}

	// Layer 1: tangent-space normal map heuristic.
	normImg := image.NewNRGBA(image.Rect(0, 0, 160, 160))
	for y := range 160 {
		for x := range 160 {
			normImg.SetNRGBA(x, y, color.NRGBA{
				R: byte(120 + (x % 20)),
				G: byte(120 + (y % 20)),
				B: byte(230 + ((x + y) % 20)),
				A: 255,
			})
		}
	}
	if r := CheckTextureGuard(normImg, "Assets/unnamed.png"); r != GuardNormalMapHeuristic {
		t.Fatalf("expected normal map heuristic guard, got %q", r)
	}

	// Layer 2: small image & pixel art (<64 unique colors).
	small := syntheticTexture(96, 256)
	if r := CheckTextureGuard(small, "Assets/icon.png"); r != GuardSmallOrPixelArt {
		t.Fatalf("expected small image guard, got %q", r)
	}
	pixelArt := image.NewNRGBA(image.Rect(0, 0, 160, 160))
	palette := []color.NRGBA{{20, 20, 20, 255}, {200, 40, 40, 255}, {40, 180, 90, 255}, {240, 220, 60, 255}}
	for y := range 160 {
		for x := range 160 {
			pixelArt.SetNRGBA(x, y, palette[(x/8+y/8)%len(palette)])
		}
	}
	if r := CheckTextureGuard(pixelArt, "Assets/sprite.png"); r != GuardSmallOrPixelArt {
		t.Fatalf("expected pixel art guard, got %q", r)
	}
}

func TestEmbedExtractSurvivesJPEGAndUnalignedCrop(t *testing.T) {
	mk, _ := crypto.GenerateKey(nil)
	kWM, _ := mk.Derive("my-indie-game", crypto.PurposeWatermark)
	kTag, _ := mk.Derive("my-indie-game", crypto.PurposeTag)

	want := Payload{
		Version:   PayloadVersionV1,
		AuthorTag: ComputeAuthorTag(kTag, "my-indie-game"),
		BuildTag:  0x0109,
		AssetTag:  0x0042,
	}

	prov := NewBuiltinProvider()
	src := syntheticTexture(256, 256)

	res, err := prov.Embed(src, "Assets/Textures/hero.png", EmbedOptions{
		KeyWM:   kWM,
		Payload: want,
		MinPSNR: 38.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped {
		t.Fatalf("unexpected skip: %s", res.GuardReason)
	}
	if res.PSNR < 38.0 {
		t.Fatalf("PSNR %.2f dB < 38 dB", res.PSNR)
	}

	// 1. Clean extraction (renamed asset, no filename needed).
	ext, err := prov.Extract(res.Image, ExtractOptions{KeyWM: kWM, ExpectedAuthorTag: want.AuthorTag})
	if err != nil || !ext.Matched || ext.Payload != want {
		t.Fatalf("clean extract failed: matched=%v payload=%+v err=%v", ext.Matched, ext.Payload, err)
	}

	// 2. Survive JPEG quality 80 recompression.
	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, res.Image, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	jpegImg, _, err := DecodeImage(&jpegBuf)
	if err != nil {
		t.Fatal(err)
	}
	extJPEG, err := prov.Extract(jpegImg, ExtractOptions{KeyWM: kWM, ExpectedAuthorTag: want.AuthorTag})
	if err != nil || !extJPEG.Matched || extJPEG.Payload != want {
		t.Fatalf("JPEG Q80 extract failed: matched=%v payload=%+v err=%v", extJPEG.Matched, extJPEG.Payload, err)
	}

	// 3. Survive unaligned crop starting at (19, 27) of size 192x192.
	cropped := image.NewNRGBA(image.Rect(0, 0, 192, 192))
	wmNRGBA := toNRGBA(res.Image)
	for y := range 192 {
		for x := range 192 {
			cropped.SetNRGBA(x, y, wmNRGBA.NRGBAAt(19+x, 27+y))
		}
	}
	extCrop, err := prov.Extract(cropped, ExtractOptions{KeyWM: kWM, ExpectedAuthorTag: want.AuthorTag})
	if err != nil || !extCrop.Matched || extCrop.Payload != want {
		t.Fatalf("unaligned crop extract failed: matched=%v payload=%+v err=%v", extCrop.Matched, extCrop.Payload, err)
	}

	// 4. Heatmap smoke check.
	hm := DiffHeatmap(src, res.Image, 20.0)
	if hm.Bounds().Dx() != 256 || hm.Bounds().Dy() != 256 {
		t.Fatal("heatmap dimensions mismatch")
	}
}

func TestAlphaChannelZeroPollution(t *testing.T) {
	mk, _ := crypto.GenerateKey(nil)
	kWM, _ := mk.Derive("alpha-game", crypto.PurposeWatermark)
	kTag, _ := mk.Derive("alpha-game", crypto.PurposeTag)

	src := syntheticTexture(256, 256)
	// Punch a semi-transparent border around the top-left 32x32 area.
	for y := range 32 {
		for x := range 32 {
			c := src.NRGBAAt(x, y)
			c.A = 128
			src.SetNRGBA(x, y, c)
		}
	}

	prov := NewBuiltinProvider()
	res, err := prov.Embed(src, "Assets/ui.png", EmbedOptions{
		KeyWM: kWM,
		Payload: Payload{
			Version:   PayloadVersionV1,
			AuthorTag: ComputeAuthorTag(kTag, "alpha-game"),
			BuildTag:  1,
			AssetTag:  2,
		},
	})
	if err != nil || res.Skipped {
		t.Fatalf("embed failed: skipped=%v reason=%s err=%v", res.Skipped, res.GuardReason, err)
	}

	out := toNRGBA(res.Image)
	for y := range 256 {
		for x := range 256 {
			a1, a2 := src.NRGBAAt(x, y), out.NRGBAAt(x, y)
			if a1.A != a2.A {
				t.Fatalf("alpha channel modified at (%d,%d): %d -> %d", x, y, a1.A, a2.A)
			}
			if y < 32 && x < 32 && a1 != a2 {
				t.Fatalf("semi-transparent block modified at (%d,%d)", x, y)
			}
		}
	}
}
