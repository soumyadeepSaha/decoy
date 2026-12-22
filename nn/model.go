package nn

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode"
	"unicode/utf8"
)

// Network sizes. Receptive field is four tokens either side.
const (
	D   = 32 // token vector
	Win = 5  // convolution width
	H1  = 96
	H2  = 64
)

// Tags. PER is the one Decoy acts on; ORG and LOC are learned alongside it
// because telling "Paris Hilton" from "Paris office" needs all three.
const (
	O = iota
	BPer
	IPer
	BOrg
	IOrg
	BLoc
	ILoc
	NTags
)

// Model is the inference network. Embeddings are int8 with one scale; the
// convolution weights are int8 with one scale per output unit.
type Model struct {
	Emb      []int8
	EmbScale float32
	W1, W2   []float32
	B1, B2   []float32
	W3, B3   []float32
}

const magic = "DCY1"

func quant(w []float32) (float32, []int8) {
	var m float32
	for _, v := range w {
		if a := float32(math.Abs(float64(v))); a > m {
			m = a
		}
	}
	if m == 0 {
		m = 1
	}
	s := m / 127
	q := make([]int8, len(w))
	for i, v := range w {
		q[i] = int8(math.Round(float64(v / s)))
	}
	return s, q
}

// Encode writes the quantised network.
func (p *Params) Encode() []byte {
	out := []byte(magic)
	f := func(v float32) { out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v)) }
	put := func(w []float32, row int) {
		for i := 0; i < len(w); i += row {
			s, q := quant(w[i : i+row])
			f(s)
			for _, v := range q {
				out = append(out, byte(v))
			}
		}
	}
	put(p.Emb, len(p.Emb))
	put(p.W1, Win*D)
	put(p.W2, Win*H1)
	put(p.W3, H2)
	for _, b := range [][]float32{p.B1, p.B2, p.B3} {
		for _, v := range b {
			f(v)
		}
	}
	return out
}

// Load reads a network written by Encode.
func Load(b []byte) (*Model, error) {
	want := 4 + 4 + Buckets*D + H1*(4+Win*D) + H2*(4+Win*H1) + NTags*(4+H2) + 4*(H1+H2+NTags)
	if len(b) != want || string(b[:4]) != magic {
		return nil, errors.New("nn: not a model file of this version")
	}
	b = b[4:]
	f := func() float32 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b))
		b = b[4:]
		return v
	}
	m := &Model{Emb: make([]int8, Buckets*D)}
	m.EmbScale = f()
	for i := range m.Emb {
		m.Emb[i] = int8(b[i])
	}
	b = b[len(m.Emb):]
	get := func(rows, row int) []float32 {
		w := make([]float32, rows*row)
		for r := 0; r < rows; r++ {
			s := f()
			for i := 0; i < row; i++ {
				w[r*row+i] = s * float32(int8(b[i]))
			}
			b = b[row:]
		}
		return w
	}
	m.W1, m.W2, m.W3 = get(H1, Win*D), get(H2, Win*H1), get(NTags, H2)
	bias := func(n int) []float32 {
		w := make([]float32, n)
		for i := range w {
			w[i] = f()
		}
		return w
	}
	m.B1, m.B2, m.B3 = bias(H1), bias(H2), bias(NTags)
	return m, nil
}

// conv runs one ReLU convolution. in has n rows of width d; rows outside the
// text count as zero.
func conv(out, in, w, b []float32, n, d, h int) {
	const half = Win / 2
	for t := 0; t < n; t++ {
		lo, hi := t-half, t+half+1
		off := 0
		if lo < 0 {
			off = -lo * d
			lo = 0
		}
		if hi > n {
			hi = n
		}
		x := in[lo*d : hi*d]
		o := out[t*h : t*h+h]
		for j := range o {
			o[j] = b[j] + dot(w[j*Win*d+off:], x)
			if o[j] < 0 {
				o[j] = 0
			}
		}
	}
}

func dot(a, b []float32) float32 {
	a = a[:len(b)]
	var s0, s1, s2, s3 float32
	i := 0
	for ; i+4 <= len(b); i += 4 {
		s0 += a[i] * b[i]
		s1 += a[i+1] * b[i+1]
		s2 += a[i+2] * b[i+2]
		s3 += a[i+3] * b[i+3]
	}
	for ; i < len(b); i++ {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}

// Span is a detected entity with the model's confidence in its first token.
type Span struct {
	Start, End int
	Score      float32
}

// People returns the person names in text. bias shifts the decision toward
// (positive) or away from (negative) flagging a name.
func (m *Model) People(text string, bias float32) []Span {
	toks := Tokenize(text)
	n := len(toks)
	if n == 0 {
		return nil
	}
	x := make([]float32, n*D)
	var buf [maxFeat + 8]uint32
	for t, tk := range toks {
		fs := features(buf[:0], text[tk.Start:tk.End], tk.Break)
		var acc [D]int32
		for _, f := range fs {
			e := m.Emb[int(f)*D : int(f)*D+D]
			for i := range acc {
				acc[i] += int32(e[i])
			}
		}
		s := m.EmbScale / float32(math.Sqrt(float64(len(fs))))
		for i, v := range acc {
			x[t*D+i] = float32(v) * s
		}
	}
	a := make([]float32, n*H1)
	conv(a, x, m.W1, m.B1, n, D, H1)
	c := make([]float32, n*H2)
	conv(c, a, m.W2, m.B2, n, H1, H2)

	var spans []Span
	open := false
	for t := 0; t < n; t++ {
		var z [NTags]float32
		for k := range z {
			z[k] = m.B3[k] + dot(m.W3[k*H2:], c[t*H2:t*H2+H2])
		}
		z[BPer] += bias
		z[IPer] += bias
		p := softmax(&z)
		best := 0
		for k := range p {
			if p[k] > p[best] {
				best = k
			}
		}
		// B and I split one decision; judge them together.
		per := p[BPer] + p[IPer]
		if best != BPer && best != IPer && per < 0.5 {
			// Half a name hidden is a name leaked, so a capitalised word right
			// after a name needs far less evidence than a name on its own.
			if open && per > 0.1 && adjoins(text, toks[t-1], toks[t]) {
				spans[len(spans)-1].End = toks[t].End
				continue
			}
			open = false
			continue
		}
		if open && p[IPer] >= p[BPer] {
			spans[len(spans)-1].End = toks[t].End
			continue
		}
		spans = append(spans, Span{toks[t].Start, toks[t].End, per})
		open = true
	}
	return spans
}

// adjoins reports whether b is a capitalised word one space after a.
func adjoins(text string, a, b Token) bool {
	r, n := utf8.DecodeRuneInString(text[b.Start:])
	return b.Start == a.End+1 && text[a.End] == ' ' && unicode.IsUpper(r) && b.End > b.Start+n
}

func softmax(z *[NTags]float32) [NTags]float32 {
	m := z[0]
	for _, v := range z {
		if v > m {
			m = v
		}
	}
	var p [NTags]float32
	var s float32
	for i, v := range z {
		p[i] = float32(math.Exp(float64(v - m)))
		s += p[i]
	}
	for i := range p {
		p[i] /= s
	}
	return p
}
