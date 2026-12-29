// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package cli is the thin command shell over internal/core. Commands only
// parse flags, call core packages and render output.
package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/staging"
	"github.com/yatianxu/GameSeal/internal/exitcode"
)

// Build metadata, injected via -ldflags at release time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

type globals struct {
	json bool
	dir  string
}

// result is what each command hands back for rendering.
type result struct {
	data     any
	warnings []string
	human    string
}

type runFunc func(g *globals, args []string) (result, error)

// Execute runs the CLI and returns the process exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	g := &globals{}
	code := exitcode.OK
	root := &cobra.Command{
		Use:           "gameseal",
		Short:         "Offline anti-unpacking orchestration & blind-watermark forensics for indie games",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().BoolVar(&g.json, "json", false, "emit the standard JSON envelope")
	root.PersistentFlags().StringVarP(&g.dir, "dir", "C", ".", "project directory")

	wrap := func(name string, fn runFunc) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			start := time.Now()
			res, err := fn(g, args)
			code = exitcode.Of(err)
			if g.json {
				env := Envelope{
					OK: err == nil, Command: name, ExitCode: int(code),
					DurationMS: time.Since(start).Milliseconds(),
					Data:       res.data, Warnings: res.warnings,
				}
				if err != nil {
					msg := err.Error()
					env.Error = &msg
				}
				_ = writeEnvelope(stdout, env)
				return nil
			}
			for _, w := range res.warnings {
				fmt.Fprintln(stderr, "warning:", w)
			}
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return nil
			}
			if res.human != "" {
				fmt.Fprintln(stdout, res.human)
			}
			return nil
		}
	}

	root.AddCommand(
		versionCmd(wrap),
		initCmd(g, wrap),
		stageCmd(wrap),
		notYet(wrap, "audit <target>", "Scan build artifacts and engine settings for leaks", "v0.1"),
		notYet(wrap, "verify <suspect>", "Extract watermarks / canaries from suspect files and report", "v0.1"),
		sealCmd(wrap),
		notYet(wrap, "ui", "Start the offline local Web UI on 127.0.0.1", "v0.1"),
		notYet(wrap, "mcp", "Start the read-only audit stdio MCP server", "v0.2"),
	)

	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		// Flag / argument parsing errors.
		fmt.Fprintln(stderr, "error:", err)
		return int(exitcode.Usage)
	}
	return int(code)
}

type wrapper func(string, runFunc) func(*cobra.Command, []string) error

func versionCmd(wrap wrapper) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: wrap("version", func(*globals, []string) (result, error) {
			d := map[string]string{"version": Version, "commit": Commit, "date": Date}
			return result{data: d, human: fmt.Sprintf("gameseal %s (%s, %s)", Version, Commit, Date)}, nil
		}),
	}
}

func initCmd(g *globals, wrap wrapper) *cobra.Command {
	var projectID, engine string
	c := &cobra.Command{
		Use:   "init",
		Short: "Create gameseal.yaml and a 0600 .gameseal.key, and update .gitignore",
		Args:  cobra.NoArgs,
		RunE: wrap("init", func(g *globals, _ []string) (result, error) {
			if projectID == "" {
				return result{}, exitcode.New(exitcode.Usage, errors.New("--project-id is required"))
			}
			r, err := config.Init(g.dir, projectID, engine)
			if err != nil {
				return result{}, err
			}
			human := fmt.Sprintf("initialized %s (key %s)\nNEVER commit %s; in CI use $GAMESEAL_SECRET.", r.ConfigPath, r.KeyFingerprint, config.KeyFileName)
			return result{data: r, human: human}, nil
		}),
	}
	c.Flags().StringVar(&projectID, "project-id", "", "stable project identifier (e.g. my-game)")
	c.Flags().StringVar(&engine, "engine", "generic", "unity | godot | generic")
	_ = g
	return c
}

func stageCmd(wrap wrapper) *cobra.Command {
	c := &cobra.Command{Use: "stage", Short: "Zero-pollution WAL staging (apply / restore / status)"}
	c.AddCommand(
		&cobra.Command{
			Use: "status", Short: "Show staging lock state", Args: cobra.NoArgs,
			RunE: wrap("stage status", func(g *globals, _ []string) (result, error) {
				s, err := staging.GetStatus(g.dir)
				return result{data: s, human: "staging: " + string(s.State)}, err
			}),
		},
		&cobra.Command{
			Use: "apply", Short: "Lock, back up and inject fingerprints before build", Args: cobra.NoArgs,
			RunE: wrap("stage apply", func(g *globals, _ []string) (result, error) {
				return result{}, staging.Apply(g.dir)
			}),
		},
		&cobra.Command{
			Use: "restore", Short: "Idempotently restore the source tree after build", Args: cobra.NoArgs,
			RunE: wrap("stage restore", func(g *globals, _ []string) (result, error) {
				return result{}, staging.Restore(g.dir)
			}),
		},
	)
	return c
}

func sealCmd(wrap wrapper) *cobra.Command {
	c := &cobra.Command{Use: "seal", Short: "Inspect or verify evidence.seal packages"}
	c.AddCommand(
		notYet(wrap, "inspect <file>", "Decrypt and show evidence details", "v0.1"),
		notYet(wrap, "check <file>", "Verify AEAD integrity and RFC 3161 token offline", "v0.1"),
	)
	return c
}

func notYet(wrap wrapper, use, short, phase string) *cobra.Command {
	name := use
	for i, r := range use {
		if r == ' ' {
			name = use[:i]
			break
		}
	}
	return &cobra.Command{
		Use: use, Short: short + " [planned " + phase + "]",
		RunE: wrap(name, func(*globals, []string) (result, error) {
			return result{}, fmt.Errorf("%s: not implemented yet (planned for %s)", name, phase)
		}),
	}
}
