// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package cli is the thin command shell over internal/core. Commands only
// parse flags, call core packages and render output.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/yatianxu/GameSeal/internal/adapters"
	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/audit"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/evidence"
	"github.com/yatianxu/GameSeal/internal/core/forensics"
	"github.com/yatianxu/GameSeal/internal/core/protect"
	"github.com/yatianxu/GameSeal/internal/core/staging"
	"github.com/yatianxu/GameSeal/internal/exitcode"
	gsmcp "github.com/yatianxu/GameSeal/internal/mcp"
	"github.com/yatianxu/GameSeal/internal/server"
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
		return func(_ *cobra.Command, args []string) error {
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
			if res.human != "" {
				fmt.Fprintln(stdout, res.human)
			}
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return nil
			}
			return nil
		}
	}

	root.AddCommand(
		versionCmd(wrap),
		initCmd(wrap),
		doctorCmd(wrap),
		protectCmd(wrap),
		wrapCmd(stdout, stderr, wrap),
		stageCmd(wrap),
		auditCmd(wrap),
		verifyCmd(wrap),
		sealCmd(wrap),
		uiCmd(stdout, stderr, wrap),
		mcpCmd(wrap),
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

func initCmd(wrap wrapper) *cobra.Command {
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
	return c
}

func stageCmd(wrap wrapper) *cobra.Command {
	c := &cobra.Command{Use: "stage", Short: "Zero-pollution WAL staging (apply / restore / status)"}

	var buildID, gitCommit, evidenceDir string
	applyCmd := &cobra.Command{
		Use: "apply", Short: "Lock, back up, inject fingerprints, and generate evidence.seal", Args: cobra.NoArgs,
		RunE: wrap("stage apply", func(g *globals, _ []string) (result, error) {
			r, err := staging.ApplyWithOptions(g.dir, staging.ApplyOptions{
				BuildID:     buildID,
				GitCommit:   gitCommit,
				EvidenceDir: evidenceDir,
			})
			if err != nil {
				return result{}, err
			}
			human := fmt.Sprintf("staged build %s (images=%d skipped=%d canaries=%d)\nevidence: %s (sha256=%s)",
				r.BuildID, r.ProtectedImages, r.SkippedImages, r.CanaryFiles, r.EvidencePath, r.SealSHA256)
			return result{data: r, warnings: r.Warnings, human: human}, nil
		}),
	}
	applyCmd.Flags().StringVar(&buildID, "build-id", "", "explicit build identifier")
	applyCmd.Flags().StringVar(&gitCommit, "commit", "", "git commit hash recorded in evidence.seal")
	applyCmd.Flags().StringVar(&evidenceDir, "evidence-dir", "", "override evidence output directory")

	var force bool
	restoreCmd := &cobra.Command{
		Use: "restore", Short: "Idempotently restore the source tree after build", Args: cobra.NoArgs,
		RunE: wrap("stage restore", func(g *globals, _ []string) (result, error) {
			r, err := staging.RestoreWithOptions(g.dir, force)
			if err != nil {
				return result{}, err
			}
			if len(r.Conflicts) > 0 {
				return result{
					data:     r,
					warnings: []string{"manual edits preserved; re-run with --force to overwrite"},
				}, exitcode.New(exitcode.StagingLocked, fmt.Errorf("restore conflict on %d file(s)", len(r.Conflicts)))
			}
			human := fmt.Sprintf("restored %d file(s) (unchanged=%d, was_dirty=%v)", r.Restored, r.Unchanged, r.WasDirty)
			return result{data: r, human: human}, nil
		}),
	}
	restoreCmd.Flags().BoolVar(&force, "force", false, "overwrite manually modified files during restore")

	c.AddCommand(
		&cobra.Command{
			Use: "status", Short: "Show staging lock state", Args: cobra.NoArgs,
			RunE: wrap("stage status", func(g *globals, _ []string) (result, error) {
				s, err := staging.GetStatus(g.dir)
				return result{data: s, human: "staging: " + string(s.State)}, err
			}),
		},
		applyCmd,
		restoreCmd,
	)
	return c
}

func auditCmd(wrap wrapper) *cobra.Command {
	var engine string
	c := &cobra.Command{
		Use:   "audit <target>",
		Short: "Scan build artifacts and engine settings for leaks (exit 10 on high severity)",
		Args:  cobra.ExactArgs(1),
		RunE: wrap("audit", func(g *globals, args []string) (result, error) {
			target := args[0]
			if !filepath.IsAbs(target) {
				target = filepath.Join(g.dir, target)
			}
			if engine == "" {
				if cfg, err := config.Load(g.dir); err == nil {
					engine = cfg.Engine
				}
			}
			rep, err := audit.Run(context.Background(), target, engine)
			if err != nil {
				return result{}, err
			}
			_ = adapters.MergeAudit(context.Background(), target, rep.Engine, &rep)
			human := fmt.Sprintf("audit %s (%s): high=%d warnings=%d passed=%d",
				rep.Target, rep.Engine, len(rep.High), len(rep.Warnings), len(rep.Passed))
			if rep.HasBlocking() {
				return result{data: rep, human: human}, exitcode.New(exitcode.AuditBlocked, fmt.Errorf("audit blocked release: %d high-severity finding(s)", len(rep.High)))
			}
			return result{data: rep, human: human}, nil
		}),
	}
	c.Flags().StringVar(&engine, "engine", "", "override engine (unity|godot|generic)")
	return c
}

func verifyCmd(wrap wrapper) *cobra.Command {
	var seals []string
	var reportHTML string
	c := &cobra.Command{
		Use:   "verify <suspect>",
		Short: "Extract watermarks / JSON canaries from suspect files and emit forensic report (exit 20 on no hit)",
		Args:  cobra.ExactArgs(1),
		RunE: wrap("verify", func(g *globals, args []string) (result, error) {
			suspect := args[0]
			if !filepath.IsAbs(suspect) {
				suspect = filepath.Join(g.dir, suspect)
			}
			rep, err := forensics.VerifyPath(suspect, forensics.Options{
				ProjectDir: g.dir,
				SealPaths:  seals,
			})
			if err != nil {
				return result{}, err
			}
			if reportHTML != "" {
				html, herr := forensics.ExportHTML(rep)
				if herr != nil {
					return result{}, herr
				}
				//nolint:gosec // G306: forensic report is an exportable HTML document with no secrets.
				if werr := os.WriteFile(reportHTML, []byte(html), 0o644); werr != nil {
					return result{}, werr
				}
			}
			human := fmt.Sprintf("verify: matched %d / %d file(s) (%d seals loaded)", rep.MatchedFiles, rep.TotalFiles, rep.SealsLoaded)
			if rep.MatchedFiles == 0 {
				return result{data: rep, human: human}, exitcode.New(exitcode.ForensicsNoHit, errors.New("no watermark or canary evidence matched"))
			}
			return result{data: rep, human: human}, nil
		}),
	}
	c.Flags().StringSliceVar(&seals, "seal", nil, "explicit evidence.seal file(s) to cross-reference")
	c.Flags().StringVar(&reportHTML, "report-html", "", "write standalone offline HTML evidence report to path")
	return c
}

func sealCmd(wrap wrapper) *cobra.Command {
	c := &cobra.Command{Use: "seal", Short: "Inspect or verify evidence.seal packages"}
	c.AddCommand(
		&cobra.Command{
			Use:   "inspect <file>",
			Short: "Decrypt and show evidence.seal details using the local key",
			Args:  cobra.ExactArgs(1),
			RunE: wrap("seal inspect", func(g *globals, args []string) (result, error) {
				env, err := readSealFile(args[0])
				if err != nil {
					return result{}, err
				}
				mk, err := config.LoadKey(g.dir)
				if err != nil {
					return result{}, err
				}
				kSeal, err := mk.Derive(env.ProjectID, crypto.PurposeSeal)
				if err != nil {
					return result{}, err
				}
				payload, err := env.Open(kSeal)
				if err != nil {
					return result{}, err
				}
				data := map[string]any{
					"project_id":  env.ProjectID,
					"build_id":    env.BuildID,
					"created_at":  env.CreatedAt,
					"seal_sha256": env.SealSHA256,
					"payload":     payload,
				}
				human := fmt.Sprintf("seal %s (%s @ %s): %d assets, sha256=%s",
					env.BuildID, env.ProjectID, env.CreatedAt, len(payload.Assets), env.SealSHA256)
				return result{data: data, human: human}, nil
			}),
		},
		&cobra.Command{
			Use:   "check <file>",
			Short: "Verify seal_sha256 offline (and AEAD + RFC 3161 when available)",
			Args:  cobra.ExactArgs(1),
			RunE: wrap("seal check", func(g *globals, args []string) (result, error) {
				env, err := readSealFile(args[0])
				if err != nil {
					return result{}, err
				}
				if err := env.VerifyPublic(); err != nil {
					return result{}, err
				}
				tsrVerified, tsrErr := env.VerifyEmbeddedTSR()
				if tsrErr != nil {
					return result{}, tsrErr
				}
				aeadVerified := false
				if mk, err := config.LoadKey(g.dir); err == nil {
					kSeal, derr := mk.Derive(env.ProjectID, crypto.PurposeSeal)
					if derr != nil {
						return result{}, derr
					}
					if _, oerr := env.Open(kSeal); oerr != nil {
						return result{}, oerr
					}
					aeadVerified = true
				}
				data := map[string]any{
					"project_id":    env.ProjectID,
					"build_id":      env.BuildID,
					"created_at":    env.CreatedAt,
					"seal_sha256":   env.SealSHA256,
					"public_ok":     true,
					"aead_verified": aeadVerified,
					"has_rfc3161":   env.RFC3161TSRB64 != "",
					"tsr_verified":  tsrVerified,
				}
				human := fmt.Sprintf("seal check OK (public=true aead=%v tsr=%v sha256=%s)", aeadVerified, tsrVerified, env.SealSHA256)
				return result{data: data, human: human}, nil
			}),
		},
	)
	return c
}

func readSealFile(path string) (evidence.Envelope, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return evidence.Envelope{}, exitcode.New(exitcode.Usage, err)
	}
	var env evidence.Envelope
	if err := json.Unmarshal(b, &env); err != nil {
		return evidence.Envelope{}, exitcode.New(exitcode.Usage, fmt.Errorf("parse evidence.seal: %w", err))
	}
	return env, nil
}

