// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package canary

import "github.com/yatianxu/GameSeal/internal/core/watermark"

// Defaults matching PRD §4.3.
const (
	DefaultSampleRate          = 0.30
	DefaultMaxRelativeError    = 1e-4
	HighConfidencePValueCutoff = 1e-9
)

// DefaultSkipKeys are semantic identifiers that must never be perturbed.
var DefaultSkipKeys = []string{"id", "version", "timestamp", "created_at", "updated_at"}

// Options configures JSON canary injection.
type Options struct {
	KeyCanary  []byte
	Payload    watermark.Payload
	FloatTail  bool     // Channel A (default on)
	ZeroWidth  bool     // Channel B (default off; verify font rendering first)
	SampleRate float64  // default 0.30
	MaxRelErr  float64  // default 1e-4
	SkipKeys   []string // field names skipped by Channel A
}

// FloatRecord stores a controlled float tail in evidence.seal so Level 2
// keyless binomial matching can survive AI field-renaming attacks.
type FloatRecord struct {
	JSONPath       string  `json:"json_path"`
	Original       float64 `json:"original"`
	Watermarked    float64 `json:"watermarked"`
	ControlledTail string  `json:"controlled_tail"`
}

// InjectResult captures mutated JSON and forensic records for evidence.seal.
type InjectResult struct {
	Data    []byte        `json:"-"`
	Records []FloatRecord `json:"records"`
}

// ExtractMode distinguishes structured vs. keyless statistical recovery.
type ExtractMode string

const (
	ModeLevel1Structured ExtractMode = "level1_structured"
	ModeLevel2Keyless    ExtractMode = "level2_keyless"
)

// ExtractResult is returned by forensic JSON verification.
type ExtractResult struct {
	Matched         bool              `json:"matched"`
	Mode            ExtractMode       `json:"mode"`
	Payload         watermark.Payload `json:"payload"`
	MatchedTails    int               `json:"matched_tails"`
	TotalCandidates int               `json:"total_candidates"`
	PValue          float64           `json:"p_value"`
	HighConfidence  bool              `json:"high_confidence"` // PValue < 1e-9
}

// Codec injects and extracts JSON data canaries.
type Codec interface {
	Inject(jsonBytes []byte, opts Options) (InjectResult, error)
	ExtractStructured(suspect []byte, keyCanary []byte) (ExtractResult, error)
	ExtractKeyless(suspect []byte, known []FloatRecord) (ExtractResult, error)
}
