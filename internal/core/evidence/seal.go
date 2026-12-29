// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package evidence

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/yatianxu/GameSeal/internal/core/canary"
)

// Magic identifies v1 GameSeal evidence packages.
const Magic = "GAMESEAL_EVIDENCE_V1"

var (
	// ErrIntegrityFailed indicates tampering with header, timestamp, or ciphertext.
	ErrIntegrityFailed = errors.New("evidence integrity verification failed")
	// ErrDecryptFailed indicates wrong key or AEAD authentication failure.
	ErrDecryptFailed = errors.New("evidence decryption failed")
)

// Envelope is the on-disk representation of evidence_<build_id>.seal (PRD §5.2):
// public plaintext header + AES-256-GCM ciphertext + optional RFC 3161 token.
type Envelope struct {
	Magic         string `json:"magic"`
	ProjectID     string `json:"project_id"`
	BuildID       string `json:"build_id"`
	CreatedAt     string `json:"created_at"` // RFC3339Nano UTC; bound into GCM AAD
	SealSHA256    string `json:"seal_sha256"`
	Nonce         string `json:"nonce"`
	Ciphertext    string `json:"ciphertext"`
	RFC3161TSRB64 string `json:"rfc3161_tsr_b64,omitempty"`
}

// AssetRecord records a single watermarked asset inside the encrypted payload.
type AssetRecord struct {
	RelPath         string  `json:"rel_path"`
	AssetTag        uint16  `json:"asset_tag"`
	OriginalSHA256  string  `json:"original_sha256"`
	ProtectedSHA256 string  `json:"protected_sha256"`
	PSNR            float64 `json:"psnr,omitempty"`
	Provider        string  `json:"provider"`
}

// Payload is encrypted with K_seal (AES-256-GCM) inside Envelope.Ciphertext.
type Payload struct {
	GitCommit      string               `json:"git_commit,omitempty"`
	KeyFingerprint string               `json:"key_fingerprint"`
	BuildTag       uint16               `json:"build_tag"`
	Assets         []AssetRecord        `json:"assets"`
	Canaries       []canary.FloatRecord `json:"canaries,omitempty"`
}

// aad constructs the Layer-1 AEAD Additional Authenticated Data binding
// magic, project_id, build_id, and created_at.
func (e Envelope) aad() []byte {
	return []byte(e.Magic + "\x00" + e.ProjectID + "\x00" + e.BuildID + "\x00" + e.CreatedAt)
}

// computeSealSHA256 computes the Layer-2 public fingerprint over canonical
// outer header fields, nonce, and ciphertext (verifiable without private key).
func (e Envelope) computeSealSHA256() [32]byte {
	h := sha256.New()
	h.Write(e.aad())
	h.Write([]byte("\x00"))
	h.Write([]byte(e.Nonce))
	h.Write([]byte("\x00"))
	h.Write([]byte(e.Ciphertext))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// Seal encrypts payload with K_seal (32 bytes) and signs the outer envelope.
// If randReader is nil, crypto/rand.Reader is used.
func Seal(kSeal []byte, projectID, buildID string, createdAt time.Time, payload Payload, randReader io.Reader) (Envelope, error) {
	if len(kSeal) != 32 {
		return Envelope{}, fmt.Errorf("seal key must be 32 bytes, got %d", len(kSeal))
	}
	if projectID == "" || buildID == "" {
		return Envelope{}, errors.New("project_id and build_id are required")
	}
	if randReader == nil {
		randReader = rand.Reader
	}
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	plain, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	block, err := aes.NewCipher(kSeal)
	if err != nil {
		return Envelope{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return Envelope{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(randReader, nonce); err != nil {
		return Envelope{}, err
	}

	env := Envelope{
		Magic:     Magic,
		ProjectID: projectID,
		BuildID:   buildID,
		CreatedAt: createdAt.UTC().Format(time.RFC3339Nano),
		Nonce:     base64.StdEncoding.EncodeToString(nonce),
	}
	ct := gcm.Seal(nil, nonce, plain, env.aad())
	env.Ciphertext = base64.StdEncoding.EncodeToString(ct)
	digest := env.computeSealSHA256()
	env.SealSHA256 = hex.EncodeToString(digest[:])
	return env, nil
}

// VerifyPublic validates Layer-2 consistency (magic, timestamp format, and
// seal_sha256) WITHOUT requiring the private key.
func (e Envelope) VerifyPublic() error {
	if e.Magic != Magic {
		return fmt.Errorf("%w: unexpected magic %q", ErrIntegrityFailed, e.Magic)
	}
	if e.ProjectID == "" || e.BuildID == "" {
		return fmt.Errorf("%w: missing project_id or build_id", ErrIntegrityFailed)
	}
	if _, err := time.Parse(time.RFC3339Nano, e.CreatedAt); err != nil {
		return fmt.Errorf("%w: invalid created_at: %w", ErrIntegrityFailed, err)
	}
	want := e.computeSealSHA256()
	if e.SealSHA256 != hex.EncodeToString(want[:]) {
		return fmt.Errorf("%w: seal_sha256 mismatch", ErrIntegrityFailed)
	}
	return nil
}

// DigestBytes returns the 32-byte seal_sha256 digest suitable for writing into
// a Git Tag or sending to an RFC 3161 TSA (zero source uploaded).
func (e Envelope) DigestBytes() ([32]byte, error) {
	if err := e.VerifyPublic(); err != nil {
		return [32]byte{}, err
	}
	return e.computeSealSHA256(), nil
}

// Open verifies Layer-2 public integrity and Layer-1 AEAD authenticity using
// K_seal, returning the decrypted inner Payload.
func (e Envelope) Open(kSeal []byte) (Payload, error) {
	if err := e.VerifyPublic(); err != nil {
		return Payload{}, err
	}
	if len(kSeal) != 32 {
		return Payload{}, fmt.Errorf("%w: invalid K_seal length", ErrDecryptFailed)
	}
	nonce, err := base64.StdEncoding.DecodeString(e.Nonce)
	if err != nil {
		return Payload{}, fmt.Errorf("%w: bad nonce encoding", ErrDecryptFailed)
	}
	ct, err := base64.StdEncoding.DecodeString(e.Ciphertext)
	if err != nil {
		return Payload{}, fmt.Errorf("%w: bad ciphertext encoding", ErrDecryptFailed)
	}
	block, err := aes.NewCipher(kSeal)
	if err != nil {
		return Payload{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return Payload{}, err
	}
	if len(nonce) != gcm.NonceSize() {
		return Payload{}, fmt.Errorf("%w: bad nonce size", ErrDecryptFailed)
	}
	plain, err := gcm.Open(nil, nonce, ct, e.aad())
	if err != nil {
		return Payload{}, fmt.Errorf("%w: %w", ErrDecryptFailed, err)
	}
	var p Payload
	if err := json.Unmarshal(plain, &p); err != nil {
		return Payload{}, fmt.Errorf("%w: decode payload: %w", ErrDecryptFailed, err)
	}
	return p, nil
}
