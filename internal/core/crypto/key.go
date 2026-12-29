// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package crypto implements local key management and HKDF-SHA256 domain
// separated sub-key derivation (PRD §4.1).
//
// Key file format: "gsk_v1_" + 64 lowercase hex chars (256-bit secret).
// The fixed prefix exists solely so that pre-commit hooks and CI can block
// accidental commits; it is never embedded into game assets.
package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/hkdf"
)

// KeyPrefix marks GameSeal secrets so they can be detected by scanners.
const KeyPrefix = "gsk_v1_"

// EnvSecret is the environment variable used to inject the key in CI.
const EnvSecret = "GAMESEAL_SECRET"

// Purpose is an isolated derivation domain.
type Purpose string

const (
	PurposeWatermark Purpose = "wm"     // K_wm：水印选点与置乱
	PurposeCanary    Purpose = "canary" // K_canary：金丝雀选点
	PurposeTag       Purpose = "tag"    // K_tag：作者防伪签名
	PurposeSeal      Purpose = "seal"   // K_seal：AES-256-GCM 存证包
)

// ErrInvalidKey is returned for malformed key material.
var ErrInvalidKey = errors.New("invalid gameseal key")

// MasterKey is the 256-bit local secret. Never log or serialize it.
type MasterKey struct{ b [32]byte }

// GenerateKey creates a new random master key.
func GenerateKey(r io.Reader) (MasterKey, error) {
	if r == nil {
		r = rand.Reader
	}
	var k MasterKey
	if _, err := io.ReadFull(r, k.b[:]); err != nil {
		return MasterKey{}, fmt.Errorf("generate key: %w", err)
	}
	return k, nil
}

// ParseKey parses the textual key format.
func ParseKey(s string) (MasterKey, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, KeyPrefix) {
		return MasterKey{}, fmt.Errorf("%w: missing %q prefix", ErrInvalidKey, KeyPrefix)
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(s, KeyPrefix))
	if err != nil || len(raw) != 32 {
		return MasterKey{}, fmt.Errorf("%w: expected 64 hex chars", ErrInvalidKey)
	}
	var k MasterKey
	copy(k.b[:], raw)
	return k, nil
}

// Encode returns the textual key format. Only for writing the key file.
func (k MasterKey) Encode() string { return KeyPrefix + hex.EncodeToString(k.b[:]) }

// Fingerprint returns a redacted, non-reversible identifier safe for UI/logs.
func (k MasterKey) Fingerprint() string {
	m := hmac.New(sha256.New, k.b[:])
	m.Write([]byte("gameseal/v1/fingerprint"))
	return "gsk:" + hex.EncodeToString(m.Sum(nil)[:6])
}

// String redacts the key so it can never leak via fmt / logs.
func (k MasterKey) String() string { return k.Fingerprint() }

// GoString redacts the key for %#v.
func (k MasterKey) GoString() string { return k.Fingerprint() }

// Derive returns a 32-byte sub-key bound to projectID and purpose.
// Per PRD the derivation never mixes in file names, so renamed assets
// remain extractable.
func (k MasterKey) Derive(projectID string, p Purpose) ([]byte, error) {
	if projectID == "" {
		return nil, errors.New("derive: empty project_id")
	}
	info := []byte("gameseal/v1/" + string(p))
	r := hkdf.New(sha256.New, k.b[:], []byte(projectID), info)
	out := make([]byte, 32)
	if _, err := io.ReadFull(r, out); err != nil {
		return nil, err
	}
	return out, nil
}
