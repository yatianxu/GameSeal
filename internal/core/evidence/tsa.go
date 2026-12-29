// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package evidence

import (
	"bytes"
	"context"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"time"
)

var (
	oidSHA256 = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}

	// ErrTSAFailed indicates an invalid or rejected RFC 3161 timestamp token.
	ErrTSAFailed = errors.New("rfc3161 timestamp verification failed")
)

type algorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type messageImprint struct {
	HashAlgorithm algorithmIdentifier
	HashedMessage []byte
}

type timeStampReq struct {
	Version        int
	MessageImprint messageImprint
	Nonce          *big.Int `asn1:"optional"`
	CertReq        bool     `asn1:"optional,default:false"`
}

type pkiStatusInfo struct {
	Status int
}

type timeStampResp struct {
	Status         pkiStatusInfo
	TimeStampToken asn1.RawValue `asn1:"optional"`
}

// BuildRFC3161Request builds a minimal DER-encoded RFC 3161 TimeStampReq
// carrying ONLY the 32-byte SHA-256 digest (zero source code or asset data).
func BuildRFC3161Request(digest [32]byte) ([]byte, error) {
	req := timeStampReq{
		Version: 1,
		MessageImprint: messageImprint{
			HashAlgorithm: algorithmIdentifier{
				Algorithm:  oidSHA256,
				Parameters: asn1.NullRawValue,
			},
			HashedMessage: digest[:],
		},
		CertReq: true,
	}
	return asn1.Marshal(req)
}

// FetchRFC3161Token posts ONLY the 32-byte digest to tsaURL and returns the
// DER-encoded TimeStampResp.
func FetchRFC3161Token(ctx context.Context, tsaURL string, digest [32]byte) ([]byte, error) {
	body, err := BuildRFC3161Request(digest)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tsaURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/timestamp-query")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", ErrTSAFailed, resp.StatusCode)
	}
	tsr, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if err := VerifyRFC3161Token(tsr, digest); err != nil {
		return nil, err
	}
	return tsr, nil
}

// VerifyRFC3161Token performs offline structural validation of a DER RFC 3161
// TimeStampResp: checks PKIStatus (0=granted, 1=grantedWithMods) and confirms
// the signed token embeds the exact 32-byte seal_sha256 digest.
func VerifyRFC3161Token(tsr []byte, expectedDigest [32]byte) error {
	var resp timeStampResp
	if _, err := asn1.Unmarshal(tsr, &resp); err != nil {
		return fmt.Errorf("%w: invalid ASN.1: %w", ErrTSAFailed, err)
	}
	if resp.Status.Status != 0 && resp.Status.Status != 1 {
		return fmt.Errorf("%w: TSA rejected with PKIStatus=%d", ErrTSAFailed, resp.Status.Status)
	}
	if len(resp.TimeStampToken.FullBytes) == 0 {
		return fmt.Errorf("%w: missing TimeStampToken", ErrTSAFailed)
	}
	if !bytes.Contains(resp.TimeStampToken.FullBytes, expectedDigest[:]) {
		return fmt.Errorf("%w: token does not contain expected seal_sha256 digest", ErrTSAFailed)
	}
	return nil
}

// VerifyEmbeddedTSR verifies Envelope.RFC3161TSRB64 offline if present.
func (e Envelope) VerifyEmbeddedTSR() (bool, error) {
	if e.RFC3161TSRB64 == "" {
		return false, nil
	}
	digest, err := e.DigestBytes()
	if err != nil {
		return false, err
	}
	tsr, err := base64.StdEncoding.DecodeString(e.RFC3161TSRB64)
	if err != nil {
		return false, fmt.Errorf("%w: bad base64: %w", ErrTSAFailed, err)
	}
	if err := VerifyRFC3161Token(tsr, digest); err != nil {
		return false, err
	}
	return true, nil
}
