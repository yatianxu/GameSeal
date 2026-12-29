// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package crypto

import (
	"bytes"
	"testing"
)

func TestStreamDeterministic(t *testing.T) {
	k, _ := GenerateKey(zeroReader{})
	sub, err := k.Derive("proj-stream", PurposeWatermark)
	if err != nil {
		t.Fatal(err)
	}
	var nonce [12]byte
	nonce[0] = 1

	s1, err := NewStream(sub, nonce)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := NewStream(sub, nonce)
	if err != nil {
		t.Fatal(err)
	}

	b1, b2 := make([]byte, 64), make([]byte, 64)
	_, _ = s1.Read(b1)
	_, _ = s2.Read(b2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("ChaCha20 streams must be bit-identical")
	}

	for i := 0; i < 100; i++ {
		v1, v2 := s1.Intn(128), s2.Intn(128)
		if v1 != v2 || v1 < 0 || v1 >= 128 {
			t.Fatalf("Intn mismatch or out of bounds: %d vs %d", v1, v2)
		}
	}
	// Non-power-of-two range.
	for i := 0; i < 100; i++ {
		v := s1.Intn(37)
		if v < 0 || v >= 37 {
			t.Fatalf("Intn(37) out of bounds: %d", v)
		}
	}
}

func TestStreamRejectsBadKeyLen(t *testing.T) {
	var nonce [12]byte
	if _, err := NewStream([]byte("short"), nonce); err == nil {
		t.Fatal("expected error for short key")
	}
}
