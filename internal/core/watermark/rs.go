// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package watermark

import "errors"

// RS(16,8) over GF(2^8) with primitive polynomial x^8 + x^4 + x^3 + x^2 + 1 (0x11D).
// Systematic codeword layout: cw[0:8] = data, cw[8:16] = parity.
// Corrects up to 4 arbitrary byte errors per 16-byte (128-bit) codeword (PRD §4.2).
const (
	rsN = 16
	rsK = 8
	rsP = rsN - rsK // 8 parity bytes -> t = 4 correctable byte errors
	rsT = rsP / 2
)

// ErrRSUncorrectable is returned when a codeword contains more than 4 byte errors.
var ErrRSUncorrectable = errors.New("reed-solomon: uncorrectable codeword")

var (
	gfExp [512]byte
	gfLog [256]byte
	rsGen [rsP + 1]byte // generator polynomial g(x) = prod_{i=0..7}(x - alpha^i), highest degree first
)

func init() {
	x := 1
	for i := range 255 {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}

	// Build generator g(x) = (x - a^0)(x - a^1)...(x - a^7).
	poly := []byte{1}
	for i := range rsP {
		next := make([]byte, len(poly)+1)
		root := gfExp[i]
		for j, c := range poly {
			next[j] ^= c
			next[j+1] ^= gfMul(c, root)
		}
		poly = next
	}
	copy(rsGen[:], poly)
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func gfDiv(a, b byte) byte {
	if b == 0 {
		panic("gf256 division by zero")
	}
	if a == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+255-int(gfLog[b])]
}

func gfInv(a byte) byte {
	if a == 0 {
		panic("gf256 inverse of zero")
	}
	return gfExp[255-int(gfLog[a])]
}

// RSEncode systematically encodes 8 data bytes into a 16-byte RS(16,8) codeword.
func RSEncode(data [rsK]byte) [rsN]byte {
	var cw [rsN]byte
	copy(cw[:rsK], data[:])
	var rem [rsP]byte
	for i := range rsK {
		factor := data[i] ^ rem[0]
		copy(rem[:rsP-1], rem[1:])
		rem[rsP-1] = 0
		if factor != 0 {
			for j := range rsP {
				rem[j] ^= gfMul(rsGen[j+1], factor)
			}
		}
	}
	copy(cw[rsK:], rem[:])
	return cw
}

// RSDecode corrects up to 4 byte errors in a 16-byte RS(16,8) codeword and
// returns the recovered 8-byte data alongside the number of corrected bytes.
func RSDecode(cw [rsN]byte) ([rsK]byte, int, error) {
	var syn [rsP]byte
	hasErr := false
	for j := range rsP {
		var s byte
		alphaJ := gfExp[j]
		for i := range rsN {
			s = gfMul(s, alphaJ) ^ cw[i]
		}
		syn[j] = s
		if s != 0 {
			hasErr = true
		}
	}
	if !hasErr {
		var out [rsK]byte
		copy(out[:], cw[:rsK])
		return out, 0, nil
	}

	// Berlekamp-Massey for error locator polynomial Lambda(x) = sum C[i] x^i.
	c := make([]byte, rsP+1)
	b := make([]byte, rsP+1)
	c[0], b[0] = 1, 1
	l := 0
	m := 1
	bb := byte(1)

	for n := range rsP {
		d := syn[n]
		for i := 1; i <= l; i++ {
			d ^= gfMul(c[i], syn[n-i])
		}
		if d == 0 {
			m++
			continue
		}
		t := append([]byte(nil), c...)
		coef := gfDiv(d, bb)
		for i := m; i <= rsP; i++ {
			c[i] ^= gfMul(coef, b[i-m])
		}
		if 2*l <= n {
			l = n + 1 - l
			b = t
			bb = d
			m = 1
		} else {
			m++
		}
	}
	if l == 0 || l > rsT {
		return [rsK]byte{}, 0, ErrRSUncorrectable
	}

	// Chien search over codeword positions i in [0..15] where X = alpha^(15-i).
	var errPos []int
	var errX []byte
	for i := range rsN {
		power := rsN - 1 - i
		xInv := gfExp[(255-power)%255]
		var eval byte
		xPow := byte(1)
		for k := 0; k <= l; k++ {
			eval ^= gfMul(c[k], xPow)
			xPow = gfMul(xPow, xInv)
		}
		if eval == 0 {
			errPos = append(errPos, i)
			errX = append(errX, gfExp[power])
		}
	}
	if len(errPos) != l {
		return [rsK]byte{}, 0, ErrRSUncorrectable
	}

	// Error evaluator polynomial Omega(x) = S(x)*Lambda(x) mod x^(2t).
	var omega [rsP]byte
	for i := range rsP {
		var acc byte
		for j := 0; j <= l && j <= i; j++ {
			acc ^= gfMul(c[j], syn[i-j])
		}
		omega[i] = acc
	}

	// Forney algorithm: e = X * Omega(X^-1) / Lambda'(X^-1) (since fcr b = 0).
	corrected := cw
	for idx, pos := range errPos {
		x := errX[idx]
		xInv := gfInv(x)

		var num byte
		xPow := byte(1)
		for k := range rsP {
			num ^= gfMul(omega[k], xPow)
			xPow = gfMul(xPow, xInv)
		}

		var den byte
		xPow = 1
		for k := 1; k <= l; k += 2 {
			den ^= gfMul(c[k], xPow)
			xPow = gfMul(xPow, gfMul(xInv, xInv))
		}
		if den == 0 {
			return [rsK]byte{}, 0, ErrRSUncorrectable
		}
		mag := gfMul(x, gfDiv(num, den))
		corrected[pos] ^= mag
	}

	// Final syndrome verification.
	for j := range rsP {
		var s byte
		alphaJ := gfExp[j]
		for i := range rsN {
			s = gfMul(s, alphaJ) ^ corrected[i]
		}
		if s != 0 {
			return [rsK]byte{}, 0, ErrRSUncorrectable
		}
	}

	var out [rsK]byte
	copy(out[:], corrected[:rsK])
	return out, l, nil
}
