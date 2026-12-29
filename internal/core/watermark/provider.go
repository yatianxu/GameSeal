// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package watermark

import (
	"image"
	_ "image/jpeg" // Register standard JPEG decoder.
	_ "image/png"  // Register standard PNG decoder.
	"io"

	_ "golang.org/x/image/webp" // Register pure-Go WebP decoder (PRD §7).
)

// GuardReason explains why a texture was skipped by the 4-layer game texture
// protection gate (PRD §4.2).
type GuardReason string

const (
	GuardNone               GuardReason = ""
	GuardNameOrMask         GuardReason = "normal_or_mask_name"
	GuardNormalMapHeuristic GuardReason = "normal_map_heuristic"
	GuardSmallOrPixelArt    GuardReason = "small_or_pixel_art"
	GuardAlphaInsufficient  GuardReason = "alpha_channel_coverage"
	GuardSmoothTexture      GuardReason = "smooth_low_variance"
)

// EmbedOptions controls watermark embedding.
type EmbedOptions struct {
	// KeyWM is the 32-byte HKDF-derived K_wm (never bound to filename).
	KeyWM []byte
	// Payload is the 64-bit compact identifier embedded into the texture.
	Payload Payload
	// MinPSNR is the minimum acceptable PSNR in dB (default 38 dB; lowers
	// embedding strength automatically if violated).
	MinPSNR float64
	// Strength overrides the default DCT delta step when > 0.
	Strength float64
}

// EmbedResult describes the outcome of embedding into one texture.
type EmbedResult struct {
	Image       image.Image `json:"-"`
	Skipped     bool        `json:"skipped"`
	GuardReason GuardReason `json:"guard_reason,omitempty"`
	PSNR        float64     `json:"psnr"`
	BlocksUsed  int         `json:"blocks_used"`
}

// ExtractOptions controls blind extraction.
type ExtractOptions struct {
	KeyWM []byte
	// ExpectedAuthorTag, when non-zero, filters candidate phase offsets.
	ExpectedAuthorTag uint32
}

// ExtractResult describes a blind extraction result.
type ExtractResult struct {
	Matched    bool    `json:"matched"`
	Payload    Payload `json:"payload"`
	Confidence float64 `json:"confidence"`
	PhaseX     int     `json:"phase_x"`
	PhaseY     int     `json:"phase_y"`
	ECCFixed   int     `json:"ecc_fixed"`
	Provider   string  `json:"provider"`
}

// Provider is the unified interface implemented by both the built-in pure Go
// 8x8 DCT + RS(16,8) engine and optional external CLI subprocess providers
// (e.g. blind_watermark in v0.3).
type Provider interface {
	Name() string
	Embed(src image.Image, relPath string, opts EmbedOptions) (EmbedResult, error)
	Extract(suspect image.Image, opts ExtractOptions) (ExtractResult, error)
}

// DecodeImage decodes PNG, JPEG, or WebP images using pure Go decoders.
func DecodeImage(r io.Reader) (image.Image, string, error) {
	return image.Decode(r)
}
