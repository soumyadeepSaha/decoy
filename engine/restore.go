package engine

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Restore puts real values back in place of decoys. It also recognises numbers
// the assistant has re-spaced and names it has put in capitals.
func (e *Engine) Restore(text string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.restore(text, 0, nil)
}

func (e *Engine) restore(text string, prev rune, esc func(string) string) string {
	if len(e.fake) == 0 || text == "" {
		return text
	}
	var b strings.Builder
	at := 0
	e.eachDecoy(text, prev, func(s, t int, real string) {
		b.WriteString(text[at:s])
		if esc != nil {
			real = esc(real)
		}
		b.WriteString(real)
		at = t
	})
	if at == 0 {
		return text
	}
	b.WriteString(text[at:])
	return b.String()
}

// eachDecoy calls f for every decoy in text, left to right, without overlaps.
// prev is the character before text, or 0.
func (e *Engine) eachDecoy(text string, prev rune, f func(s, t int, real string)) {
	if len(e.fake) == 0 {
		return
	}
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		free := !(alnum(r) && alnum(prev))
		if free {
			if t, real := e.matchAt(text, i, prev); t > 0 {
				f(i, t, real)
				prev, _ = utf8.DecodeLastRuneInString(text[:t])
				i = t
				continue
			}
		}
		prev = r
		i += n
	}
}

func endsClean(text string, t int) bool {
	if t >= len(text) {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(text[:t])
	next, _ := utf8.DecodeRuneInString(text[t:])
	return !(alnum(last) && alnum(next))
}

func (e *Engine) matchAt(text string, i int, prev rune) (int, string) {
	for _, en := range e.index[text[i]] {
		if strings.HasPrefix(text[i:], en.Decoy) && endsClean(text, i+len(en.Decoy)) {
			return i + len(en.Decoy), en.Real
		}
	}
	c := text[i]
	if c >= '0' && c <= '9' || c == '+' || c == '(' {
		return e.matchDigits(text, i)
	}
	if c >= 'A' && c <= 'Z' {
		t := i
		for t < len(text) && text[t] >= 'A' && text[t] <= 'Z' {
			t++
		}
		if t-i > 2 && endsClean(text, t) {
			if real := e.taken[strings.ToLower(text[i:t])]; real != "" {
				return t, strings.ToUpper(real)
			}
		}
	}
	return 0, ""
}

func numberChar(c byte) bool {
	return c >= '0' && c <= '9' || c == ' ' || c == '-' || c == '.' || c == '(' || c == ')' || c == '+'
}

const maxNumber = 28

// matchDigits finds a number whose digits are those of a decoy, whatever the
// spacing, and writes the real digits into the assistant's own layout.
func (e *Engine) matchDigits(text string, i int) (int, string) {
	t := i
	for t < len(text) && t-i < maxNumber && numberChar(text[t]) {
		t++
	}
	for t > i {
		if c := text[t-1]; c >= '0' && c <= '9' && (t == len(text) || text[t] < '0' || text[t] > '9') && endsClean(text, t) {
			d := onlyDigits(text[i:t])
			if len(d) < 7 {
				return 0, ""
			}
			real := e.taken[d]
			if real == "" && len(d) > 10 {
				real = e.taken[d[len(d)-10:]]
			}
			if real != "" && onlyDigits(real) == real {
				return t, overlay(text[i:t], real)
			}
		}
		t--
	}
	return 0, ""
}

// Stream restores text that arrives in pieces. A decoy split across pieces is
// held back until it is whole.
type Stream struct {
	// Escape, if set, is applied to each real value before it is written, for
	// streams that carry text inside another format such as JSON.
	Escape func(string) string

	e    *Engine
	buf  string
	prev rune
}

// Stream starts a new streaming restore.
func (e *Engine) Stream() *Stream { return &Stream{e: e} }

// Write takes the next piece and returns the text that is safe to show.
func (s *Stream) Write(chunk string) string {
	s.e.mu.Lock()
	defer s.e.mu.Unlock()
	s.buf += chunk
	return s.emit(s.e.holdFrom(s.buf, s.prev))
}

// Close returns whatever is still held.
func (s *Stream) Close() string {
	s.e.mu.Lock()
	defer s.e.mu.Unlock()
	return s.emit(len(s.buf))
}

func (s *Stream) emit(cut int) string {
	if cut == 0 {
		return ""
	}
	out := s.e.restore(s.buf[:cut], s.prev, s.Escape)
	s.prev, _ = utf8.DecodeLastRuneInString(s.buf[:cut])
	s.buf = s.buf[cut:]
	return out
}

// holdFrom returns the offset from which text may still turn into a decoy.
func (e *Engine) holdFrom(text string, prev rune) int {
	n := len(text)
	if len(e.fake) == 0 {
		return n
	}
	for i := 0; i < n; {
		r, w := utf8.DecodeRuneInString(text[i:])
		if !(alnum(r) && alnum(prev)) {
			tail := text[i:]
			for _, en := range e.index[text[i]] {
				if strings.HasPrefix(en.Decoy, tail) {
					return i
				}
			}
			if c := text[i]; c >= '0' && c <= '9' || c == '+' || c == '(' {
				if len(tail) < maxNumber && strings.IndexFunc(tail, func(r rune) bool { return r > 127 || !numberChar(byte(r)) }) < 0 {
					return i
				}
			}
			if unicode.IsUpper(r) && strings.IndexFunc(tail, func(r rune) bool { return r < 'A' || r > 'Z' }) < 0 {
				return i
			}
			if t, _ := e.matchAt(text, i, prev); t > 0 { // whole already; never cut inside it
				prev, _ = utf8.DecodeLastRuneInString(text[:t])
				i = t
				continue
			}
		}
		prev = r
		i += w
	}
	return n
}