func uiCmd(stdout, stderr io.Writer, wrap wrapper) *cobra.Command {
	var port int
	var noOpen bool
	var logFile string
	c := &cobra.Command{
		Use:   "ui",
		Short: "Start the offline local Web UI on 127.0.0.1 (auto-opens browser, logs startup & errors)",
		Args:  cobra.NoArgs,
		RunE: wrap("ui", func(g *globals, _ []string) (result, error) {
			st, serr := os.Stat(g.dir)
			if serr != nil || !st.IsDir() {
				return result{}, exitcode.New(exitcode.Usage, fmt.Errorf("project directory %q does not exist (pass an existing path with -C <dir>, or omit -C to use the current directory)", g.dir))
			}
			if logFile == "" {
				logFile = server.DefaultLogFilePath()
			}
			srv, err := server.NewWithOptions(g.dir, server.Options{
				Port:      port,
				LogWriter: stderr,
				LogFile:   logFile,
			})
			if err != nil {
				return result{}, err
			}

			absDir, _ := filepath.Abs(g.dir)
			cfgStatus := "not initialized (use Web UI or `gameseal init`)"
			if cfg, cerr := config.Load(g.dir); cerr == nil {
				cfgStatus = fmt.Sprintf("project_id=%s engine=%s", cfg.ProjectID, cfg.Engine)
			}
			keyStatus := "missing"
			if mk, kerr := config.LoadKey(g.dir); kerr == nil {
				keyStatus = mk.Fingerprint()
			}
			stStatus := "CLEAN"
			if st, serr := staging.GetStatus(g.dir); serr == nil {
				stStatus = string(st.State)
			}

			fmt.Fprintf(stdout, "GameSeal Web UI %s\n", Version)
			fmt.Fprintf(stdout, "  Project   : %s (%s)\n", absDir, cfgStatus)
			fmt.Fprintf(stdout, "  Key       : %s\n", keyStatus)
			fmt.Fprintf(stdout, "  Staging   : %s\n", stStatus)
			fmt.Fprintf(stdout, "  URL       : %s\n", srv.SessionURL())
			if lf := srv.LogFile(); lf != "" {
				fmt.Fprintf(stdout, "  Log file  : %s\n", lf)
			}

			if !noOpen {
				opened, hint := server.OpenBrowser(srv.SessionURL(), srv.Addr())
				if opened {
					srv.Logger().Log("info", "server", "Browser launched", hint)
				} else {
					srv.Logger().Log("warn", "server", "Browser auto-open skipped", hint)
					fmt.Fprintf(stdout, "  Browser   : %s\n", hint)
				}
			}
			fmt.Fprintln(stdout, "Press Ctrl+C to stop.")

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			errCh := make(chan error, 1)
			go func() { errCh <- srv.Serve() }()

			select {
			case <-ctx.Done():
				shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				return result{}, srv.Shutdown(shutCtx)
			case err := <-errCh:
				return result{}, err
			}
		}),
	}
	c.Flags().IntVar(&port, "port", 0, "loopback port on 127.0.0.1 (0 = random free port)")
	c.Flags().BoolVar(&noOpen, "no-open", false, "do not automatically open the browser")
	c.Flags().StringVar(&logFile, "log-file", "", "override persistent log file path (default: OS cache dir)")
	return c
}

