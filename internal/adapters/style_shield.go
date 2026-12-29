// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// StyleShieldProvider invokes an optional external visual adversarial
// perturbation tool (such as Mist or Glaze) as a strictly isolated subprocess
// so license boundaries and private keys (via SanitizedEnv) are never breached.
type StyleShieldProvider struct {
	CommandLine string
	Timeout     time.Duration
}

// Shield runs `<CommandLine> --in <inPath> --out <outPath>` with SanitizedEnv.
func (p *StyleShieldProvider) Shield(ctx context.Context, inPath, outPath string) error {
	fields := strings.Fields(p.CommandLine)
	if len(fields) == 0 {
		return errors.New("style_shield_cmd is not configured")
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := append(append([]string(nil), fields[1:]...), "--in", inPath, "--out", outPath)
	//nolint:gosec // G204: invoking explicitly user-configured external Mist/Glaze subprocess is intentional.
	cmd := exec.CommandContext(tctx, fields[0], args...)
	cmd.Env = SanitizedEnv(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("style shield failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
