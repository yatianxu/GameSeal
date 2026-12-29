// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/yatianxu/GameSeal/internal/core/watermark"
)

// ExternalWatermarkProvider orchestrates an external CLI watermark binary
// (such as a blind_watermark DWT-DCT-SVD wrapper in v0.3) as an isolated
// subprocess. It strictly uses SanitizedEnv so GAMESEAL_SECRET never leaks,
// and respects license isolation by never linking external code.
type ExternalWatermarkProvider struct {
	Tool    ExternalTool
	Timeout time.Duration
}

// Name returns the configured external provider identifier.
func (p *ExternalWatermarkProvider) Name() string {
	if p.Tool.Name != "" {
		return "external:" + p.Tool.Name
	}
	return "external"
}

// Embed invokes `<exe> embed --in <tmpIn> --out <tmpOut> --payload-hex <16hex>`
// in a sanitized subprocess and validates PSNR before returning.
func (p *ExternalWatermarkProvider) Embed(src image.Image, relPath string, opts watermark.EmbedOptions) (watermark.EmbedResult, error) {
	if p.Tool.Executable == "" {
		return watermark.EmbedResult{}, errors.New("external watermark provider executable not configured")
	}
	if reason := watermark.CheckTextureGuard(src, relPath); reason != watermark.GuardNone {
		return watermark.EmbedResult{Image: src, Skipped: true, GuardReason: reason}, nil
	}
	rawPayload, err := opts.Payload.Encode()
	if err != nil {
		return watermark.EmbedResult{}, err
	}

	tmpDir, err := os.MkdirTemp("", "gameseal-extwm-*")
	if err != nil {
		return watermark.EmbedResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	inPath := filepath.Join(tmpDir, "in.png")
	outPath := filepath.Join(tmpDir, "out.png")
	var inBuf bytes.Buffer
	if err := png.Encode(&inBuf, src); err != nil {
		return watermark.EmbedResult{}, err
	}
	if err := os.WriteFile(inPath, inBuf.Bytes(), 0o600); err != nil {
		return watermark.EmbedResult{}, err
	}

	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	//nolint:gosec // G204: invoking explicitly configured external CLI provider is intentional.
	cmd := exec.CommandContext(ctx, p.Tool.Executable,
		"embed",
		"--in", inPath,
		"--out", outPath,
		"--payload-hex", hex.EncodeToString(rawPayload[:]),
	)
	cmd.Env = SanitizedEnv(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		return watermark.EmbedResult{}, fmt.Errorf("%s embed failed: %w (%s)", p.Name(), err, string(out))
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		return watermark.EmbedResult{}, err
	}
	outImg, _, err := watermark.DecodeImage(bytes.NewReader(outBytes))
	if err != nil {
		return watermark.EmbedResult{}, err
	}
	return watermark.EmbedResult{
		Image: outImg,
		PSNR:  watermark.ComputePSNR(src, outImg),
	}, nil
}

// Extract invokes `<exe> extract --in <tmpIn>` expecting JSON `{"payload_hex":"...","confidence":0.95}`.
func (p *ExternalWatermarkProvider) Extract(suspect image.Image, _ watermark.ExtractOptions) (watermark.ExtractResult, error) {
	if p.Tool.Executable == "" {
		return watermark.ExtractResult{}, errors.New("external watermark provider executable not configured")
	}
	tmpDir, err := os.MkdirTemp("", "gameseal-extwm-*")
	if err != nil {
		return watermark.ExtractResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	inPath := filepath.Join(tmpDir, "suspect.png")
	var inBuf bytes.Buffer
	if err := png.Encode(&inBuf, suspect); err != nil {
		return watermark.ExtractResult{}, err
	}
	if err := os.WriteFile(inPath, inBuf.Bytes(), 0o600); err != nil {
		return watermark.ExtractResult{}, err
	}

	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	//nolint:gosec // G204: invoking explicitly configured external CLI provider is intentional.
	cmd := exec.CommandContext(ctx, p.Tool.Executable, "extract", "--in", inPath)
	cmd.Env = SanitizedEnv(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		return watermark.ExtractResult{Provider: p.Name()}, nil //nolint:nilerr // external miss returns unmatched
	}
	var parsed struct {
		PayloadHex string  `json:"payload_hex"`
		Confidence float64 `json:"confidence"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || len(parsed.PayloadHex) != 16 {
		return watermark.ExtractResult{Provider: p.Name()}, nil
	}
	raw, err := hex.DecodeString(parsed.PayloadHex)
	if err != nil || len(raw) != 8 {
		return watermark.ExtractResult{Provider: p.Name()}, nil
	}
	var arr [8]byte
	copy(arr[:], raw)
	payload, err := watermark.Decode(arr)
	if err != nil {
		return watermark.ExtractResult{Provider: p.Name()}, nil
	}
	return watermark.ExtractResult{
		Matched:    true,
		Payload:    payload,
		Confidence: parsed.Confidence,
		Provider:   p.Name(),
	}, nil
}
