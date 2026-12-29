// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package watermark

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
)

func TestPayloadRoundTrip(t *testing.T) {
	k, _ := crypto.GenerateKey(nil)
	kTag, err := k.Derive("my-indie-game", crypto.PurposeTag)
	if err != nil {
		t.Fatal(err)
	}
	want := Payload{
		Version:   PayloadVersionV1,
		AuthorTag: ComputeAuthorTag(kTag, "my-indie-game"),
		BuildTag:  0x1234,
		AssetTag:  0xABCD,
	}
	raw, err := want.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	// Single bit flip anywhere must fail CRC-8.
	for i := range raw {
		corrupt := raw
		corrupt[i] ^= 0x01
		if _, err := Decode(corrupt); err == nil {
			t.Fatalf("bit flip at byte %d should fail CRC-8", i)
		}
	}
}

func TestDecodeImagePNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.NRGBA{R: 128, G: 64, B: 32, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	decoded, format, err := DecodeImage(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if format != "png" || decoded.Bounds().Dx() != 8 {
		t.Fatalf("unexpected decoded image: format=%s bounds=%v", format, decoded.Bounds())
	}
}
