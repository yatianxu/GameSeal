// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package canary

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/watermark"
)

const (
	// tailSpace is the number of 4-digit suffixes in [1000..9999] whose last
	// digit is 1..9 (never 0, so JSON serializers never drop trailing zeros).
	// 9 * 10 * 10 * 9 = 8100.
	tailSpace = 8100
	nibbles   = 16 // 64-bit payload = 16 nibbles (4 bits each)
	zwZero    = '\u200B'
	zwOne     = '\u200C'
)

// DefaultCodec implements PRD §4.3 JSON data canary injection and dual-mode
// extraction (Level 1 structured + Level 2 keyless binomial p-value).
type DefaultCodec struct{}

// NewCodec returns the built-in JSON canary codec.
func NewCodec() *DefaultCodec { return &DefaultCodec{} }

// Inject embeds a 64-bit watermark payload into JSON floats (Channel A) and,
// when opted in, long strings (Channel B).
func (c *DefaultCodec) Inject(jsonBytes []byte, opts Options) (InjectResult, error) {
	if len(opts.KeyCanary) != 32 {
		return InjectResult{}, errors.New("canary: K_canary must be 32 bytes")
	}
	rawPayload, err := opts.Payload.Encode()
	if err != nil {
		return InjectResult{}, err
	}

	root, err := decodeJSONUseNumber(jsonBytes)
	if err != nil {
		return InjectResult{}, err
	}

	sampleRate := opts.SampleRate
	if sampleRate <= 0 || sampleRate > 1 {
		sampleRate = DefaultSampleRate
	}
	maxRelErr := opts.MaxRelErr
	if maxRelErr <= 0 {
		maxRelErr = DefaultMaxRelativeError
	}
	skip := make(map[string]bool)
	keys := opts.SkipKeys
	if len(keys) == 0 {
		keys = DefaultSkipKeys
	}
	for _, k := range keys {
		skip[strings.ToLower(k)] = true
	}

	var payloadNibbles [nibbles]byte
	for i := range 8 {
		payloadNibbles[i*2] = (rawPayload[i] >> 4) & 0x0F
		payloadNibbles[i*2+1] = rawPayload[i] & 0x0F
	}

	var records []FloatRecord

	if opts.FloatTail {
		type floatRef struct {
			path string
			val  float64
			set  func(json.Number)
			rank uint64
		}
		var candidates []floatRef
		walkJSON(root, "$", "", func(path, key string, val any, setter func(any)) {
			if skip[strings.ToLower(key)] {
				return
			}
			num, ok := val.(json.Number)
			if !ok {
				return
			}
			s := num.String()
			if !strings.Contains(s, ".") || strings.ContainsAny(s, "eE") {
				return
			}
			f, err := strconv.ParseFloat(s, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) < 1e-3 {
				return
			}
			mac := crypto.HMACSHA256(opts.KeyCanary, []byte("canary-select/v1/"), []byte(path))
			candidates = append(candidates, floatRef{
				path: path,
				val:  f,
				set:  func(n json.Number) { setter(n) },
				rank: binary.BigEndian.Uint64(mac[:8]),
			})
		})

		sort.Slice(candidates, func(i, j int) bool { return candidates[i].rank < candidates[j].rank })
		wantCount := int(math.Ceil(float64(len(candidates)) * sampleRate))
		if wantCount < nibbles && len(candidates) >= nibbles {
			wantCount = nibbles
		}
		if wantCount > len(candidates) {
			wantCount = len(candidates)
		}

		for i := range wantCount {
			cand := candidates[i]
			nibIdx := nibbleIndex(opts.KeyCanary, cand.path, i)
			wmNum, wmVal, tail, ok := encodeFloatTail(cand.val, opts.KeyCanary, cand.path, payloadNibbles[nibIdx], maxRelErr)
			if !ok {
				continue
			}
			cand.set(wmNum)
			records = append(records, FloatRecord{
				JSONPath:       cand.path,
				Original:       cand.val,
				Watermarked:    wmVal,
				ControlledTail: tail,
			})
		}
	}

	if opts.ZeroWidth {
		bitIdx := 0
		walkJSON(root, "$", "", func(path, key string, val any, setter func(any)) {
			if skip[strings.ToLower(key)] {
				return
			}
			str, ok := val.(string)
			if !ok || len([]rune(str)) < 24 || strings.Contains(str, "://") {
				return
			}
			cleaned := stripZeroWidth(str)
			runes := []rune(cleaned)
			// Insert 4 bits sparsely into this long string.
			var b strings.Builder
			step := len(runes) / 5
			if step < 3 {
				return
			}
			inserted := 0
			for idx, r := range runes {
				b.WriteRune(r)
				if inserted < 4 && idx > 0 && idx%step == 0 {
					bitPos := bitIdx % 64
					bitVal := (rawPayload[bitPos/8] >> (7 - (bitPos % 8))) & 1
					if bitVal == 1 {
						b.WriteRune(zwOne)
					} else {
						b.WriteRune(zwZero)
					}
					bitIdx++
					inserted++
				}
			}
			setter(b.String())
		})
	}

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return InjectResult{}, err
	}
	return InjectResult{Data: append(out, '\n'), Records: records}, nil
}

