// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"strings"

	"github.com/yatianxu/GameSeal/internal/core/audit"
)

// EngineAdapter integrates a game engine (Unity IL2CPP/Obfuz, Godot PCK/GDMaim)
// without linking engine or GPL code into the GameSeal binary.
type EngineAdapter interface {
	// Name returns the canonical engine identifier ("unity", "godot").
	Name() string
	// Detect reports whether dir looks like a project for this engine.
	Detect(dir string) bool
	// AuditConfig runs engine-specific security and obfuscation checks.
	AuditConfig(ctx context.Context, projectDir string) ([]audit.Finding, error)
}

// ExternalTool describes an out-of-process CLI provider (e.g. Obfuz, GDMaim,
// blind_watermark, Mist/Glaze). License isolation is enforced by strictly
// invoking external binaries via subprocesses rather than linking them.
type ExternalTool struct {
	Name       string
	Executable string
	License    string // informational metadata (e.g. "MIT", "GPL-3.0 (isolated subprocess)")
	MinVersion string
}

// SanitizedEnv removes GameSeal secret environment variables from base before
// launching any external adapter or provider subprocess. Private keys must
// never cross the process boundary to third-party tools.
func SanitizedEnv(base []string) []string {
	out := make([]string, 0, len(base))
	for _, kv := range base {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		upper := strings.ToUpper(key)
		if upper == "GAMESEAL_SECRET" || strings.HasPrefix(upper, "GAMESEAL_KEY") {
			continue
		}
		out = append(out, kv)
	}
	return out
}
