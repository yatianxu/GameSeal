// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package audit

import (
	"bytes"
	"context"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reGameSealKey = regexp.MustCompile(`gsk_v1_[0-9a-fA-F]{64}`)
	rePEMKey      = regexp.MustCompile(`-----BEGIN ([A-Z]+ )?PRIVATE KEY-----`)
	reAWSKey      = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
)

// Run scans target (a build output directory or game project directory) for
// common unpacking, debug-symbol, secret-leak, and engine misconfiguration issues.
func Run(ctx context.Context, target, engine string) (Report, error) {
	if engine == "" {
		engine = detectEngine(target)
	}
	rep := Report{
		Target:   target,
		Engine:   engine,
		High:     []Finding{},
		Warnings: []Finding{},
		Passed:   []Finding{},
	}

	var (
		hasDebugSymbols   bool
		hasPlainSecrets   bool
		hasStagingDirty   bool
		hasUnencryptedPCK bool
		hasMonoDLL        bool
		hasIL2CPP         bool
		hasLargeJSON      bool
		scannedFiles      int
	)

	err := filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // skip unreadable paths during audit walk
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, _ := filepath.Rel(target, p)
		relSlash := filepath.ToSlash(rel)
		name := d.Name()
		lower := strings.ToLower(name)

		if d.IsDir() {
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			if name == ".gameseal-staging" {
				if _, serr := os.Stat(filepath.Join(p, "lock.json")); serr == nil {
					hasStagingDirty = true
					rep.High = append(rep.High, Finding{
						RuleID:      "staging-dirty",
						Severity:    SeverityHigh,
						Path:        relSlash,
						Message:     "Unrestored .gameseal-staging/lock.json detected.",
						Remediation: "Run `gameseal stage restore` before archiving or shipping.",
					})
				}
				return filepath.SkipDir
			}
			if strings.Contains(lower, "backupthisfolder_butdontshipit") || strings.HasSuffix(lower, ".dsym") {
				hasDebugSymbols = true
				rep.High = append(rep.High, Finding{
					RuleID:      "debug-symbols",
					Severity:    SeverityHigh,
					Path:        relSlash,
					Message:     "Unity/native debug symbol backup directory found in build output.",
					Remediation: "Remove debug symbol directories prior to publishing.",
				})
				return filepath.SkipDir
			}
			return nil
		}

		scannedFiles++
		ext := strings.ToLower(filepath.Ext(name))

		// 1. Debug symbols.
		if ext == ".pdb" || ext == ".mdb" {
			hasDebugSymbols = true
			rep.High = append(rep.High, Finding{
				RuleID:      "debug-symbols",
				Severity:    SeverityHigh,
				Path:        relSlash,
				Message:     "Debug symbol file (" + ext + ") exposes full function and variable names.",
				Remediation: "Strip or exclude *.pdb / *.mdb from release builds.",
			})
		}

		// 2. Secret files.
		if lower == ".gameseal.key" || strings.HasSuffix(lower, ".gameseal.key") ||
			lower == ".env" || strings.HasPrefix(lower, ".env.") ||
			ext == ".pem" || lower == "id_rsa" {
			if relSlash == ".gameseal.key" && isProtectedWorkspaceKey(target) {
				return nil
			}
			hasPlainSecrets = true
			rep.High = append(rep.High, Finding{
				RuleID:      "plaintext-secret-file",
				Severity:    SeverityHigh,
				Path:        relSlash,
				Message:     "Sensitive key or environment file found in target directory.",
				Remediation: "Remove secret files from build output and keep them out of assets.",
			})
		}

		// 3. Text config secret content scan (cap at 512 KB per file).
		if ext == ".json" || ext == ".txt" || ext == ".cfg" || ext == ".ini" || ext == ".xml" || ext == ".yaml" || ext == ".yml" {
			if info, serr := d.Info(); serr == nil {
				if ext == ".json" && info.Size() > 4096 && !strings.HasPrefix(relSlash, "Packages/") {
					hasLargeJSON = true
					rep.Warnings = append(rep.Warnings, Finding{
						RuleID:      "plaintext-config-json",
						Severity:    SeverityWarning,
						Path:        relSlash,
						Message:     "Plaintext JSON data table (>4 KB) present in target; ensure JSON canaries or asset encryption are enabled.",
						Remediation: "Enable GameSeal canary.float_tail and engine asset packing.",
					})
				}
				if info.Size() <= 512*1024 && d.Type().IsRegular() {
					if data, rerr := os.ReadFile(p); rerr == nil { //nolint:gosec // G122: d.Type().IsRegular() excludes symlinks; scanning user build dir is intentional.
						if reGameSealKey.Match(data) || rePEMKey.Match(data) || reAWSKey.Match(data) {
							hasPlainSecrets = true
							rep.High = append(rep.High, Finding{
								RuleID:      "plaintext-secret-content",
								Severity:    SeverityHigh,
								Path:        relSlash,
								Message:     "Plaintext private key or cloud credential detected inside file content.",
								Remediation: "Revoke the leaked key immediately and inject secrets via environment/runtime vault.",
							})
						}
					}
				}
			}
		}

		// 4. Unity Mono vs IL2CPP heuristic.
		if lower == "assembly-csharp.dll" {
			hasMonoDLL = true
		}
		if lower == "gameassembly.dll" || lower == "libil2cpp.so" || lower == "gameassembly.dylib" {
			hasIL2CPP = true
		}

		// 5. Godot .pck encryption flag inspection.
		if ext == ".pck" {
			if unenc, ok := isUnencryptedGodotPCK(p); ok && unenc {
				hasUnencryptedPCK = true
				rep.High = append(rep.High, Finding{
					RuleID:      "godot-pck-unencrypted",
					Severity:    SeverityHigh,
					Path:        relSlash,
					Message:     "Godot .pck package is not encrypted (GDRE Tools can unpack all scenes and scripts in seconds).",
					Remediation: "Enable AES-256 PCK encryption in Godot export presets with a custom export template.",
				})
			}
		}

		return nil
	})
	if err != nil {
		return rep, err
	}

	// Unity Mono check.
	if hasMonoDLL && !hasIL2CPP {
		rep.High = append(rep.High, Finding{
			RuleID:      "unity-mono-backend",
			Severity:    SeverityHigh,
			Path:        "Managed/Assembly-CSharp.dll",
			Message:     "Unity build uses Mono scripting backend (Assembly-CSharp.dll can be decompiled cleanly with dnSpy/ILSpy).",
			Remediation: "Switch Scripting Backend to IL2CPP and configure Obfuz obfuscation.",
		})
	} else if hasIL2CPP {
		rep.Passed = append(rep.Passed, Finding{
			RuleID:   "unity-il2cpp-backend",
			Severity: SeverityPass,
			Message:  "IL2CPP native binary detected (Mono Assembly-CSharp.dll not shipped).",
		})
	}

	// Record clean passes for every high-risk category that came back clean.
	if !hasDebugSymbols {
		rep.Passed = append(rep.Passed, Finding{
			RuleID:   "debug-symbols",
			Severity: SeverityPass,
			Message:  "No .pdb / .mdb / dSYM debug symbol artifacts found.",
		})
	}
	if !hasPlainSecrets {
		rep.Passed = append(rep.Passed, Finding{
			RuleID:   "plaintext-secrets",
			Severity: SeverityPass,
			Message:  "No plaintext GameSeal keys, PEM keys, or .env secret files detected.",
		})
	}
	if !hasStagingDirty {
		rep.Passed = append(rep.Passed, Finding{
			RuleID:   "staging-clean",
			Severity: SeverityPass,
			Message:  "No leftover .gameseal-staging lock directory detected.",
		})
	}
	if !hasUnencryptedPCK && engine == "godot" {
		rep.Passed = append(rep.Passed, Finding{
			RuleID:   "godot-pck-encryption",
			Severity: SeverityPass,
			Message:  "No unencrypted Godot .pck packages detected.",
		})
	}
	if !hasLargeJSON && scannedFiles > 0 {
		rep.Passed = append(rep.Passed, Finding{
			RuleID:   "plaintext-config-json",
			Severity: SeverityPass,
			Message:  "No oversized unprotected JSON tables found.",
		})
	}

	return rep, nil
}

