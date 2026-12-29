// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yatianxu/GameSeal/internal/config"
)

func TestInspectToolchainAndGodotKeyGen(t *testing.T) {
	dir := t.TempDir()
	// Simulate a Godot project with encrypted PCK preset and GDMaim installed.
	_ = os.WriteFile(filepath.Join(dir, "project.godot"), []byte("config_version=5\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "export_presets.cfg"), []byte("[preset.0]\nencrypt_pck=true\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "addons", "gdmaim"), 0o755)

	cfg := config.Default("godot-demo", "godot")
	rep := InspectToolchain(context.Background(), dir, &cfg)
	if rep.Engine != "godot" || len(rep.BuiltinLibraries) != 6 || len(rep.ExternalWheels) != 4 {
		t.Fatalf("unexpected toolchain report: engine=%s libs=%d wheels=%d", rep.Engine, len(rep.BuiltinLibraries), len(rep.ExternalWheels))
	}
	foundGDMaim := false
	for _, w := range rep.ExternalWheels {
		if w.ID == "gdmaim" && w.Active {
			foundGDMaim = true
		}
	}
	if !foundGDMaim {
		t.Fatalf("expected gdmaim+PCK wheel to be active: %+v", rep.ExternalWheels)
	}

	key, snippet, err := GenerateGodotPCKKey()
	if err != nil || len(key) != 64 || snippet == "" {
		t.Fatalf("unexpected godot key: len=%d err=%v", len(key), err)
	}
}
