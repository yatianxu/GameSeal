// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package watermark

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
)

const (
	// PayloadVersionV1 is the 4-bit version header for v1 64-bit payloads.
	PayloadVersionV1 uint8 = 1

	maxVersion   = 0x0F
	maxAuthorTag = (1 << 20) - 1
)

// ErrInvalidPayload indicates a malformed payload or failed CRC-8 check.
var ErrInvalidPayload = errors.New("invalid watermark payload")

// Payload is the 64-bit compact watermark payload (PRD §4.2):
//
//	ver (4b) | author_tag (20b) | build_tag (16b) | asset_tag (16b) | crc8 (8b)
//
// Encoded as 8 bytes, then expanded by RS(16,8) into a 128-bit codeword.
type Payload struct {
	Version   uint8  `json:"version"`
	AuthorTag uint32 `json:"author_tag"` // 20-bit truncated HMAC(K_tag, project_id)
	BuildTag  uint16 `json:"build_tag"`
	AssetTag  uint16 `json:"asset_tag"`
}

// ComputeAuthorTag derives the 20-bit anti-forgery author tag from K_tag and
// project_id.
func ComputeAuthorTag(kTag []byte, projectID string) uint32 {
	mac := crypto.HMACSHA256(kTag, []byte("author-tag/v1/"), []byte(projectID))
	raw := uint32(mac[0])<<16 | uint32(mac[1])<<8 | uint32(mac[2])
	return raw >> 4 // top 20 bits
}

// Encode packs Payload into 8 big-endian bytes with trailing CRC-8.
func (p Payload) Encode() ([8]byte, error) {
	var out [8]byte
	if p.Version == 0 || p.Version > maxVersion {
		return out, fmt.Errorf("%w: version %d out of range [1,15]", ErrInvalidPayload, p.Version)
	}
	if p.AuthorTag > maxAuthorTag {
		return out, fmt.Errorf("%w: author_tag exceeds 20 bits", ErrInvalidPayload)
	}
	// First 24 bits: 4-bit ver + 20-bit author_tag.
	head := uint32(p.Version)<<20 | (p.AuthorTag & maxAuthorTag)
	var headBuf [4]byte
	binary.BigEndian.PutUint32(headBuf[:], head)
	copy(out[0:3], headBuf[1:4])
	binary.BigEndian.PutUint16(out[3:5], p.BuildTag)
	binary.BigEndian.PutUint16(out[5:7], p.AssetTag)
	out[7] = crc8SMBUS(out[:7])
	return out, nil
}

// Decode unpacks an 8-byte buffer and verifies its CRC-8 checksum.
func Decode(raw [8]byte) (Payload, error) {
	if got, want := raw[7], crc8SMBUS(raw[:7]); got != want {
		return Payload{}, fmt.Errorf("%w: crc8 mismatch (got 0x%02x, want 0x%02x)", ErrInvalidPayload, got, want)
	}
	head := uint32(raw[0])<<16 | uint32(raw[1])<<8 | uint32(raw[2])
	p := Payload{
		Version:   uint8(head >> 20), //nolint:gosec // top 4 bits fit in uint8
		AuthorTag: head & maxAuthorTag,
		BuildTag:  binary.BigEndian.Uint16(raw[3:5]),
		AssetTag:  binary.BigEndian.Uint16(raw[5:7]),
	}
	if p.Version == 0 {
		return Payload{}, fmt.Errorf("%w: version 0", ErrInvalidPayload)
	}
	return p, nil
}

// crc8SMBUS computes CRC-8 with polynomial 0x07 (init 0x00, no reflect).
func crc8SMBUS(data []byte) byte {
	var crc byte
	for _, b := range data {
		crc ^= b
		for range 8 {
			if crc&0x80 != 0 {
				crc = (crc << 1) ^ 0x07
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
