// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/audit"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/evidence"
	"github.com/yatianxu/GameSeal/internal/core/forensics"
	"github.com/yatianxu/GameSeal/internal/core/staging"
)

// NewReadOnlyServer constructs the read-only audit stdio MCP server (PRD §5.1 / v0.2).
//
// Security invariant:
//   - Every registered tool is strictly read-only (ReadOnlyHint=true, DestructiveHint=false).
//   - No tool may return, read, or mutate .gameseal.key or GAMESEAL_SECRET.
//   - No tool may trigger `stage apply` or mutate source project files.
func NewReadOnlyServer(projectDir, version string) *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(
		"gameseal",
		version,
		mcpserver.WithToolCapabilities(false),
	)

	// 1. gameseal_status
	s.AddTool(
		mcp.NewTool("gameseal_status",
			mcp.WithDescription("Return project configuration summary, redacted key fingerprint, and staging lock state. Strictly read-only."),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
		),
		func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			out := map[string]any{
				"config_loaded":  false,
				"key_configured": false,
			}
			if cfg, err := config.Load(projectDir); err == nil {
				out["config_loaded"] = true
				out["project_id"] = cfg.ProjectID
				out["engine"] = cfg.Engine
			}
			if key, err := config.LoadKey(projectDir); err == nil {
				out["key_configured"] = true
				out["key_fingerprint"] = key.Fingerprint()
			}
			if st, err := staging.GetStatus(projectDir); err == nil {
				out["staging"] = st
			}
			return marshalToolJSON(out)
		},
	)

	// 2. gameseal_audit
	s.AddTool(
		mcp.NewTool("gameseal_audit",
			mcp.WithDescription("Run read-only release artifact and engine security leak audit."),
			mcp.WithString("target", mcp.Description("Relative or absolute build directory to audit (defaults to project root).")),
			mcp.WithString("engine", mcp.Description("Optional engine override: unity | godot | generic.")),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			target := req.GetString("target", ".")
			if !filepath.IsAbs(target) {
				target = filepath.Join(projectDir, target)
			}
			engine := req.GetString("engine", "")
			if engine == "" {
				if cfg, err := config.Load(projectDir); err == nil {
					engine = cfg.Engine
				}
			}
			rep, err := audit.Run(ctx, target, engine)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return marshalToolJSON(map[string]any{
				"blocking": rep.HasBlocking(),
				"report":   rep,
			})
		},
	)

	// 3. gameseal_verify
	s.AddTool(
		mcp.NewTool("gameseal_verify",
			mcp.WithDescription("Verify suspected copied image/JSON file or directory against project watermarks, JSON canaries, and evidence.seal archives."),
			mcp.WithString("suspect", mcp.Required(), mcp.Description("Path to suspected copied image, JSON, or directory.")),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
		),
		func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			suspect := req.GetString("suspect", "")
			if suspect == "" {
				return mcp.NewToolResultError("suspect path is required"), nil
			}
			if !filepath.IsAbs(suspect) {
				suspect = filepath.Join(projectDir, suspect)
			}
			rep, err := forensics.VerifyPath(suspect, forensics.Options{ProjectDir: projectDir})
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return marshalToolJSON(rep)
		},
	)

	// 4. gameseal_seal_check
	s.AddTool(
		mcp.NewTool("gameseal_seal_check",
			mcp.WithDescription("Verify evidence.seal public SHA-256 integrity, AEAD authenticity (when local key exists), and RFC 3161 token offline."),
			mcp.WithString("file", mcp.Required(), mcp.Description("Path to evidence_*.seal file.")),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
		),
		func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			file := req.GetString("file", "")
			if file == "" {
				return mcp.NewToolResultError("file path is required"), nil
			}
			if !filepath.IsAbs(file) {
				file = filepath.Join(projectDir, file)
			}
			b, err := os.ReadFile(file)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			var env evidence.Envelope
			if err := json.Unmarshal(b, &env); err != nil {
				return mcp.NewToolResultError("invalid evidence.seal: " + err.Error()), nil
			}
			if err := env.VerifyPublic(); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			tsrOK, tsrErr := env.VerifyEmbeddedTSR()
			if tsrErr != nil {
				return mcp.NewToolResultError(tsrErr.Error()), nil
			}
			aeadOK := false
			if mk, err := config.LoadKey(projectDir); err == nil {
				if kSeal, derr := mk.Derive(env.ProjectID, crypto.PurposeSeal); derr == nil {
					if _, oerr := env.Open(kSeal); oerr == nil {
						aeadOK = true
					}
				}
			}
			return marshalToolJSON(map[string]any{
				"project_id":    env.ProjectID,
				"build_id":      env.BuildID,
				"created_at":    env.CreatedAt,
				"seal_sha256":   env.SealSHA256,
				"public_ok":     true,
				"aead_verified": aeadOK,
				"tsr_verified":  tsrOK,
			})
		},
	)

	return s
}

func marshalToolJSON(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return mcp.NewToolResultText(string(b)), nil
}

// ServeStdio starts the read-only MCP server over stdin/stdout.
func ServeStdio(projectDir, version string) error {
	return mcpserver.ServeStdio(NewReadOnlyServer(projectDir, version))
}
