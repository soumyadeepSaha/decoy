package nn

import (
	"strings"
	"unicode"
)

// Buckets is the size of the hashed embedding table.
const Buckets = 1 << 16

// maxFeat bounds the features kept per token, so very long tokens stay cheap.
const maxFeat = 40

func hash(seed uint32, s string) uint32 {
	h := seed*16777619 ^ 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	h ^= h >> 15
	h *= 0x85ebca6b
	h ^= h >> 13
	return h & (Buckets - 1)
}

// features appends the hashed feature ids of one token to dst. The first id is
// always the identity of the whole word; training drops it at random so the
// model must also learn from spelling and context.
func features(dst []uint32, w string, brk bool) []uint32 {
	lower := strings.ToLower(w)
	dst = append(dst, hash(1, lower))
	n := len(dst) + maxFeat - 1

	// Shape: Xxxx, XX, xx, dd, with runs collapsed after two.
	var shape [16]byte
	k := 0
	var prev byte
	run := 0
	upper, letters := 0, 0
	for _, r := range w {
		c := byte('.')
		switch {
		case unicode.IsUpper(r):
			c = 'X'
			upper++
			letters++
		case unicode.IsLetter(r):
			c = 'x'
			letters++
		case unicode.IsDigit(r):
			c = 'd'
		}
		if c == prev {
			run++
		} else {
			run = 0
		}
		if run < 2 && k < len(shape) {
			shape[k] = c
			k++
		}
		prev = c
	}
	sh := string(shape[:k])
	dst = append(dst, hash(2, sh))
	if brk {
		dst = append(dst, hash(3, sh))
	}
	if letters == 0 {
		return dst
	}

	rs := []rune("^" + lower + "$")
	for l := 2; l <= 4; l++ {
		if len(rs) > l {
			dst = append(dst, hash(4, string(rs[:l])), hash(5, string(rs[len(rs)-l:])))
		}
	}
	for i := 0; i+3 <= len(rs) && len(dst) < n; i++ {
		dst = append(dst, hash(6, string(rs[i:i+3])))
	}
	for i := 0; i+4 <= len(rs) && len(dst) < n; i++ {
		dst = append(dst, hash(7, string(rs[i:i+4])))
	}
	return dst
}