func detectEngine(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "ProjectSettings", "ProjectSettings.asset")); err == nil {
		return "unity"
	}
	if _, err := os.Stat(filepath.Join(dir, "project.godot")); err == nil {
		return "godot"
	}
	return "generic"
}

// isUnencryptedGodotPCK inspects the Godot PCK header:
// bytes 0..3: "GDPC", bytes 4..7: format_version (uint32 LE),
// bytes 8..19: godot version (3 x uint32), bytes 20..23: flags (v2+ has bit 0 = PACK_DIR_ENCRYPTED).
func isUnencryptedGodotPCK(path string) (bool, bool) {
	f, err := os.Open(path)
	if err != nil {
		return false, false
	}
	defer func() { _ = f.Close() }()
	var hdr [24]byte
	if _, err := f.Read(hdr[:]); err != nil {
		return false, false
	}
	if !bytes.Equal(hdr[0:4], []byte("GDPC")) {
		return false, false
	}
	ver := binary.LittleEndian.Uint32(hdr[4:8])
	if ver < 2 {
		return true, true // PCK v1 had no directory encryption
	}
	flags := binary.LittleEndian.Uint32(hdr[20:24])
	return (flags & 1) == 0, true
}

func isProtectedWorkspaceKey(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "gameseal.yaml")); err != nil {
		return false
	}
	b, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return false
	}
	return strings.Contains(string(b), ".gameseal.key")
}
