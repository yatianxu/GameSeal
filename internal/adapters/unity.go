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

// UnityAdapter inspects Unity project security settings (IL2CPP & Obfuz, v0.2).
type UnityAdapter struct{}

func (UnityAdapter) Name() string { return "unity" }

func (UnityAdapter) Detect(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "ProjectSettings", "ProjectSettings.asset"))
	return err == nil
}

func (UnityAdapter) AuditConfig(_ context.Context, projectDir string) ([]audit.Finding, error) {
	var out []audit.Finding
	psPath := filepath.Join(projectDir, "ProjectSettings", "ProjectSettings.asset")
	if b, err := os.ReadFile(psPath); err == nil {
		text := string(b)
		if strings.Contains(text, "scriptingBackend:\n    Standalone: 0") || strings.Contains(text, "Standalone: 0") {
			out = append(out, audit.Finding{
				RuleID:      "unity-il2cpp-required",
				Severity:    audit.SeverityHigh,
				Path:        "ProjectSettings/ProjectSettings.asset",
				Message:     "Unity Standalone Scripting Backend is set to Mono (0) instead of IL2CPP (1).",
				Remediation: "Switch Scripting Backend to IL2CPP in Player Settings.",
			})
		} else {
			out = append(out, audit.Finding{
				RuleID:   "unity-il2cpp-required",
				Severity: audit.SeverityPass,
				Path:     "ProjectSettings/ProjectSettings.asset",
				Message:  "Unity project does not specify Standalone Mono backend.",
			})
		}
		if strings.Contains(text, "stripEngineCode: 0") {
			out = append(out, audit.Finding{
				RuleID:      "unity-code-stripping",
				Severity:    audit.SeverityWarning,
				Path:        "ProjectSettings/ProjectSettings.asset",
				Message:     "stripEngineCode is disabled; enabling managed stripping shrinks exposed metadata.",
				Remediation: "Enable Strip Engine Code (Managed Stripping Level >= Medium).",
			})
		}
	}

	// Check Obfuz integration presence (external MIT orchestratable obfuscator).
	obfuzFound := false
	if _, err := os.Stat(filepath.Join(projectDir, "Assets", "Obfuz")); err == nil {
		obfuzFound = true
	}
	if b, err := os.ReadFile(filepath.Join(projectDir, "Packages", "manifest.json")); err == nil {
		if strings.Contains(strings.ToLower(string(b)), "obfuz") {
			obfuzFound = true
		}
	}
	if obfuzFound {
		out = append(out, audit.Finding{
			RuleID:   "unity-obfuz-detected",
			Severity: audit.SeverityPass,
			Message:  "Obfuz obfuscation package detected in Unity project.",
		})
	} else {
		out = append(out, audit.Finding{
			RuleID:      "unity-obfuz-recommended",
			Severity:    audit.SeverityWarning,
			Message:     "Obfuz not detected; consider integrating Obfuz (MIT) for IL2CPP/Mono symbol and control-flow protection.",
			Remediation: "Install Obfuz via Unity Package Manager and configure protected assemblies.",
		})
	}
	return out, nil
}
