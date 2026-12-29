// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/yatianxu/GameSeal/internal/core/audit"
)

// GodotAdapter inspects Godot 4.x export presets and GDMaim presence (v0.3).
type GodotAdapter struct{}

func (GodotAdapter) Name() string { return "godot" }

func (GodotAdapter) Detect(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "project.godot"))
	return err == nil
}

func (GodotAdapter) AuditConfig(_ context.Context, projectDir string) ([]audit.Finding, error) {
	var out []audit.Finding
	presetPath := filepath.Join(projectDir, "export_presets.cfg")
	if b, err := os.ReadFile(presetPath); err == nil {
		text := string(b)
		if strings.Contains(text, "encrypt_pck=true") {
			out = append(out, audit.Finding{
				RuleID:   "godot-pck-preset-encrypted",
				Severity: audit.SeverityPass,
				Path:     "export_presets.cfg",
				Message:  "Godot export_presets.cfg enables AES-256 .pck encryption.",
			})
		} else {
			out = append(out, audit.Finding{
				RuleID:      "godot-pck-preset-encrypted",
				Severity:    audit.SeverityHigh,
				Path:        "export_presets.cfg",
				Message:     "Godot export_presets.cfg does not enable encrypt_pck=true.",
				Remediation: "Enable PCK encryption in Export Presets with a custom-compiled export template.",
			})
		}
	}

	if _, err := os.Stat(filepath.Join(projectDir, "addons", "gdmaim")); err == nil {
		out = append(out, audit.Finding{
			RuleID:   "godot-gdmaim-detected",
			Severity: audit.SeverityPass,
			Message:  "GDMaim GDScript obfuscator addon detected.",
		})
	} else {
		out = append(out, audit.Finding{
			RuleID:      "godot-gdmaim-recommended",
			Severity:    audit.SeverityWarning,
			Message:     "GDMaim addon not detected under addons/gdmaim.",
			Remediation: "Install GDMaim (MIT) to obfuscate exported GDScript alongside .pck encryption.",
		})
	}
	return out, nil
}
