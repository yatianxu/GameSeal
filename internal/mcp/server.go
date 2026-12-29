// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"encoding/json"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/staging"
)

// NewReadOnlyServer constructs the read-only audit stdio MCP server (PRD §5.1).
//
// Security invariant:
//   - Every registered tool is strictly read-only.
//   - No tool may return, read, or mutate .gameseal.key or GAMESEAL_SECRET.
//   - No tool may trigger `stage apply` or mutate source project files.
func NewReadOnlyServer(projectDir, version string) *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(
		"gameseal",
		version,
		mcpserver.WithToolCapabilities(false),
	)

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
			b, err := json.MarshalIndent(out, "", "  ")
			if err != nil {
				return nil, err
			}
			return mcp.NewToolResultText(string(b)), nil
		},
	)

	for _, stub := range []struct {
		name string
		desc string
	}{
		{"gameseal_audit", "Run read-only release artifact and engine security configuration audit (planned v0.1/v0.2)."},
		{"gameseal_verify", "Verify suspected copied image/JSON assets against blind watermarks and canaries (planned v0.1/v0.2)."},
		{"gameseal_seal_check", "Verify evidence.seal AEAD integrity and optional RFC 3161 timestamp offline (planned v0.1/v0.2)."},
	} {
		toolName := stub.name
		s.AddTool(
			mcp.NewTool(toolName,
				mcp.WithDescription(stub.desc),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
			),
			func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return mcp.NewToolResultError(toolName + ": not implemented yet (planned v0.2)"), nil
			},
		)
	}

	return s
}

// ServeStdio starts the read-only MCP server over stdin/stdout.
func ServeStdio(projectDir, version string) error {
	return mcpserver.ServeStdio(NewReadOnlyServer(projectDir, version))
}
