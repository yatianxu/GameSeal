// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package audit

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestAuditDetectsLeaksAndPassesCleanDir(t *testing.T) {
	// Clean dir should pass with 0 High findings.
	cleanDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cleanDir, "GameAssembly.dll"), []byte("il2cpp"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(context.Background(), cleanDir, "unity")
	if err != nil {
		t.Fatal(err)
	}
	if rep.HasBlocking() {
		t.Fatalf("clean dir should not block, got %+v", rep.High)
	}

	// Dirty dir with .pdb, unencrypted .pck, and .env must block.
	dirtyDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dirtyDir, "game.pdb"), []byte("symbols"), 0o644)
	_ = os.WriteFile(filepath.Join(dirtyDir, ".env"), []byte("SECRET=1"), 0o600)
	var pck [24]byte
	copy(pck[0:4], "GDPC")
	binary.LittleEndian.PutUint32(pck[4:8], 2)   // v2
	binary.LittleEndian.PutUint32(pck[20:24], 0) // unencrypted flag
	_ = os.WriteFile(filepath.Join(dirtyDir, "game.pck"), pck[:], 0o644)

	rep2, err := Run(context.Background(), dirtyDir, "godot")
	if err != nil {
		t.Fatal(err)
	}
	if !rep2.HasBlocking() || len(rep2.High) < 3 {
		t.Fatalf("expected >= 3 high findings, got %+v", rep2.High)
	}
}
