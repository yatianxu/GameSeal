// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"strings"
	"testing"
)

func TestSanitizedEnvStripsSecrets(t *testing.T) {
	in := []string{
		"PATH=/usr/bin",
		"GAMESEAL_SECRET=gsk_v1_redacted",
		"gameseal_secret=lower",
		"GAMESEAL_KEY_PATH=/tmp/x",
		"HOME=/tmp/home",
	}
	got := SanitizedEnv(in)
	for _, kv := range got {
		if strings.Contains(strings.ToUpper(kv), "GAMESEAL_SECRET") || strings.Contains(strings.ToUpper(kv), "GAMESEAL_KEY") {
			t.Fatalf("secret env var leaked: %s", kv)
		}
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 safe env vars, got %v", got)
	}
}
