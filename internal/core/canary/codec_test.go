// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package canary

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/watermark"
)

func sampleGameBalanceJSON() []byte {
	var b strings.Builder
	b.WriteString(`{"version": 1.2, "units": [`)
	for i := range 30 {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id": %d, "hp": %d, "speed": %.4f, "crit_rate": %.4f, "armor_scale": %.4f, "lore": "Ancient guardian forged in the northern mountains number %02d."}`,
			1000+i, 100+i*10, 3.1415+float64(i)*0.17, 0.1234+float64(i)*0.013, 1.4567+float64(i)*0.09, i)
	}
	b.WriteString(`]}`)
	return []byte(b.String())
}

func TestCanaryLevel1AndLevel2SurvivesAIRename(t *testing.T) {
	mk, _ := crypto.GenerateKey(nil)
	kCanary, _ := mk.Derive("rpg-game", crypto.PurposeCanary)
	kTag, _ := mk.Derive("rpg-game", crypto.PurposeTag)

	want := watermark.Payload{
		Version:   watermark.PayloadVersionV1,
		AuthorTag: watermark.ComputeAuthorTag(kTag, "rpg-game"),
		BuildTag:  0x002A,
		AssetTag:  0x0007,
	}

	codec := NewCodec()
	res, err := codec.Inject(sampleGameBalanceJSON(), Options{
		KeyCanary: kCanary,
		Payload:   want,
		FloatTail: true,
		ZeroWidth: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Records) < 16 {
		t.Fatalf("expected >= 16 mutated floats, got %d", len(res.Records))
	}

	// Verify relative error strictly < 1e-4 and skipped keys untouched.
	for _, r := range res.Records {
		relErr := math.Abs(r.Watermarked-r.Original) / math.Abs(r.Original)
		if relErr >= 1e-4 {
			t.Fatalf("relErr %.2e >= 1e-4 at %s", relErr, r.JSONPath)
		}
		if strings.Contains(r.JSONPath, ".version") || strings.Contains(r.JSONPath, ".id") {
			t.Fatalf("skipped key was mutated: %s", r.JSONPath)
		}
	}

	// Level 1: direct structured recovery without evidence.seal.
	ext1, err := codec.ExtractStructured(res.Data, kCanary)
	if err != nil || !ext1.Matched || ext1.Payload != want {
		t.Fatalf("Level 1 extract failed: %+v err=%v", ext1, err)
	}

	// Simulate AI plagiarist renaming ALL keys and nesting structure!
	renamed := strings.NewReplacer(
		`"units"`, `"monsters_v2"`,
		`"speed"`, `"move_velocity"`,
		`"crit_rate"`, `"lucky_strike_chance"`,
		`"armor_scale"`, `"defense_multiplier"`,
		`"hp"`, `"max_health"`,
	).Replace(string(res.Data))

	// Level 2: keyless binomial p-value against evidence.seal records.
	ext2, err := codec.ExtractKeyless([]byte(renamed), res.Records)
	if err != nil {
		t.Fatal(err)
	}
	if !ext2.Matched || !ext2.HighConfidence || ext2.PValue >= HighConfidencePValueCutoff {
		t.Fatalf("Level 2 keyless extract failed: %+v", ext2)
	}

	// Innocent unrelated JSON must NOT trigger false positive.
	innocent, err := codec.ExtractKeyless(sampleGameBalanceJSON(), res.Records)
	if err != nil {
		t.Fatal(err)
	}
	if innocent.Matched || innocent.HighConfidence {
		t.Fatalf("innocent JSON triggered false positive: %+v", innocent)
	}
}

func TestCanaryChannelBZeroWidth(t *testing.T) {
	mk, _ := crypto.GenerateKey(nil)
	kCanary, _ := mk.Derive("vn-game", crypto.PurposeCanary)
	kTag, _ := mk.Derive("vn-game", crypto.PurposeTag)

	want := watermark.Payload{
		Version:   watermark.PayloadVersionV1,
		AuthorTag: watermark.ComputeAuthorTag(kTag, "vn-game"),
		BuildTag:  11,
		AssetTag:  22,
	}

	codec := NewCodec()
	res, err := codec.Inject(sampleGameBalanceJSON(), Options{
		KeyCanary: kCanary,
		Payload:   want,
		FloatTail: false,
		ZeroWidth: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Ensure output is valid JSON and embeds zero-width characters.
	if !json.Valid(res.Data) {
		t.Fatal("invalid JSON output")
	}
	ext, err := codec.ExtractStructured(res.Data, kCanary)
	if err != nil || !ext.Matched || ext.Payload != want {
		t.Fatalf("Channel B extract failed: %+v err=%v", ext, err)
	}
}
