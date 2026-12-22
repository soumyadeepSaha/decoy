package nn

import (
	"math"
	"math/rand/v2"
	"sync"
)

// Example is one tagged sentence or short document.
type Example struct {
	Text string
	Toks []Token
	Tags []uint8
}

// Params holds float weights during training.
type Params struct {
	Emb, W1, B1, W2, B2, W3, B3 []float32
}

func NewParams(rng *rand.Rand) *Params {
	p := zeroParams()
	fill := func(w []float32, s float64) {
		for i := range w {
			w[i] = float32(rng.NormFloat64() * s)
		}
	}
	fill(p.Emb, 0.1)
	fill(p.W1, math.Sqrt(2.0/(Win*D)))
	fill(p.W2, math.Sqrt(2.0/(Win*H1)))
	fill(p.W3, math.Sqrt(1.0/H2))
	return p
}

func zeroParams() *Params {
	return &Params{
		Emb: make([]float32, Buckets*D),
		W1:  make([]float32, H1*Win*D), B1: make([]float32, H1),
		W2: make([]float32, H2*Win*H1), B2: make([]float32, H2),
		W3: make([]float32, NTags*H2), B3: make([]float32, NTags),
	}
}

// Model converts the current weights through the same int8 round trip that
// ships, so evaluation measures the file users get.
func (p *Params) Model() *Model {
	m, err := Load(p.Encode())
	if err != nil {
		panic(err)
	}
	return m
}

type grads struct {
	Params
	touched map[uint32]struct{}
}

// Trainer runs Adam over mini-batches, with lazy updates for the embedding
// rows a batch actually touched.
type Trainer struct {
	P       *Params
	m, v    *Params
	step    int
	workers []*grads
	rngs    []*rand.Rand
}

func NewTrainer(p *Params, workers int, seed uint64) *Trainer {
	t := &Trainer{P: p, m: zeroParams(), v: zeroParams()}
	for i := 0; i < workers; i++ {
		t.workers = append(t.workers, &grads{*zeroParams(), map[uint32]struct{}{}})
		t.rngs = append(t.rngs, rand.New(rand.NewPCG(seed, uint64(i)+1)))
	}
	return t
}

// Batch takes one optimiser step and returns the summed loss and token count.
func (t *Trainer) Batch(exs []Example, lr float64) (loss float64, toks int) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	for w := range t.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var l float64
			var n int
			for i := w; i < len(exs); i += len(t.workers) {
				a, b := t.P.backprop(&exs[i], t.workers[w], t.rngs[w])
				l += a
				n += b
			}
			mu.Lock()
			loss += l
			toks += n
			mu.Unlock()
		}()
	}
	wg.Wait()
	if toks == 0 {
		return
	}
	t.step++
	c1 := 1 - math.Pow(0.9, float64(t.step))
	c2 := 1 - math.Pow(0.999, float64(t.step))
	a := float32(lr * math.Sqrt(c2) / c1)
	inv := 1 / float32(toks)
	upd := func(p, m, v []float32, get func(g *grads) []float32, decay float32) {
		for i := range p {
			var g float32
			for _, w := range t.workers {
				gw := get(w)
				g += gw[i]
				gw[i] = 0
			}
			g *= inv
			m[i] += 0.1 * (g - m[i])
			v[i] += 0.001 * (g*g - v[i])
			p[i] -= a*m[i]/(float32(math.Sqrt(float64(v[i])))+1e-8) + decay*p[i]
		}
	}
	dec := float32(lr * 0.01)
	upd(t.P.W1, t.m.W1, t.v.W1, func(g *grads) []float32 { return g.W1 }, dec)
	upd(t.P.W2, t.m.W2, t.v.W2, func(g *grads) []float32 { return g.W2 }, dec)
	upd(t.P.W3, t.m.W3, t.v.W3, func(g *grads) []float32 { return g.W3 }, dec)
	upd(t.P.B1, t.m.B1, t.v.B1, func(g *grads) []float32 { return g.B1 }, 0)
	upd(t.P.B2, t.m.B2, t.v.B2, func(g *grads) []float32 { return g.B2 }, 0)
	upd(t.P.B3, t.m.B3, t.v.B3, func(g *grads) []float32 { return g.B3 }, 0)
	seen := map[uint32]struct{}{}
	for _, w := range t.workers {
		for f := range w.touched {
			seen[f] = struct{}{}
		}
		clear(w.touched)
	}
	for f := range seen {
		s, e := int(f)*D, int(f)*D+D
		upd(t.P.Emb[s:e], t.m.Emb[s:e], t.v.Emb[s:e], func(g *grads) []float32 { return g.Emb[s:e] }, dec)
	}
	return
}

