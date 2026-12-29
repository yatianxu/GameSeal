// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package evidence

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
)

func TestSealAndOpen(t *testing.T) {
	mk, _ := crypto.GenerateKey(nil)
	kSeal, err := mk.Derive("my-game", crypto.PurposeSeal)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	want := Payload{
		GitCommit:      "8a82e5b",
		KeyFingerprint: mk.Fingerprint(),
		BuildTag:       42,
		Assets: []AssetRecord{{
			RelPath:         "Assets/hero.png",
			AssetTag:        7,
			OriginalSHA256:  "deadbeef",
			ProtectedSHA256: "cafebabe",
			PSNR:            41.2,
			Provider:        "builtin-dct",
		}},
	}

	env, err := Seal(kSeal, "my-game", "20261228-01", now, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.VerifyPublic(); err != nil {
		t.Fatalf("VerifyPublic failed: %v", err)
	}
	got, err := env.Open(kSeal)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if got.GitCommit != want.GitCommit || len(got.Assets) != 1 || got.Assets[0].AssetTag != 7 {
		t.Fatalf("payload mismatch: got %+v", got)
	}

	// Tampering with CreatedAt must fail BOTH VerifyPublic and AEAD Open
	// (even if an attacker recomputes seal_sha256!).
	tampered := env
	tampered.CreatedAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if err := tampered.VerifyPublic(); !errors.Is(err, ErrIntegrityFailed) {
		t.Fatalf("expected ErrIntegrityFailed, got %v", err)
	}
	recomputed := tampered.computeSealSHA256()
	tampered.SealSHA256 = hex.EncodeToString(recomputed[:])
	if _, err := tampered.Open(kSeal); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("AAD binding must reject timestamp forgery even with recomputed sha256, got %v", err)
	}

	// Flipping 1 bit in ciphertext must fail.
	ctBytes, _ := base64.StdEncoding.DecodeString(env.Ciphertext)
	ctBytes[0] ^= 0x01
	bitFlip := env
	bitFlip.Ciphertext = base64.StdEncoding.EncodeToString(ctBytes)
	recomputed = bitFlip.computeSealSHA256()
	bitFlip.SealSHA256 = hex.EncodeToString(recomputed[:])
	if _, err := bitFlip.Open(kSeal); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("ciphertext bit flip must fail AEAD, got %v", err)
	}

	// Wrong key must fail.
	otherMK, _ := crypto.GenerateKey(nil)
	otherKey, _ := otherMK.Derive("my-game", crypto.PurposeSeal)
	if _, err := env.Open(otherKey); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("wrong key must fail, got %v", err)
	}
}
