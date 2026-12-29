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
	"io"
	"io/fs"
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
