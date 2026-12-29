// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package protect

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/watermark"
)

func makePNG(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v1 := math.Sin(float64(x)*0.11+float64(y)*0.07) * 55
			v2 := math.Cos(float64(x)*0.29-float64(y)*0.23) * 40
			img.SetNRGBA(x, y, color.NRGBA{
				R: byte(math.Max(0, math.Min(255, 128+v1))),
				G: byte(math.Max(0, math.Min(255, 120+v2))),
				B: byte(math.Max(0, math.Min(255, 110+(v1-v2)*0.4))),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestScanProjectAndProtectToZip(t *testing.T) {
	dir := t.TempDir()
	if _, err := config.Init(dir, "protect-game", "unity"); err != nil {
		t.Fatal(err)
	}

	texDir := filepath.Join(dir, "Assets", "Textures")
	cfgDir := filepath.Join(dir, "Assets", "Config")
	_ = os.MkdirAll(texDir, 0o755)
	_ = os.MkdirAll(cfgDir, 0o755)

	heroBytes := makePNG(256, 256)
	smallBytes := makePNG(64, 64)
	_ = os.WriteFile(filepath.Join(texDir, "hero.png"), heroBytes, 0o644)
	_ = os.WriteFile(filepath.Join(texDir, "icon_small.png"), smallBytes, 0o644)

	units := make([]map[string]any, 20)
	for i := range 20 {
		units[i] = map[string]any{"id": i + 1, "speed": 2.5 + float64(i)*0.13, "rate": 0.15 + float64(i)*0.017}
	}
	jsonBytes, _ := json.MarshalIndent(map[string]any{"units": units}, "", "  ")
	_ = os.WriteFile(filepath.Join(cfgDir, "units.json"), jsonBytes, 0o644)

	scan, err := ScanProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if scan.ProtectableImages != 1 || scan.GuardedImages != 1 || scan.CanaryJSONFiles != 1 {
		t.Fatalf("unexpected scan counts: %+v", scan)
	}

	// Preview JSON diff.
	mk, _ := config.LoadKey(dir)
	kCanary, _ := mk.Derive("protect-game", crypto.PurposeCanary)
	kTag, _ := mk.Derive("protect-game", crypto.PurposeTag)
	diff, err := PreviewJSONDiff("units.json", jsonBytes, kCanary, watermark.Payload{
		Version:   watermark.PayloadVersionV1,
		AuthorTag: watermark.ComputeAuthorTag(kTag, "protect-game"),
		BuildTag:  1,
		AssetTag:  1,
	}, false)
	if err != nil || diff.MutatedCount < 16 || !diff.Level2Matched || diff.MaxRelErrorPct >= 0.01 {
		t.Fatalf("unexpected JSON diff: %+v err=%v", diff, err)
	}

	// Standalone non-destructive ZIP export.
	zipPath := filepath.Join(t.TempDir(), "bundle.zip")
	res, err := ProtectPath(filepath.Join(dir, "Assets"), zipPath, Options{
		ProjectDir:     dir,
		IncludeHeatmap: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.ProtectedImages != 1 || res.SkippedImages != 1 || res.CanaryFiles != 1 {
		t.Fatalf("unexpected batch result: %+v", res)
	}

	// Verify ZIP contains protected hero.png, units.json, heatmap, and evidence.seal.
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names[res.SealFile] || !names["manifest-summary.json"] || !names["Textures/hero.png"] || !names["heatmaps/Textures/hero_heatmap20x.png"] {
		t.Fatalf("missing expected ZIP entries: %+v", names)
	}

	// Source hero.png MUST remain 100% untouched.
	afterHero, _ := os.ReadFile(filepath.Join(texDir, "hero.png"))
	if !bytes.Equal(afterHero, heroBytes) {
		t.Fatal("ProtectPath mutated source image!")
	}
}
