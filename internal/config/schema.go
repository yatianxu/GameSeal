// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package config loads and validates gameseal.yaml and the local key.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/yatianxu/GameSeal/internal/core/assets"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/exitcode"
)

const (
	// FileName is the project config file name.
	FileName = "gameseal.yaml"
	// KeyFileName is the local secret file; it must never enter Git.
	KeyFileName = ".gameseal.key"
	// StagingDir is the WAL staging directory; it must never enter Git.
	StagingDir = ".gameseal-staging"
)

// GitignoreEntries are appended to the user's .gitignore by `gameseal init`.
var GitignoreEntries = []string{KeyFileName, StagingDir + "/", "evidence_*.seal", "*.tsr"}

// Config mirrors gameseal.yaml (schema version 1).
type Config struct {
	Version   int          `yaml:"version"`
	ProjectID string       `yaml:"project_id"`
	Engine    string       `yaml:"engine"` // unity | godot | generic
	Assets    AssetsCfg    `yaml:"assets"`
	Watermark WatermarkCfg `yaml:"watermark"`
	Canary    CanaryCfg    `yaml:"canary"`
	Evidence  EvidenceCfg  `yaml:"evidence"`
	Providers ProvidersCfg `yaml:"providers,omitempty"`
	Build     BuildCfg     `yaml:"build,omitempty"`
}

type AssetsCfg struct {
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
}

type WatermarkCfg struct {
	Enabled  bool    `yaml:"enabled"`
	MinPSNR  float64 `yaml:"min_psnr"`
	Provider string  `yaml:"provider,omitempty"` // builtin-dct (default) | blind_watermark
}

type CanaryCfg struct {
	FloatTail bool `yaml:"float_tail"` // 通道 A，默认开启
	ZeroWidth bool `yaml:"zero_width"` // 通道 B，默认关闭
}

type EvidenceCfg struct {
	OutputDir     string `yaml:"output_dir"`
	RFC3161TSAURL string `yaml:"rfc3161_tsa_url"`
}

// ProvidersCfg configures optional external CLI subprocess tools (strictly
// process-isolated per PRD §7 license isolation).
type ProvidersCfg struct {
	BlindWatermarkCmd string `yaml:"blind_watermark_cmd,omitempty"`
	StyleShieldCmd    string `yaml:"style_shield_cmd,omitempty"` // optional Mist / Glaze CLI wrapper
}

// BuildCfg holds optional release packaging settings for `gameseal wrap` and
// the Web UI Release Pipeline.
type BuildCfg struct {
	Command string `yaml:"command,omitempty"`
}

var projectIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)

// Default returns a config populated with PRD defaults.
func Default(projectID, engine string) Config {
	return Config{
		Version:   1,
		ProjectID: projectID,
		Engine:    engine,
		Assets: AssetsCfg{
			Include: []string{"**/*.png", "**/*.jpg", "**/*.json"},
			Exclude: []string{"**/*_normal.*", "**/*_mask.*", "**/*.meta", "**/*.import"},
		},
		Watermark: WatermarkCfg{Enabled: true, MinPSNR: 38, Provider: "builtin-dct"},
		Canary:    CanaryCfg{FloatTail: true, ZeroWidth: false},
		Evidence:  EvidenceCfg{OutputDir: "evidence"},
	}
}

// Validate checks semantic constraints.
func (c Config) Validate() error {
	var errs []string
	if c.Version != 1 {
		errs = append(errs, fmt.Sprintf("unsupported version %d", c.Version))
	}
	if !projectIDRe.MatchString(c.ProjectID) {
		errs = append(errs, "project_id must match "+projectIDRe.String())
	}
	switch c.Engine {
	case "unity", "godot", "generic":
	default:
		errs = append(errs, "engine must be one of unity|godot|generic")
	}
	if c.Watermark.MinPSNR < 30 || c.Watermark.MinPSNR > 60 {
		errs = append(errs, "watermark.min_psnr must be within [30,60]")
	}
	switch c.Watermark.Provider {
	case "", "builtin-dct", "blind_watermark":
	default:
		errs = append(errs, "watermark.provider must be builtin-dct or blind_watermark")
	}
	if _, err := assets.NewMatcher(c.Assets.Include, c.Assets.Exclude); err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return exitcode.New(exitcode.Usage, errors.New("invalid config: "+strings.Join(errs, "; ")))
	}
	return nil
}

// Load reads and validates gameseal.yaml from dir.
func Load(dir string) (Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return Config{}, exitcode.New(exitcode.Usage, err)
	}
	var c Config
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, exitcode.New(exitcode.Usage, fmt.Errorf("parse %s: %w", FileName, err))
	}
	return c, c.Validate()
}

// LoadKey resolves the master key: GAMESEAL_SECRET takes precedence (CI),
// otherwise <dir>/.gameseal.key which must be 0600 on POSIX.
func LoadKey(dir string) (crypto.MasterKey, error) {
	if v, ok := os.LookupEnv(crypto.EnvSecret); ok && v != "" {
		k, err := crypto.ParseKey(v)
		return k, exitcode.New(exitcode.Key, err)
	}
	p := filepath.Join(dir, KeyFileName)
	st, err := os.Stat(p)
	if err != nil {
		return crypto.MasterKey{}, exitcode.New(exitcode.Key, fmt.Errorf("key not found (run `gameseal init` or set %s): %w", crypto.EnvSecret, err))
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		return crypto.MasterKey{}, exitcode.New(exitcode.Key, fmt.Errorf("%s permissions are %o, must be 0600", KeyFileName, st.Mode().Perm()))
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return crypto.MasterKey{}, exitcode.New(exitcode.Key, err)
	}
	k, err := crypto.ParseKey(string(b))
	return k, exitcode.New(exitcode.Key, err)
}
