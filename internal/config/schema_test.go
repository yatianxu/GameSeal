// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/exitcode"
)

// All tests operate exclusively inside t.TempDir() so the repository is
// never written to (see CONTRIBUTING.md "测试卫生").

func TestInitCreatesFiles(t *testing.T) {
	t.Setenv(crypto.EnvSecret, "")
	dir := t.TempDir()
	res, err := Init(dir, "my-game", "unity")
	if err != nil {
		t.Fatal(err)
	}
	if !res.KeyCreated {
		t.Fatal("expected key to be created")
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(res.KeyPath)
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("key perm = %o", st.Mode().Perm())
		}
	}
	gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	for _, e := range GitignoreEntries {
		if !strings.Contains(string(gi), e) {
			t.Errorf(".gitignore missing %q", e)
		}
	}
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
}

func TestInitIsNotDestructive(t *testing.T) {
	t.Setenv(crypto.EnvSecret, "")
	dir := t.TempDir()
	if _, err := Init(dir, "my-game", "godot"); err != nil {
		t.Fatal(err)
	}
	key1, _ := os.ReadFile(filepath.Join(dir, KeyFileName))
	_, err := Init(dir, "my-game", "godot")
	if exitcode.Of(err) != exitcode.Usage {
		t.Fatalf("second init should fail with usage, got %v", err)
	}
	os.Remove(filepath.Join(dir, FileName))
	res, err := Init(dir, "my-game", "godot")
	if err != nil {
		t.Fatal(err)
	}
	key2, _ := os.ReadFile(filepath.Join(dir, KeyFileName))
	if res.KeyCreated || string(key1) != string(key2) {
		t.Fatal("existing key must never be overwritten")
	}
	if len(res.GitignoreAdded) != 0 {
		t.Fatalf("gitignore update must be idempotent, added %v", res.GitignoreAdded)
	}
}

func TestLoadKeyRejectsLoosePerms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions only")
	}
	t.Setenv(crypto.EnvSecret, "")
	dir := t.TempDir()
	k, _ := crypto.GenerateKey(nil)
	os.WriteFile(filepath.Join(dir, KeyFileName), []byte(k.Encode()), 0o644)
	if _, err := LoadKey(dir); exitcode.Of(err) != exitcode.Key {
		t.Fatalf("want exit 3, got %v", err)
	}
}

func TestValidate(t *testing.T) {
	bad := Default("X", "cocos")
	if exitcode.Of(bad.Validate()) != exitcode.Usage {
		t.Fatal("expected usage error")
	}
}
