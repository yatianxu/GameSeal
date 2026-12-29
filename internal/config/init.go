// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/exitcode"
)

// InitResult describes what `gameseal init` did.
type InitResult struct {
	ConfigPath     string   `json:"config_path"`
	KeyPath        string   `json:"key_path"`
	KeyFingerprint string   `json:"key_fingerprint"`
	KeyCreated     bool     `json:"key_created"`
	GitignoreAdded []string `json:"gitignore_added"`
}

// Init creates gameseal.yaml, a 0600 .gameseal.key (if absent) and makes sure
// .gitignore protects secrets and staging data. It never overwrites an
// existing key.
func Init(dir, projectID, engine string) (InitResult, error) {
	res := InitResult{
		ConfigPath: filepath.Join(dir, FileName),
		KeyPath:    filepath.Join(dir, KeyFileName),
	}
	cfg := Default(projectID, engine)
	if err := cfg.Validate(); err != nil {
		return res, err
	}
	if _, err := os.Stat(res.ConfigPath); err == nil {
		return res, exitcode.New(exitcode.Usage, fmt.Errorf("%s already exists", FileName))
	}
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return res, err
	}
	header := "# GameSeal project config. Safe to commit. Docs: docs/configuration.md\n"
	//nolint:gosec // G306: gameseal.yaml holds no secrets and is meant to be committed/shared.
	if err := os.WriteFile(res.ConfigPath, append([]byte(header), b...), 0o644); err != nil {
		return res, err
	}

	// Key: create exclusively; reuse if present.
	f, err := os.OpenFile(res.KeyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	switch {
	case err == nil:
		k, gerr := crypto.GenerateKey(nil)
		if gerr != nil {
			_ = f.Close()
			return res, exitcode.New(exitcode.Key, gerr)
		}
		if _, werr := f.WriteString(k.Encode() + "\n"); werr != nil {
			_ = f.Close()
			return res, exitcode.New(exitcode.Key, werr)
		}
		if cerr := f.Close(); cerr != nil {
			return res, exitcode.New(exitcode.Key, cerr)
		}
		res.KeyCreated = true
	case errors.Is(err, os.ErrExist):
	default:
		return res, exitcode.New(exitcode.Key, err)
	}
	k, err := LoadKey(dir)
	if err != nil {
		return res, err
	}
	res.KeyFingerprint = k.Fingerprint()

	added, err := ensureGitignore(filepath.Join(dir, ".gitignore"))
	res.GitignoreAdded = added
	return res, err
}

func ensureGitignore(path string) ([]string, error) {
	existing := map[string]bool{}
	if f, err := os.Open(path); err == nil {
		s := bufio.NewScanner(f)
		for s.Scan() {
			existing[strings.TrimSpace(s.Text())] = true
		}
		_ = f.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var missing []string
	for _, e := range GitignoreEntries {
		if !existing[e] {
			missing = append(missing, e)
		}
	}
	if len(missing) == 0 {
		return []string{}, nil
	}
	//nolint:gosec // G302: .gitignore is a normal, shared project file.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	_, err = fmt.Fprintf(f, "\n# GameSeal: secrets & staging (added by `gameseal init`)\n%s\n", strings.Join(missing, "\n"))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return missing, err
}
