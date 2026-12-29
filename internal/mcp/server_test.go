// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/yatianxu/GameSeal/internal/config"
)

func TestNewReadOnlyServer(t *testing.T) {
	dir := t.TempDir()
	if _, err := config.Init(dir, "mcp-game", "godot"); err != nil {
		t.Fatal(err)
	}

	s := NewReadOnlyServer(dir, "test")
	tools := s.ListTools()
	if len(tools) == 0 {
		t.Fatal("expected registered read-only tools")
	}
	for name, st := range tools {
		if st.Tool.Annotations.ReadOnlyHint == nil || !*st.Tool.Annotations.ReadOnlyHint {
			t.Errorf("tool %s must declare ReadOnlyHint=true", name)
		}
		if st.Tool.Annotations.DestructiveHint != nil && *st.Tool.Annotations.DestructiveHint {
			t.Errorf("tool %s must not be destructive", name)
		}
	}

	statusTool := tools["gameseal_status"]
	res, err := statusTool.Handler(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Content) == 0 {
		t.Fatal("empty tool response")
	}
	text := mcp.GetTextFromContent(res.Content[0])
	if strings.Contains(text, "gsk_v1_") {
		t.Fatalf("MCP tool leaked raw key: %s", text)
	}
	if !strings.Contains(text, "mcp-game") || !strings.Contains(text, "gsk:") {
		t.Fatalf("unexpected MCP status output: %s", text)
	}
}
