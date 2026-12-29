// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package crypto

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// zeroReader yields a deterministic all-zero stream; test-only key material
// is always generated at runtime and never committed.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

func TestRoundTrip(t *testing.T) {
	k, err := GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	k2, err := ParseKey(k.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if k2 != k {
		t.Fatal("round trip mismatch")
	}
}

func TestParseRejects(t *testing.T) {
	for _, s := range []string{"", "gsk_v1_zz", "abc", KeyPrefix + strings.Repeat("0", 62)} {
		if _, err := ParseKey(s); err == nil {
			t.Errorf("ParseKey(%q) should fail", s)
		}
	}
}

func TestNoLeakViaFormatting(t *testing.T) {
	k, _ := GenerateKey(nil)
	secret := strings.TrimPrefix(k.Encode(), KeyPrefix)
	for _, s := range []string{fmt.Sprint(k), fmt.Sprintf("%v %+v %#v %s", k, k, k, k)} {
		if strings.Contains(s, secret) || strings.Contains(s, KeyPrefix) {
			t.Fatalf("key leaked through formatting: %s", s)
		}
	}
}

func TestDeriveDomainSeparation(t *testing.T) {
	k, _ := GenerateKey(zeroReader{})
	seen := map[string]Purpose{}
	for _, p := range []Purpose{PurposeWatermark, PurposeCanary, PurposeTag, PurposeSeal} {
		d, err := k.Derive("proj", p)
		if err != nil {
			t.Fatal(err)
		}
		if prev, ok := seen[string(d)]; ok {
			t.Fatalf("purpose %s collides with %s", p, prev)
		}
		seen[string(d)] = p
	}
	a, _ := k.Derive("proj-a", PurposeWatermark)
	b, _ := k.Derive("proj-b", PurposeWatermark)
	if bytes.Equal(a, b) {
		t.Fatal("project_id must change derived key")
	}
	again, _ := k.Derive("proj-a", PurposeWatermark)
	if !bytes.Equal(a, again) {
		t.Fatal("derivation must be deterministic")
	}
	if _, err := k.Derive("", PurposeSeal); err == nil {
		t.Fatal("empty project id must fail")
	}
}
