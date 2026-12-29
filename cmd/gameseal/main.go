// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Command gameseal is the single offline binary entry point.
// It dispatches to cli / ui / mcp subcommands; all business logic lives in
// internal/core (单核三壳：外壳中严禁写死核心逻辑).
package main

import (
	"os"

	"github.com/yatianxu/GameSeal/internal/cli"
)

func main() {
	os.Exit(cli.Execute(os.Args[1:], os.Stdout, os.Stderr))
}