func mcpCmd(wrap wrapper) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Start the read-only audit stdio MCP server",
		Args:  cobra.NoArgs,
		RunE: wrap("mcp", func(g *globals, _ []string) (result, error) {
			return result{}, gsmcp.ServeStdio(g.dir, Version)
		}),
	}
}

func doctorCmd(wrap wrapper) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Inspect project assets, built-in engines, external tools (Obfuz/GDMaim/blind_watermark/Mist), and packaging readiness",
		Args:  cobra.NoArgs,
		RunE: wrap("doctor", func(g *globals, _ []string) (result, error) {
			var cfgPtr *config.Config
			if cfg, err := config.Load(g.dir); err == nil {
				cfgPtr = &cfg
			}
			tc := adapters.InspectToolchain(context.Background(), g.dir, cfgPtr)
			var scan *protect.ScanReport
			if s, err := protect.ScanProject(g.dir); err == nil {
				scan = &s
			}
			var b strings.Builder
			fmt.Fprintf(&b, "GameSeal Doctor (%s)\n", tc.Engine)
			if scan != nil {
				fmt.Fprintf(&b, "  Assets    : protectable_images=%d guarded_skipped=%d canary_json=%d\n",
					scan.ProtectableImages, scan.GuardedImages, scan.CanaryJSONFiles)
			} else {
				fmt.Fprintf(&b, "  Assets    : project not initialized yet (run `gameseal init`)\n")
			}
			fmt.Fprintf(&b, "  Watermark : provider=%s\n", tc.ActiveWMProvider)
			fmt.Fprintf(&b, "  External  :\n")
			for _, w := range tc.ExternalWheels {
				state := "missing"
				if w.Active {
					state = "active"
				} else if w.Detected {
					state = "detected"
				}
				fmt.Fprintf(&b, "    - %-30s [%s] (%s, %s)\n", w.Name, state, w.License, w.Isolation)
			}
			fmt.Fprintf(&b, "  Wrap cmd  : %s\n", tc.Packaging.WrapCommand)
			return result{
				data: map[string]any{
					"toolchain": tc,
					"scan":      scan,
				},
				human: strings.TrimSpace(b.String()),
			}, nil
		}),
	}
}

