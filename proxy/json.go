package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
)

// rewrite walks a JSON document and passes every string value to f along with
// the keys that lead to it. Only changed strings are touched: key order,
// spacing and numbers come out exactly as they went in.
func rewrite(raw []byte, f func(path []string, s string) string) ([]byte, error) {
	if !json.Valid(raw) {
		return nil, errors.New("not valid JSON")
	}
	w := walker{in: raw, f: f}
	w.value()
	if w.last == 0 {
		return raw, nil
	}
	w.out.Write(raw[w.last:])
	return w.out.Bytes(), nil
}

type walker struct {
	in   []byte
	i    int
	last int // everything before this is already in out
	out  bytes.Buffer
	path []string
	f    func([]string, string) string
}

func (w *walker) space() {
	for w.i < len(w.in) && (w.in[w.i] == ' ' || w.in[w.i] == '\n' || w.in[w.i] == '\t' || w.in[w.i] == '\r') {
		w.i++
	}
}

func (w *walker) str() string {
	start := w.i
	for w.i++; w.in[w.i] != '"'; w.i++ {
		if w.in[w.i] == '\\' {
			w.i++
		}
	}
	w.i++
	var s string
	json.Unmarshal(w.in[start:w.i], &s)
	return s
}

func (w *walker) value() {
	w.space()
	switch w.in[w.i] {
	case '"':
		start := w.i
		s := w.str()
		if t := w.f(w.path, s); t != s {
			w.out.Write(w.in[w.last:start])
			w.out.Write(quote(t))
			w.last = w.i
		}
	case '{', '[':
		obj := w.in[w.i] == '{'
		w.i++
		for n := 0; ; n++ {
			w.space()
			switch w.in[w.i] {
			case '}', ']':
				w.i++
				return
			case ',':
				w.i++
				w.space()
			}
			key := ""
			if obj {
				key = w.str()
				w.space()
				w.i++ // colon
			} else {
				key = strconv.Itoa(n)
			}
			w.path = append(w.path, key)
			w.value()
			w.path = w.path[:len(w.path)-1]
		}
	default:
		for w.i < len(w.in) && !bytes.ContainsRune([]byte(",]} \n\t\r"), rune(w.in[w.i])) {
			w.i++
		}
	}
}

func quote(s string) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// escape is quote without the quotes.
func escape(s string) string {
	q := quote(s)
	return string(q[1 : len(q)-1])
}