// ExtractStructured performs Level 1 extraction using K_canary and the JSON
// structure (no evidence.seal required).
func (c *DefaultCodec) ExtractStructured(suspect []byte, keyCanary []byte) (ExtractResult, error) {
	if len(keyCanary) != 32 {
		return ExtractResult{}, errors.New("canary: K_canary must be 32 bytes")
	}
	root, err := decodeJSONUseNumber(suspect)
	if err != nil {
		return ExtractResult{}, err
	}

	skip := make(map[string]bool)
	for _, k := range DefaultSkipKeys {
		skip[k] = true
	}

	type floatRef struct {
		path string
		raw  string
		rank uint64
	}
	var candidates []floatRef
	walkJSON(root, "$", "", func(path, key string, val any, _ func(any)) {
		if skip[strings.ToLower(key)] {
			return
		}
		num, ok := val.(json.Number)
		if !ok {
			return
		}
		s := num.String()
		if !strings.Contains(s, ".") || strings.ContainsAny(s, "eE") {
			return
		}
		mac := crypto.HMACSHA256(keyCanary, []byte("canary-select/v1/"), []byte(path))
		candidates = append(candidates, floatRef{
			path: path,
			raw:  s,
			rank: binary.BigEndian.Uint64(mac[:8]),
		})
	})

	sort.Slice(candidates, func(i, j int) bool { return candidates[i].rank < candidates[j].rank })

	// Vote per nibble index across candidate floats.
	var votes [nibbles][16]int
	matchedCount := 0
	for i, cand := range candidates {
		tail, ok := extractTail4(cand.raw)
		if !ok {
			continue
		}
		nib, ok := decodeTailNibble(tail, keyCanary, cand.path)
		if !ok {
			continue
		}
		nibIdx := nibbleIndex(keyCanary, cand.path, i)
		votes[nibIdx][nib]++
		matchedCount++
	}

	var rawPayload [8]byte
	for i := range nibbles {
		bestNib := byte(0)
		bestCnt := 0
		for v := range 16 {
			if votes[i][v] > bestCnt {
				bestCnt = votes[i][v]
				bestNib = byte(v)
			}
		}
		if i%2 == 0 {
			rawPayload[i/2] |= bestNib << 4
		} else {
			rawPayload[i/2] |= bestNib
		}
	}

	payload, err := watermark.Decode(rawPayload)
	if err == nil {
		return ExtractResult{
			Matched:         true,
			Mode:            ModeLevel1Structured,
			Payload:         payload,
			MatchedTails:    matchedCount,
			TotalCandidates: len(candidates),
			PValue:          0,
			HighConfidence:  true,
		}, nil
	}

	// Fallback: try Channel B zero-width extraction.
	if p, ok := extractZeroWidth(root); ok {
		return ExtractResult{
			Matched:        true,
			Mode:           ModeLevel1Structured,
			Payload:        p,
			HighConfidence: true,
		}, nil
	}

	return ExtractResult{
		Matched:         false,
		Mode:            ModeLevel1Structured,
		TotalCandidates: len(candidates),
		PValue:          1.0,
	}, nil
}

