// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"

	"golang.org/x/crypto/chacha20"
)

// Stream provides a cross-platform deterministic pseudo-random stream backed
// by ChaCha20 (PRD §4.1). Use it anywhere reproducible key-driven selection or
// permutation is required (watermark block order, canary sampling).
type Stream struct {
	cipher *chacha20.Cipher
}

// NewStream creates a ChaCha20 keystream from a 32-byte derived sub-key and a
// 12-byte domain nonce. Identical inputs yield bit-identical streams on every
// OS and CPU architecture.
func NewStream(subKey []byte, nonce [chacha20.NonceSize]byte) (*Stream, error) {
	if len(subKey) != chacha20.KeySize {
		return nil, fmt.Errorf("chacha20 sub-key must be %d bytes, got %d", chacha20.KeySize, len(subKey))
	}
	c, err := chacha20.NewUnauthenticatedCipher(subKey, nonce[:])
	if err != nil {
		return nil, err
	}
	return &Stream{cipher: c}, nil
}

// Read fills p with deterministic pseudo-random bytes.
func (s *Stream) Read(p []byte) (int, error) {
	if s == nil || s.cipher == nil {
		return 0, errors.New("nil crypto stream")
	}
	for i := range p {
		p[i] = 0
	}
	s.cipher.XORKeyStream(p, p)
	return len(p), nil
}

// Uint64 returns the next deterministic uint64.
func (s *Stream) Uint64() uint64 {
	var buf [8]byte
	_, _ = s.Read(buf[:])
	return binary.BigEndian.Uint64(buf[:])
}

// Intn returns a uniform deterministic integer in [0, n) using rejection
// sampling (no modulo bias). Panics if n <= 0.
func (s *Stream) Intn(n int) int {
	if n <= 0 {
		panic("crypto.Stream.Intn: n must be > 0")
	}
	un := uint64(n)
	if un&(un-1) == 0 {
		return int(s.Uint64() & (un - 1)) //nolint:gosec // masked to < n
	}
	// Lemire's rejection method for unbiased range reduction.
	hi, lo := bits.Mul64(s.Uint64(), un)
	if lo < un {
		t := (-un) % un
		for lo < t {
			hi, lo = bits.Mul64(s.Uint64(), un)
		}
	}
	return int(hi) //nolint:gosec // hi < n
}

// HMACSHA256 computes HMAC-SHA256(key, parts...).
func HMACSHA256(key []byte, parts ...[]byte) []byte {
	m := hmac.New(sha256.New, key)
	for _, p := range parts {
		m.Write(p)
	}
	return m.Sum(nil)
}
