// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package staging

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/exitcode"
)

func writeSampleTexture(t *testing.T, path string) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for y := range 256 {
		for x := range 256 {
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
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestWALApplyRestoreZeroPollutionAndConflictGuard(t *testing.T) {
	dir := t.TempDir()
	if _, err := config.Init(dir, "wal-game", "unity"); err != nil {
		t.Fatal(err)
	}

	texPath := filepath.Join(dir, "Assets", "Textures", "hero.png")
	metaPath := texPath + ".meta"
	jsonPath := filepath.Join(dir, "Assets", "Config", "balance.json")

	origTex := writeSampleTexture(t, texPath)
	origMeta := []byte("fileFormatVersion: 2\nguid: 0123456789abcdef\n")
	if err := os.WriteFile(metaPath, origMeta, 0o644); err != nil {
		t.Fatal(err)
	}

	// Build a JSON with >= 20 floats so Channel A activates cleanly.
	items := make([]map[string]any, 20)
	for i := range 20 {
		items[i] = map[string]any{"id": i + 1, "speed": 2.5 + float64(i)*0.13, "rate": 0.15 + float64(i)*0.017}
	}
	origJSON, _ := json.MarshalIndent(map[string]any{"items": items}, "", "  ")
	if err := os.MkdirAll(filepath.Dir(jsonPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, origJSON, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Apply WAL staging.
	res, err := ApplyWithOptions(dir, ApplyOptions{BuildID: "test-b1", GitCommit: "abc1234"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ProtectedImages != 1 || res.CanaryFiles != 1 {
		t.Fatalf("unexpected apply result: %+v", res)
	}
	if _, err := os.Stat(res.EvidencePath); err != nil {
		t.Fatalf("evidence.seal not created: %v", err)
	}

	// Double apply must fail with exit code 4 (StagingLocked).
	if _, err := ApplyWithOptions(dir, ApplyOptions{BuildID: "test-b2"}); exitcode.Of(err) != exitcode.StagingLocked {
		t.Fatalf("second apply want exit 4, got %v", err)
	}

	// Unity .meta MUST remain byte-identical.
	gotMeta, _ := os.ReadFile(metaPath)
	if !bytes.Equal(gotMeta, origMeta) {
		t.Fatal(".meta file was touched!")
	}

	// Status should report APPLIED & dirty.
	st, err := GetStatus(dir)
	if err != nil || !st.Dirty || st.State != StateApplied {
		t.Fatalf("unexpected status: %+v err=%v", st, err)
	}

	// 2. Simulate developer manual edit during build -> Restore must NOT overwrite!
	manualEdit := []byte(`{"manual": true}`)
	if err := os.WriteFile(jsonPath, manualEdit, 0o644); err != nil {
		t.Fatal(err)
	}
	r1, err := RestoreWithOptions(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r1.Conflicts) != 1 || !strings.HasSuffix(r1.Conflicts[0], "balance.json") {
		t.Fatalf("expected conflict on balance.json, got %+v", r1)
	}
	curJSON, _ := os.ReadFile(jsonPath)
	if !bytes.Equal(curJSON, manualEdit) {
		t.Fatal("manual edit was overwritten despite conflict protection")
	}

	// 3. Force restore recovers 100% original bytes and removes staging dir.
	r2, err := RestoreWithOptions(dir, true)
	if err != nil || len(r2.Conflicts) != 0 {
		t.Fatalf("force restore failed: %+v err=%v", r2, err)
	}
	gotTex, _ := os.ReadFile(texPath)
	gotJSON, _ := os.ReadFile(jsonPath)
	if !bytes.Equal(gotTex, origTex) || !bytes.Equal(gotJSON, origJSON) {
		t.Fatal("restored workspace does not match originals byte-for-byte")
	}
	if st, _ := GetStatus(dir); st.Dirty || st.State != StateClean {
		t.Fatalf("expected CLEAN after restore, got %+v", st)
	}

	// 4. Second restore is idempotent.
	r3, err := RestoreWithOptions(dir, false)
	if err != nil || r3.WasDirty {
		t.Fatalf("idempotent restore failed: %+v err=%v", r3, err)
	}
}
