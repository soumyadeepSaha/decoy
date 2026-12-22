// Package nn is a small named-entity tagger written from scratch: tokenizer,
// hashed features, two convolution layers, int8 quantisation and backprop.
// It has no dependencies outside the standard library, so the same code trains
// on a laptop and runs inside a browser as WebAssembly.
package nn

import (
	"unicode"
	"unicode/utf8"
)

// Token is a slice of the input text, by byte offset.
type Token struct {
	Start, End int
	// Break is true when a sentence starts here.
	Break bool
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) }

// Tokenize splits text into words and single punctuation marks. A trailing 's
// is its own token, so "Priya's" yields the name on its own.
func Tokenize(s string) []Token {
	toks := make([]Token, 0, len(s)/5+1)
	brk := true
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) {
			if r == '\n' {
				brk = true
			}
			i += n
			continue
		}
		start := i
		if !isWord(r) {
			i += n
			toks = append(toks, Token{start, i, brk})
			brk = r == '.' || r == '!' || r == '?'
			continue
		}
		for i < len(s) {
			r, n = utf8.DecodeRuneInString(s[i:])
			if isWord(r) {
				i += n
				continue
			}
			// Keep an apostrophe inside a word (O'Brien) unless it begins 's.
			if r == '\'' || r == '’' {
				r2, n2 := utf8.DecodeRuneInString(s[i+n:])
				if unicode.IsLetter(r2) {
					r3, _ := utf8.DecodeRuneInString(s[i+n+n2:])
					if unicode.IsLetter(r3) {
						i += n
						continue
					}
				}
			}
			break
		}
		toks = append(toks, Token{start, i, brk})
		brk = false
	}
	return toks
}
