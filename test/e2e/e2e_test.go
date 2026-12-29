// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

//go:build e2e

// Package e2e drives the real gameseal binary as a black box.
//
// Anti-pollution rules enforced here (see CONTRIBUTING.md "测试卫生"):
//   - the binary is built into a temp dir, never into the repo;
//   - fixtures under testdata/ are READ-ONLY: each test copies them into
//     t.TempDir() and works on the copy;
//   - HOME / XDG dirs / GAMESEAL_SECRET are redirected per test;
//   - TestMain hashes testdata/ before and after the run and fails the suite
//     if a single byte changed.
package e2e

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/evidence"
)

var bin string

const fixtures = "testdata"

func TestMain(m *testing.M) {
	before, err := hashTree(fixtures)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hash fixtures:", err)
		os.Exit(1)
	}

	tmp, err := os.MkdirTemp("", "gameseal-e2e-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = filepath.Join(tmp, "gameseal")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-trimpath", "-o", bin, "../../cmd/gameseal")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}

	code := m.Run()
	os.RemoveAll(tmp)

	after, err := hashTree(fixtures)
	if err != nil || after != before {
		fmt.Fprintf(os.Stderr, "FAIL: e2e polluted %s/ (before=%s after=%s err=%v)\n", fixtures, before, after, err)
		code = 1
	}
	os.Exit(code)
}

// sandbox copies a fixture project into an isolated temp dir and returns it.
func sandbox(t *testing.T, fixture string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "project")
	src := filepath.Join(fixtures, fixture)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

type envelope struct {
	OK       bool            `json:"ok"`
	Command  string          `json:"command"`
	ExitCode int             `json:"exit_code"`
	Data     json.RawMessage `json:"data"`
	Warnings []string        `json:"warnings"`
	Error    *string         `json:"error"`
}

// run executes the binary with an isolated environment.
func run(t *testing.T, dir string, extraEnv []string, args ...string) (envelope, int, string) {
	t.Helper()
	home := t.TempDir()
	cmd := exec.Command(bin, append([]string{"--json", "-C", dir}, args...)...)
	cmd.Dir = dir
	cmd.Env = append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home, "USERPROFILE=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"GAMESEAL_SECRET=",
	}, extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	var env envelope
	if jerr := json.Unmarshal(stdout.Bytes(), &env); jerr != nil {
		t.Fatalf("invalid JSON envelope: %v\nstdout=%s\nstderr=%s", jerr, stdout.String(), stderr.String())
	}
	if env.ExitCode != code {
		t.Fatalf("envelope exit_code %d != process exit %d", env.ExitCode, code)
	}
	return env, code, stdout.String()
}

func TestVersion(t *testing.T) {
	env, code, _ := run(t, t.TempDir(), nil, "version")
	if code != 0 || !env.OK || env.Command != "version" {
		t.Fatalf("unexpected: code=%d env=%+v", code, env)
	}
}

func TestInitFlow(t *testing.T) {
	dir := sandbox(t, "generic_project")
	env, code, out := run(t, dir, nil, "init", "--project-id", "e2e-game", "--engine", "unity")
	if code != 0 || !env.OK {
		t.Fatalf("init failed: %s", out)
	}
	keyBytes, err := os.ReadFile(filepath.Join(dir, ".gameseal.key"))
	if err != nil {
		t.Fatal(err)
	}
	secret := strings.TrimSpace(string(keyBytes))
	if strings.Contains(out, secret) || strings.Contains(out, "gsk_v1_") {
		t.Fatal("init output leaked key material")
	}
	gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	for _, want := range []string{".gameseal.key", ".gameseal-staging/"} {
		if !strings.Contains(string(gi), want) {
			t.Errorf(".gitignore missing %s", want)
		}
	}
	// Pre-existing user rules must be preserved.
	if !strings.Contains(string(gi), "Library/") {
		t.Error("existing .gitignore content was lost")
	}

	// Second init must refuse and keep the key intact.
	_, code, _ = run(t, dir, nil, "init", "--project-id", "e2e-game")
	if code != 2 {
		t.Fatalf("second init: want exit 2, got %d", code)
	}
	again, _ := os.ReadFile(filepath.Join(dir, ".gameseal.key"))
	if !bytes.Equal(again, keyBytes) {
		t.Fatal("key overwritten")
	}
}