// ExtractKeyless performs Level 2 keyless statistical verification (PRD §4.3):
// even if a thief uses AI to rename every JSON key and reorder objects/arrays,
// all floats with >= 4 decimal places are intersected with evidence.seal's
// controlled tails and scored via exact upper-tail binomial probability.
func (c *DefaultCodec) ExtractKeyless(suspect []byte, known []FloatRecord) (ExtractResult, error) {
	root, err := decodeJSONUseNumber(suspect)
	if err != nil {
		return ExtractResult{}, err
	}
	knownSet := make(map[string]struct{}, len(known))
	for _, r := range known {
		if len(r.ControlledTail) == 4 {
			knownSet[r.ControlledTail] = struct{}{}
		}
	}
	if len(knownSet) == 0 {
		return ExtractResult{Mode: ModeLevel2Keyless, PValue: 1.0}, nil
	}

	total := 0
	hits := 0
	walkJSON(root, "$", "", func(_, _ string, val any, _ func(any)) {
		num, ok := val.(json.Number)
		if !ok {
			return
		}
		tail, ok := extractTail4(num.String())
		if !ok {
			return
		}
		total++
		if _, found := knownSet[tail]; found {
			hits++
		}
	})

	q := float64(len(knownSet)) / float64(tailSpace)
	pval := binomialUpperTail(total, hits, q)
	high := hits >= 3 && pval < HighConfidencePValueCutoff

	return ExtractResult{
		Matched:         high,
		Mode:            ModeLevel2Keyless,
		MatchedTails:    hits,
		TotalCandidates: total,
		PValue:          pval,
		HighConfidence:  high,
	}, nil
}

func nibbleIndex(keyCanary []byte, path string, order int) int {
	if order < nibbles {
		return order
	}
	mac := crypto.HMACSHA256(keyCanary, []byte("canary-nibidx/v1/"), []byte(path))
	return int(mac[0] & 0x0F)
}

func encodeFloatTail(v float64, keyCanary []byte, path string, nib byte, maxRelErr float64) (json.Number, float64, string, bool) {
	absV := math.Abs(v)
	if absV < 1e-3 {
		return "", 0, "", false
	}
	// Choose decimal precision so the 4-digit controlled tail changes the value
	// by strictly less than maxRelErr (default 1e-4).
	exp := int(math.Floor(math.Log10(absV)))
	// Tail spans digits [startDec .. startDec+3] after decimal point.
	// Max delta < 10^-(startDec-1). We want 10^-(startDec-1) / absV < maxRelErr.
	startDec := int(math.Ceil(1.0 - float64(exp) - math.Log10(maxRelErr)))
	if startDec < 5 {
		startDec = 5
	}
	totalDec := startDec + 3
	if totalDec > 12 {
		totalDec = 12
		startDec = totalDec - 3
	}

	mac := crypto.HMACSHA256(keyCanary, []byte("canary-tail/v1/"), []byte(path))
	mask := mac[0] & 0x0F
	encNib := (nib ^ mask) & 0x0F
	salt := int(binary.BigEndian.Uint16(mac[1:3])) % 500 // 0..499 -> 500*16 = 8000 < 8100
	code := salt*16 + int(encNib)

	d3 := 1 + code/900
	rem := code % 900
	d2 := rem / 90
	rem2 := rem % 90
	d1 := rem2 / 9
	d0 := 1 + rem2%9
	tail := fmt.Sprintf("%d%d%d%d", d3, d2, d1, d0)

	// Keep the prefix digits before startDec and splice the 4-digit tail.
	formatted := strconv.FormatFloat(v, 'f', totalDec, 64)
	dot := strings.IndexByte(formatted, '.')
	if dot < 0 || len(formatted) < dot+1+totalDec {
		return "", 0, "", false
	}
	prefix := formatted[:dot+1+(startDec-1)]
	outStr := prefix + tail
	outVal, err := strconv.ParseFloat(outStr, 64)
	if err != nil {
		return "", 0, "", false
	}
	if math.Abs(outVal-v)/absV > maxRelErr {
		return "", 0, "", false
	}
	return json.Number(outStr), outVal, tail, true
}

