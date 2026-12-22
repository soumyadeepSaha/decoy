package engine

import (
	"strings"
	"testing"
)

func BenchmarkScan(b *testing.B) {
	e := NewWithKey([]byte("bench"))
	text := strings.Repeat("Please ask Priya Sharma about the invoice for the Berlin office before Friday, and check 14 items. ", 100)
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		clear(e.seen)
		e.Scan(text)
	}
}