func TestUsageErrorExitCode(t *testing.T) {
	_, code, _ := run(t, t.TempDir(), nil, "init")
	if code != 2 {
		t.Fatalf("missing --project-id: want exit 2, got %d", code)
	}
}

func TestStageStatusClean(t *testing.T) {
	dir := sandbox(t, "generic_project")
	env, code, _ := run(t, dir, nil, "stage", "status")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var s struct {
		State string `json:"state"`
		Dirty bool   `json:"dirty"`
	}
	json.Unmarshal(env.Data, &s)
	if s.State != "CLEAN" || s.Dirty {
		t.Fatalf("unexpected status %+v", s)
	}
}

// TestSourceTreeUntouched asserts that read-only commands never modify the
// project, the core promise of "源工程零污染".
func TestSourceTreeUntouched(t *testing.T) {
	dir := sandbox(t, "generic_project")
	before, _ := hashTree(dir)
	for _, args := range [][]string{{"version"}, {"stage", "status"}, {"audit", "."}, {"verify", "."}} {
		run(t, dir, nil, args...)
	}
	after, _ := hashTree(dir)
	if before != after {
		t.Fatal("read-only commands modified the project tree")
	}
}

func TestSealCheckAndInspect(t *testing.T) {
	dir := t.TempDir()
	mk, err := crypto.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	kSeal, err := mk.Derive("e2e-seal-proj", crypto.PurposeSeal)
	if err != nil {
		t.Fatal(err)
	}
	sealEnv, err := evidence.Seal(kSeal, "e2e-seal-proj", "b-001", time.Now().UTC(), evidence.Payload{
		GitCommit:      "abc1234",
		KeyFingerprint: mk.Fingerprint(),
		BuildTag:       9,
		Assets: []evidence.AssetRecord{{
			RelPath:  "Assets/hero.png",
			AssetTag: 1,
			Provider: "builtin-dct",
		}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sealPath := filepath.Join(dir, "evidence_b-001.seal")
	b, _ := json.MarshalIndent(sealEnv, "", "  ")
	if err := os.WriteFile(sealPath, b, 0o600); err != nil {
		t.Fatal(err)
	}

	// Public check without key must succeed (public_ok=true, aead_verified=false).
	env, code, out := run(t, dir, nil, "seal", "check", sealPath)
	if code != 0 || !env.OK || !strings.Contains(out, `"public_ok": true`) || !strings.Contains(out, `"aead_verified": false`) {
		t.Fatalf("public seal check failed: code=%d out=%s", code, out)
	}

	// Inspect without key must fail with exit code 3 (Key).
	_, code, _ = run(t, dir, nil, "seal", "inspect", sealPath)
	if code != 3 {
		t.Fatalf("inspect without key: want exit 3, got %d", code)
	}

	// Check & inspect with GAMESEAL_SECRET must verify AEAD and never leak raw key.
	secretEnv := []string{"GAMESEAL_SECRET=" + mk.Encode()}
	env, code, out = run(t, dir, secretEnv, "seal", "check", sealPath)
	if code != 0 || !env.OK || !strings.Contains(out, `"aead_verified": true`) {
		t.Fatalf("AEAD seal check failed: code=%d out=%s", code, out)
	}
	env, code, out = run(t, dir, secretEnv, "seal", "inspect", sealPath)
	if code != 0 || !env.OK || !strings.Contains(out, "Assets/hero.png") {
		t.Fatalf("seal inspect failed: code=%d out=%s", code, out)
	}
	if strings.Contains(out, "gsk_v1_") {
		t.Fatalf("seal inspect leaked raw key: %s", out)
	}
}

// TestClosedLoopProtectAttackVerifyRestore validates the full Phase 1 v0.1
// acceptance criterion: init -> stage apply -> simulate renamed JPEG+unaligned
// crop + AI-renamed JSON -> stage restore (byte-exact zero pollution) -> verify
// high-confidence hit + HTML evidence report export.
func TestClosedLoopProtectAttackVerifyRestore(t *testing.T) {
	dir := sandbox(t, "generic_project")

	// 1. Seed a rich 256x256 texture, Unity .meta sidecar, and 24-unit float JSON.
	texPath := filepath.Join(dir, "Assets", "Textures", "boss.png")
	metaPath := texPath + ".meta"
	jsonPath := filepath.Join(dir, "Assets", "Config", "balance.json")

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
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(texPath), 0o755); err != nil {
		t.Fatal(err)
	}
	origTex := pngBuf.Bytes()
	if err := os.WriteFile(texPath, origTex, 0o644); err != nil {
		t.Fatal(err)
	}
	origMeta := []byte("fileFormatVersion: 2\nguid: 0011223344556677\n")
	if err := os.WriteFile(metaPath, origMeta, 0o644); err != nil {
		t.Fatal(err)
	}

	units := make([]map[string]any, 24)
	for i := range 24 {
		units[i] = map[string]any{
			"id":          1000 + i,
			"move_speed":  3.1415 + float64(i)*0.17,
			"crit_chance": 0.1234 + float64(i)*0.013,
			"armor_mult":  1.4567 + float64(i)*0.09,
		}
	}
	origJSON, _ := json.MarshalIndent(map[string]any{"units": units}, "", "  ")
	if err := os.WriteFile(jsonPath, origJSON, 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Init + Stage Apply.
	if _, code, out := run(t, dir, nil, "init", "--project-id", "closed-loop-game", "--engine", "unity"); code != 0 {
		t.Fatalf("init failed: %s", out)
	}
	env, code, out := run(t, dir, nil, "stage", "apply", "--build-id", "rel-001", "--commit", "deadbeef")
	if code != 0 || !env.OK {
		t.Fatalf("stage apply failed: code=%d out=%s", code, out)
	}

	// 3. Simulate attacker ripping assets from staged build:
	//    - Renamed JPEG Q80 + unaligned (17,23) cropped screenshot of texture
	//    - AI-renamed JSON schema keys
	suspectDir := filepath.Join(t.TempDir(), "suspect_pirate_game")
	if err := os.MkdirAll(suspectDir, 0o755); err != nil {
		t.Fatal(err)
	}

	wmBytes, err := os.ReadFile(texPath)
	if err != nil {
		t.Fatal(err)
	}
	wmImg, err := png.Decode(bytes.NewReader(wmBytes))
	if err != nil {
		t.Fatal(err)
	}
	cropped := image.NewNRGBA(image.Rect(0, 0, 210, 204))
	for y := range 204 {
		for x := range 210 {
			cropped.Set(x, y, wmImg.At(17+x, 23+y))
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, cropped, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(suspectDir, "completely_renamed_art.jpg"), jpgBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	wmJSON, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	aiRenamedJSON := strings.NewReplacer(
		`"units"`, `"enemies_rewritten"`,
		`"move_speed"`, `"velocity_val"`,
		`"crit_chance"`, `"luck_prob"`,
		`"armor_mult"`, `"shield_factor"`,
	).Replace(string(wmJSON))
	if err := os.WriteFile(filepath.Join(suspectDir, "ai_rewritten_config.json"), []byte(aiRenamedJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Stage Restore -> verify 100% byte-exact zero source pollution.
	if _, code, out := run(t, dir, nil, "stage", "restore"); code != 0 {
		t.Fatalf("stage restore failed: code=%d out=%s", code, out)
	}
	gotTex, _ := os.ReadFile(texPath)
	gotMeta, _ := os.ReadFile(metaPath)
	gotJSON, _ := os.ReadFile(jsonPath)
	if !bytes.Equal(gotTex, origTex) || !bytes.Equal(gotMeta, origMeta) || !bytes.Equal(gotJSON, origJSON) {
		t.Fatal("source files were not restored byte-for-byte after stage restore")
	}

	// 5. Forensic Verify against suspect pirate build + HTML report export.
	reportPath := filepath.Join(t.TempDir(), "forensics.html")
	env, code, out = run(t, dir, nil, "verify", suspectDir, "--report-html", reportPath)
	if code != 0 || !env.OK {
		t.Fatalf("verify failed: code=%d out=%s", code, out)
	}
	var vrep struct {
		TotalFiles   int `json:"total_files"`
		MatchedFiles int `json:"matched_files"`
	}
	_ = json.Unmarshal(env.Data, &vrep)
	if vrep.TotalFiles != 2 || vrep.MatchedFiles != 2 {
		t.Fatalf("expected 2/2 forensic hits (renamed cropped JPEG + AI-renamed JSON), got %+v\nout=%s", vrep, out)
	}
	htmlBytes, err := os.ReadFile(reportPath)
	if err != nil || !strings.Contains(string(htmlBytes), "MATCHED") || strings.Contains(string(htmlBytes), "gsk_v1_") {
		t.Fatalf("invalid or leaky HTML report: err=%v", err)
	}

	// 6. Innocent file must return exit code 20 (ForensicsNoHit).
	innocentDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(innocentDir, "clean.json"), origJSON, 0o644)
	if _, code, _ := run(t, dir, nil, "verify", innocentDir); code != 20 {
		t.Fatalf("innocent verify: want exit 20, got %d", code)
	}

	// 7. Audit blocking leak must return exit code 10 (AuditBlocked).
	leakyBuild := t.TempDir()
	_ = os.WriteFile(filepath.Join(leakyBuild, "Game.pdb"), []byte("debug"), 0o644)
	if _, code, _ := run(t, dir, nil, "audit", leakyBuild); code != 10 {
		t.Fatalf("leaky audit: want exit 10, got %d", code)
	}
}

// TestDoctorProtectAndWrapGuaranteedRestore validates the new indie-dev UX
// commands: `doctor`, non-destructive `protect` (dir + zip + heatmap), and
// `wrap` (guaranteed byte-exact restore on BOTH success and build failure).
func TestDoctorProtectAndWrapGuaranteedRestore(t *testing.T) {
	dir := sandbox(t, "generic_project")

	// Seed a 256x256 texture + 20-unit float JSON.
	texPath := filepath.Join(dir, "Assets", "Textures", "hero.png")
	jsonPath := filepath.Join(dir, "Assets", "Config", "stats.json")
	if err := os.MkdirAll(filepath.Dir(texPath), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for y := range 256 {
		for x := range 256 {
			v := math.Sin(float64(x)*0.13+float64(y)*0.09)*52 + 128
			w := math.Cos(float64(x)*0.21-float64(y)*0.17)*44 + 122
			img.SetNRGBA(x, y, color.NRGBA{
				R: byte(math.Max(0, math.Min(255, v))),
				G: byte(math.Max(0, math.Min(255, w))),
				B: 118,
				A: 255,
			})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	origTex := pngBuf.Bytes()
	if err := os.WriteFile(texPath, origTex, 0o644); err != nil {
		t.Fatal(err)
	}
	units := make([]map[string]any, 20)
	for i := range 20 {
		units[i] = map[string]any{
			"hp":    100.25 + float64(i)*7.5,
			"speed": 3.25 + float64(i)*0.15,
		}
	}
	origJSON, _ := json.MarshalIndent(map[string]any{"units": units}, "", "  ")
	if err := os.WriteFile(jsonPath, origJSON, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, code, out := run(t, dir, nil, "init", "--project-id", "ux-loop-game", "--engine", "godot"); code != 0 {
		t.Fatalf("init failed: %s", out)
	}

	// 1. `gameseal doctor --json` must report built-in libs, 4 external wheels, and Godot packaging guide.
	env, code, out := run(t, dir, nil, "doctor")
	if code != 0 || !env.OK {
		t.Fatalf("doctor failed: code=%d out=%s", code, out)
	}
	for _, needle := range []string{"Obfuz", "GDMaim", "blind_watermark", "Mist / Glaze", "gameseal wrap"} {
		if !strings.Contains(out, needle) {
			t.Fatalf("doctor output missing %q: %s", needle, out)
		}
	}

	// 2. `gameseal protect` to directory AND to .zip must never modify originals,
	//    and exported assets must verify with high confidence.
	outDir := filepath.Join(t.TempDir(), "protected_dir")
	env, code, out = run(t, dir, nil, "protect", filepath.Join(dir, "Assets"), "-o", outDir, "--heatmap", "--build-id", "exp-01")
	if code != 0 || !env.OK {
		t.Fatalf("protect dir failed: code=%d out=%s", code, out)
	}
	gotTex, _ := os.ReadFile(texPath)
	gotJSON, _ := os.ReadFile(jsonPath)
	if !bytes.Equal(gotTex, origTex) || !bytes.Equal(gotJSON, origJSON) {
		t.Fatal("protect modified original source files")
	}
	if _, err := os.Stat(filepath.Join(outDir, "evidence_exp-01.seal")); err != nil {
		t.Fatalf("missing exported seal in outDir: %v", err)
	}
	// Verify exported protected texture & JSON against the exported evidence seal.
	env, code, out = run(t, dir, nil, "verify", outDir, "--seal", filepath.Join(outDir, "evidence_exp-01.seal"))
	if code != 0 || !env.OK {
		t.Fatalf("verify on protect output failed: code=%d out=%s", code, out)
	}

	outZip := filepath.Join(t.TempDir(), "protected.zip")
	if _, code, out := run(t, dir, nil, "protect", filepath.Join(dir, "Assets"), "-o", outZip, "--build-id", "exp-02"); code != 0 {
		t.Fatalf("protect zip failed: code=%d out=%s", code, out)
	}
	if st, err := os.Stat(outZip); err != nil || st.Size() < 100 {
		t.Fatalf("expected non-empty zip at %s: err=%v", outZip, err)
	}

	// 3. `gameseal wrap` with succeeding command -> sees staged (watermarked) files during build, restores byte-exact afterward.
	copiedDuringBuild := filepath.Join(t.TempDir(), "built_hero.png")
	shellCmd := "cp"
	shellArgs := []string{"wrap", "--build-id", "wrap-ok", "--skip-audit", "--", shellCmd, texPath, copiedDuringBuild}
	if runtime.GOOS == "windows" {
		shellArgs = []string{"wrap", "--build-id", "wrap-ok", "--skip-audit", "--", "cmd", "/c", "copy", "/Y", texPath, copiedDuringBuild}
	}
	env, code, out = run(t, dir, nil, shellArgs...)
	if code != 0 || !env.OK {
		t.Fatalf("wrap success failed: code=%d out=%s", code, out)
	}
	builtTex, err := os.ReadFile(copiedDuringBuild)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(builtTex, origTex) {
		t.Fatal("wrapped build command should have seen watermarked texture, not unmodified original")
	}
	afterTex, _ := os.ReadFile(texPath)
	if !bytes.Equal(afterTex, origTex) {
		t.Fatal("source texture was not restored byte-for-byte after wrap")
	}

	// 4. `gameseal wrap` with FAILING build command -> non-zero exit, STILL restores source files and returns CLEAN!
	failArgs := []string{"wrap", "--build-id", "wrap-fail", "--skip-audit", "--", "sh", "-c", "exit 7"}
	if runtime.GOOS == "windows" {
		failArgs = []string{"wrap", "--build-id", "wrap-fail", "--skip-audit", "--", "cmd", "/c", "exit", "7"}
	}
	_, code, out = run(t, dir, nil, failArgs...)
	if code == 0 {
		t.Fatalf("expected non-zero exit when wrapped build command fails, got 0: %s", out)
	}
	afterFailTex, _ := os.ReadFile(texPath)
	afterFailJSON, _ := os.ReadFile(jsonPath)
	if !bytes.Equal(afterFailTex, origTex) || !bytes.Equal(afterFailJSON, origJSON) {
		t.Fatal("source files were NOT restored after failed wrap command")
	}
	env, code, _ = run(t, dir, nil, "stage", "status")
	if code != 0 || !strings.Contains(string(env.Data), `"CLEAN"`) {
		t.Fatalf("expected CLEAN staging state after failed wrap, got %s", string(env.Data))
	}
}

// hashTree returns a stable digest of every path + content under root.
func hashTree(root string) (string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		paths = append(paths, p)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		rel, _ := filepath.Rel(root, p)
		fmt.Fprintf(h, "%s\x00", filepath.ToSlash(rel))
		if st, _ := os.Stat(p); st != nil && st.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return "", err
			}
			h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