func protectCmd(wrap wrapper) *cobra.Command {
	var outPath, buildID string
	var includeHeatmap bool
	c := &cobra.Command{
		Use:   "protect <file-or-dir>",
		Short: "Protect images/JSON and export copies (or a .zip) + evidence.seal without touching original files",
		Args:  cobra.ExactArgs(1),
		RunE: wrap("protect", func(g *globals, args []string) (result, error) {
			if outPath == "" {
				return result{}, exitcode.New(exitcode.Usage, errors.New("-o / --out output directory or .zip path is required"))
			}
			src := args[0]
			if !filepath.IsAbs(src) {
				src = filepath.Join(g.dir, src)
			}
			dst := outPath
			if !filepath.IsAbs(dst) {
				dst = filepath.Join(g.dir, dst)
			}
			res, err := protect.ProtectPath(src, dst, protect.Options{
				ProjectDir:     g.dir,
				BuildID:        buildID,
				IncludeHeatmap: includeHeatmap,
			})
			if err != nil {
				return result{}, err
			}
			human := fmt.Sprintf("protected -> %s (images=%d skipped=%d canaries=%d, seal=%s)",
				dst, res.ProtectedImages, res.SkippedImages, res.CanaryFiles, res.SealFile)
			return result{data: res, human: human}, nil
		}),
	}
	c.Flags().StringVarP(&outPath, "out", "o", "", "output directory or .zip path (originals are never modified)")
	c.Flags().StringVar(&buildID, "build-id", "", "optional build identifier")
	c.Flags().BoolVar(&includeHeatmap, "heatmap", false, "also export 20x difference heatmap PNGs")
	return c
}

