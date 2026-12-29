// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"io"
)

// Envelope is the standard --json output shape for every command:
// {ok, command, exit_code, duration_ms, data, warnings, error}.
type Envelope struct {
	OK         bool     `json:"ok"`
	Command    string   `json:"command"`
	ExitCode   int      `json:"exit_code"`
	DurationMS int64    `json:"duration_ms"`
	Data       any      `json:"data"`
	Warnings   []string `json:"warnings"`
	Error      *string  `json:"error"`
}

func writeEnvelope(w io.Writer, e Envelope) error {
	if e.Warnings == nil {
		e.Warnings = []string{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(e)
}