func extractTail4(numStr string) (string, bool) {
	dot := strings.IndexByte(numStr, '.')
	if dot < 0 {
		return "", false
	}
	frac := numStr[dot+1:]
	if len(frac) < 4 {
		return "", false
	}
	tail := frac[len(frac)-4:]
	for i := range 4 {
		if tail[i] < '0' || tail[i] > '9' {
			return "", false
		}
	}
	return tail, true
}

func decodeTailNibble(tail string, keyCanary []byte, path string) (byte, bool) {
	if len(tail) != 4 || tail[0] == '0' || tail[3] == '0' {
		return 0, false
	}
	d3 := int(tail[0] - '0')
	d2 := int(tail[1] - '0')
	d1 := int(tail[2] - '0')
	d0 := int(tail[3] - '0')
	code := (d3-1)*900 + d2*90 + d1*9 + (d0 - 1)
	if code < 0 || code >= 8000 {
		return 0, false
	}
	mac := crypto.HMACSHA256(keyCanary, []byte("canary-tail/v1/"), []byte(path))
	wantSalt := int(binary.BigEndian.Uint16(mac[1:3])) % 500
	if code/16 != wantSalt {
		return 0, false
	}
	mask := mac[0] & 0x0F
	return byte(code%16) ^ mask, true
}

// binomialUpperTail computes P(X >= k) for X ~ Binomial(n, q) using log-gamma
// for numerical stability at very small probabilities (e.g. p < 1e-9).
func binomialUpperTail(n, k int, q float64) float64 {
	if k <= 0 {
		return 1.0
	}
	if k > n || q <= 0 {
		return 0.0
	}
	if q >= 1 {
		return 1.0
	}
	logQ := math.Log(q)
	log1mQ := math.Log1p(-q)
	lnFactN, _ := math.Lgamma(float64(n + 1))

	sum := 0.0
	for i := k; i <= n; i++ {
		lnFactI, _ := math.Lgamma(float64(i + 1))
		lnFactNI, _ := math.Lgamma(float64(n - i + 1))
		lnP := lnFactN - lnFactI - lnFactNI + float64(i)*logQ + float64(n-i)*log1mQ
		sum += math.Exp(lnP)
	}
	if sum > 1.0 {
		return 1.0
	}
	return sum
}

func extractZeroWidth(root any) (watermark.Payload, bool) {
	var bits []byte
	walkJSON(root, "$", "", func(_, _ string, val any, _ func(any)) {
		str, ok := val.(string)
		if !ok {
			return
		}
		for _, r := range str {
			switch r {
			case zwZero:
				bits = append(bits, 0)
			case zwOne:
				bits = append(bits, 1)
			}
		}
	})
	if len(bits) < 64 {
		return watermark.Payload{}, false
	}
	var votes [64][2]int
	for i, b := range bits {
		votes[i%64][b]++
	}
	var raw [8]byte
	for i := range 64 {
		if votes[i][1] > votes[i][0] {
			raw[i/8] |= 1 << (7 - (i % 8))
		}
	}
	p, err := watermark.Decode(raw)
	if err != nil {
		return watermark.Payload{}, false
	}
	return p, true
}

func stripZeroWidth(s string) string {
	return strings.Map(func(r rune) rune {
		if r == zwZero || r == zwOne {
			return -1
		}
		return r
	}, s)
}

func decodeJSONUseNumber(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

func walkJSON(v any, path, key string, fn func(path, key string, val any, setter func(any))) {
	switch cur := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(cur))
		for k := range cur {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := cur[k]
			childPath := path + "." + k
			switch child.(type) {
			case map[string]any, []any:
				walkJSON(child, childPath, k, fn)
			default:
				kCopy := k
				fn(childPath, kCopy, child, func(nv any) { cur[kCopy] = nv })
			}
		}
	case []any:
		for i := range cur {
			child := cur[i]
			childPath := fmt.Sprintf("%s[%d]", path, i)
			switch child.(type) {
			case map[string]any, []any:
				walkJSON(child, childPath, key, fn)
			default:
				idx := i
				fn(childPath, key, child, func(nv any) { cur[idx] = nv })
			}
		}
	}
}