func wrapCmd(stdout, stderr io.Writer, wrap wrapper) *cobra.Command {
	var buildID, gitCommit string
	var skipAudit bool
	c := &cobra.Command{
		Use:   "wrap [--build-id <id>] [--skip-audit] -- <build-command...>",
		Short: "Run full zero-pollution build loop: audit -> stage apply -> build command -> guaranteed stage restore",
		RunE: wrap("wrap", func(g *globals, args []string) (result, error) {
			if len(args) == 0 {
				if cfg, err := config.Load(g.dir); err == nil && strings.TrimSpace(cfg.Build.Command) != "" {
					args = strings.Fields(cfg.Build.Command)
				}
			}
			if len(args) == 0 {
				return result{}, exitcode.New(exitcode.Usage, errors.New("build command required after `--` (or configure build.command in gameseal.yaml)"))
			}

			// 1. Optional pre-release audit.
			if !skipAudit {
				engine := ""
				if cfg, err := config.Load(g.dir); err == nil {
					engine = cfg.Engine
				}
				rep, err := audit.Run(context.Background(), g.dir, engine)
				if err != nil {
					return result{}, err
				}
				_ = adapters.MergeAudit(context.Background(), g.dir, rep.Engine, &rep)
				if rep.HasBlocking() {
					return result{data: map[string]any{"audit": rep}}, exitcode.New(exitcode.AuditBlocked, fmt.Errorf("wrap aborted: pre-release audit found %d blocking leak(s) (pass --skip-audit to override)", len(rep.High)))
				}
			}

			// 2. Stage Apply (WAL lock + backup + watermark/canary + evidence.seal).
			applyRes, err := staging.ApplyWithOptions(g.dir, staging.ApplyOptions{
				BuildID:   buildID,
				GitCommit: gitCommit,
			})
			if err != nil {
				return result{}, err
			}

			// 3. Always restore source tree even if build command fails or receives SIGINT.
			var restoreRes staging.RestoreResult
			var restoreErr error
			restored := false
			doRestore := func() {
				if restored {
					return
				}
				restored = true
				restoreRes, restoreErr = staging.RestoreWithOptions(g.dir, false)
			}
			defer doRestore()

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			//nolint:gosec // G204: executing the developer's explicit build command is the sole purpose of `gameseal wrap`.
			cmd := exec.CommandContext(ctx, args[0], args[1:]...)
			cmd.Dir = g.dir
			cmd.Env = adapters.SanitizedEnv(os.Environ())
			if !g.json {
				cmd.Stdout = stdout
				cmd.Stderr = stderr
			}
			buildErr := cmd.Run()
			doRestore()

			data := map[string]any{
				"apply":   applyRes,
				"restore": restoreRes,
				"command": args,
			}
			if restoreErr != nil {
				if buildErr != nil {
					return result{data: data}, fmt.Errorf("build failed (%w) and restore failed: %w", buildErr, restoreErr)
				}
				return result{data: data}, fmt.Errorf("build succeeded but restore failed: %w", restoreErr)
			}
			if len(restoreRes.Conflicts) > 0 {
				return result{data: data}, exitcode.New(exitcode.StagingLocked, fmt.Errorf("restore conflict on %d file(s) after build", len(restoreRes.Conflicts)))
			}
			if buildErr != nil {
				return result{data: data}, fmt.Errorf("build command failed (source tree was cleanly restored): %w", buildErr)
			}
			human := fmt.Sprintf("wrap complete: build %s succeeded, source tree 100%% restored (%d file(s)), evidence=%s",
				applyRes.BuildID, restoreRes.Restored, applyRes.EvidencePath)
			return result{data: data, human: human}, nil
		}),
	}
	c.Flags().StringVar(&buildID, "build-id", "", "explicit build identifier")
	c.Flags().StringVar(&gitCommit, "commit", "", "git commit hash recorded in evidence.seal")
	c.Flags().BoolVar(&skipAudit, "skip-audit", false, "skip pre-release leak audit before staging")
	return c
}