func (p *Params) backprop(ex *Example, g *grads, rng *rand.Rand) (float64, int) {
	n := len(ex.Toks)
	if n == 0 {
		return 0, 0
	}
	x := make([]float32, n*D)
	feats := make([][]uint32, n)
	scale := make([]float32, n)
	const keep = 0.8
	for t, tk := range ex.Toks {
		fs := features(nil, ex.Text[tk.Start:tk.End], tk.Break)
		if rng.Float32() < 0.35 { // forget the word itself, keep its spelling
			fs = fs[1:]
		}
		if rng.Float32() < 0.03 { // or everything, so context must carry it
			fs = fs[:0]
		}
		feats[t] = fs
		if len(fs) == 0 {
			continue
		}
		s := 1 / float32(math.Sqrt(float64(len(fs))))
		scale[t] = s
		row := x[t*D : t*D+D]
		for _, f := range fs {
			e := p.Emb[int(f)*D : int(f)*D+D]
			for i := range row {
				row[i] += e[i] * s
			}
		}
	}
	mask := make([]float32, n*D)
	for i := range mask {
		if rng.Float32() < keep {
			mask[i] = 1 / float32(keep)
		}
		x[i] *= mask[i]
	}
	a := make([]float32, n*H1)
	conv(a, x, p.W1, p.B1, n, D, H1)
	c := make([]float32, n*H2)
	conv(c, a, p.W2, p.B2, n, H1, H2)
	mc := make([]float32, n*H2)
	for i := range mc {
		if rng.Float32() < keep {
			mc[i] = 1 / float32(keep)
		}
		c[i] *= mc[i]
	}

	dc := make([]float32, n*H2)
	loss := 0.0
	const smooth = 0.02
	for t := 0; t < n; t++ {
		row := c[t*H2 : t*H2+H2]
		var z [NTags]float32
		for k := range z {
			z[k] = p.B3[k] + dot(p.W3[k*H2:], row)
		}
		q := softmax(&z)
		y := ex.Tags[t]
		loss -= math.Log(float64(q[y]) + 1e-9)
		for k := range q {
			d := q[k] - smooth/NTags
			if k == int(y) {
				d -= 1 - smooth
			}
			g.B3[k] += d
			axpy(g.W3[k*H2:k*H2+H2], row, d)
			axpy(dc[t*H2:t*H2+H2], p.W3[k*H2:k*H2+H2], d)
		}
	}
	for i := range dc {
		dc[i] *= mc[i]
	}
	da := make([]float32, n*H1)
	convBack(da, dc, c, a, p.W2, g.W2, g.B2, n, H1, H2)
	dx := make([]float32, n*D)
	convBack(dx, da, a, x, p.W1, g.W1, g.B1, n, D, H1)
	for t, fs := range feats {
		row := dx[t*D : t*D+D]
		for i := range row {
			row[i] *= mask[t*D+i]
		}
		for _, f := range fs {
			g.touched[f] = struct{}{}
			axpy(g.Emb[int(f)*D:int(f)*D+D], row, scale[t])
		}
	}
	return loss, n
}

func axpy(dst, x []float32, a float32) {
	x = x[:len(dst)]
	for i := range dst {
		dst[i] += a * x[i]
	}
}

func convBack(din, dout, out, in, w, gw, gb []float32, n, d, h int) {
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
		x, dx := in[lo*d:hi*d], din[lo*d:hi*d]
		for j := 0; j < h; j++ {
			e := dout[t*h+j]
			if e == 0 || out[t*h+j] <= 0 {
				continue
			}
			gb[j] += e
			r := j*Win*d + off
			axpy(gw[r:r+len(x)], x, e)
			axpy(dx, w[r:r+len(x)], e)
		}
	}
}
