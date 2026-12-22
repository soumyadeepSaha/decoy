// Command decoy-train trains the name detector from scratch and writes
// nn/model.bin. Run train/fetch.sh first to download the public corpora.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/soumyadeepSaha/decoy/nn"
)

var tagOf = map[string]uint8{
	"PER": nn.BPer, "person": nn.BPer,
	"ORG": nn.BOrg, "corporation": nn.BOrg, "group": nn.BOrg,
	"LOC": nn.BLoc, "location": nn.BLoc,
}

// readIOB reads a column file. With "# text =" comments the original spacing
// is used; otherwise tokens are joined by spaces.
func readIOB(path string, word, tag int, sep string) []nn.Example {
	f, err := os.Open(path)
	if err != nil {
		log.Fatalf("%v (run train/fetch.sh first)", err)
	}
	defer f.Close()
	var out []nn.Example
	var words, tags []string
	raw := ""
	flush := func() {
		if len(words) == 0 {
			return
		}
		text := raw
		if text == "" {
			text = strings.Join(words, " ")
		}
		var spans []span
		at := 0
		for i, w := range words {
			j := strings.Index(text[at:], w)
			if j < 0 {
				continue
			}
			s, e := at+j, at+j+len(w)
			at = e
			bio, kind, _ := strings.Cut(tags[i], "-")
			t, ok := tagOf[kind]
			if !ok {
				continue
			}
			prev := i > 0 && strings.HasSuffix(tags[i-1], "-"+kind)
			if bio == "I" && prev && len(spans) > 0 {
				spans[len(spans)-1].end = e
			} else {
				spans = append(spans, span{s, e, t})
			}
		}
		out = append(out, label(text, spans))
		words, tags, raw = nil, nil, ""
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "-DOCSTART-") {
			flush()
			continue
		}
		if strings.HasPrefix(l, "# ") {
			if t, ok := strings.CutPrefix(l, "# text = "); ok {
				raw = t
			}
			continue
		}
		c := strings.Split(l, sep)
		if len(c) <= max(word, tag) {
			continue
		}
		words, tags = append(words, c[word]), append(tags, c[tag])
	}
	flush()
	return out
}

func goldSpans(ex nn.Example) map[[2]int]bool {
	g := map[[2]int]bool{}
	for i := 0; i < len(ex.Tags); i++ {
		if ex.Tags[i] != nn.BPer && ex.Tags[i] != nn.IPer {
			continue
		}
		j := i
		for j+1 < len(ex.Tags) && ex.Tags[j+1] == nn.IPer {
			j++
		}
		g[[2]int{ex.Toks[i].Start, ex.Toks[j].End}] = true
		i = j
	}
	return g
}

type score struct{ TP, FP, FN, tokHit, tokGold, tokPred int }

func (s score) prf() (p, r, f float64) {
	p = float64(s.TP) / math.Max(1, float64(s.TP+s.FP))
	r = float64(s.TP) / math.Max(1, float64(s.TP+s.FN))
	return p, r, 2 * p * r / math.Max(1e-9, p+r)
}

func (s score) String() string {
	p, r, f := s.prf()
	tp := float64(s.tokHit) / math.Max(1, float64(s.tokPred))
	tr := float64(s.tokHit) / math.Max(1, float64(s.tokGold))
	return fmt.Sprintf("exact span P %.1f R %.1f F1 %.1f | name words P %.1f R %.1f", 100*p, 100*r, 100*f, 100*tp, 100*tr)
}

// eval counts exact-span matches and also word-level coverage: a leaked
// surname matters even when the first name was caught.
func eval(m *nn.Model, exs []nn.Example, bias float32) (s score) {
	for _, ex := range exs {
		g := goldSpans(ex)
		pred := m.People(ex.Text, bias)
		for _, p := range pred {
			if g[[2]int{p.Start, p.End}] {
				s.TP++
			} else {
				s.FP++
			}
		}
		for i, t := range ex.Toks {
			gold := ex.Tags[i] == nn.BPer || ex.Tags[i] == nn.IPer
			hit := false
			for _, p := range pred {
				if t.Start >= p.Start && t.End <= p.End {
					hit = true
				}
			}
			if gold {
				s.tokGold++
			}
			if hit {
				s.tokPred++
			}
			if gold && hit {
				s.tokHit++
			}
		}
		s.FN += len(g)
	}
	s.FN -= s.TP
	return
}

func lowered(exs []nn.Example, r *rand.Rand, frac float32) []nn.Example {
	var out []nn.Example
	for _, ex := range exs {
		l := strings.ToLower(ex.Text)
		if len(l) == len(ex.Text) && r.Float32() < frac {
			out = append(out, nn.Example{Text: l, Toks: ex.Toks, Tags: ex.Tags})
		}
	}
	return out
}

// readCode cuts source files into short pieces. net/http, encoding/json and
// strings are left out so false alarms on code can be measured on them.
func readCode(dirs []string) (out []nn.Example) {
	for _, d := range dirs {
		filepath.WalkDir(d, func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			switch filepath.Ext(path) {
			case ".go", ".py", ".js", ".ts", ".tsx", ".jsx", ".mjs":
			default:
				return nil
			}
			for _, s := range []string{"/net/http/", "/encoding/json/", "/src/strings/", ".min.", "/testdata/", "names"} {
				if strings.Contains(path, s) {
					return nil
				}
			}
			b, err := os.ReadFile(path)
			if err != nil || len(b) > 1<<20 {
				return nil
			}
			ls := strings.Split(string(b), "\n")
			for i := 20; i+8 < len(ls); i += 60 { // skip licence headers, sample thinly
				t := strings.Join(ls[i:i+8], "\n")
				if len(t) < 900 {
					out = append(out, label(t, nil))
				}
			}
			return nil
		})
	}
	return
}

func main() {
	log.SetFlags(0)
	data := flag.String("data", "train/data", "directory with the downloaded corpora")
	names := flag.String("names", "train/names", "directory with the name lists")
	out := flag.String("out", "nn/model.bin", "output file")
	epochs := flag.Int("epochs", 12, "training epochs")
	nSynth := flag.Int("synth", 22000, "synthetic examples per epoch")
	code := flag.String("code", filepath.Join(runtime.GOROOT(), "src"), "comma separated directories of source code, used as text without names")
	evalOnly := flag.Bool("eval", false, "only score the model in -out")
	flag.Parse()

	r := rand.New(rand.NewPCG(7, 7))
	p := func(f string) string { return filepath.Join(*data, f) }
	ewtDev := readIOB(p("ewt-dev.iob2"), 1, 2, "\t")
	ewtTest := readIOB(p("ewt-test.iob2"), 1, 2, "\t")
	wnutTest := readIOB(p("wnut-test.conll"), 0, 1, "\t")
	lexT, lexH, err := loadLexicon(*names)
	if err != nil {
		log.Fatal(err)
	}
	held := &synth{rand.New(rand.NewPCG(99, 1)), lexH}
	seen := &synth{rand.New(rand.NewPCG(98, 1)), lexT}
	var synDev []nn.Example // picks the epoch: training templates, fresh draws
	for i := 0; i < 500; i++ {
		synDev = append(synDev, seen.make(templates, true))
	}
	var synTest []nn.Example
	for i := 0; i < 1500; i++ {
		synTest = append(synTest, held.make(heldTemplates, false))
	}
	report := func(m *nn.Model, bias float32) {
		log.Printf("EWT test (emails, reviews, forums, human-labelled)  %v", eval(m, ewtTest, bias))
		log.Printf("WNUT-17 test (noisy social media, human-labelled)   %v", eval(m, wnutTest, bias))
		log.Printf("Unseen names in unseen prompt templates (synthetic) %v", eval(m, synTest, bias))
	}
	if *evalOnly {
		b, err := os.ReadFile(*out)
		if err != nil {
			log.Fatal(err)
		}
		m, err := nn.Load(b)
		if err != nil {
			log.Fatal(err)
		}
		for _, bias := range []float32{0, 0.5, 1} {
			log.Printf("bias %.1f", bias)
			report(m, bias)
		}
		return
	}

	real := readIOB(p("ewt-train.iob2"), 1, 2, "\t")
	real = append(real, readIOB(p("wnut-train.conll"), 0, 1, "\t")...)
	real = append(real, readIOB(p("wnut-dev.conll"), 0, 1, "\t")...)
	nameless := readCode(strings.Split(*code, ","))
	log.Printf("%d pieces of source code", len(nameless))
	log.Printf("%d human-labelled examples, %d synthetic per epoch, %d weights", len(real), *nSynth,
		nn.Buckets*nn.D+nn.H1*(nn.Win*nn.D+1)+nn.H2*(nn.Win*nn.H1+1)+nn.NTags*(nn.H2+1))

	params := nn.NewParams(r)
	tr := nn.NewTrainer(params, runtime.NumCPU(), 11)
	syn := &synth{rand.New(rand.NewPCG(5, 5)), lexT}
	best := -1.0
	const batch = 24
	start := time.Now()
	total := *epochs * (len(real)*22/10 + *nSynth + 5000) / batch
	step := 0
	for e := 1; e <= *epochs; e++ {
		exs := append([]nn.Example{}, real...)
		exs = append(exs, real...)
		exs = append(exs, lowered(real, r, 0.2)...)
		for i := 0; i < min(5000, len(nameless)); i++ {
			exs = append(exs, nameless[r.IntN(len(nameless))])
		}
		for i := 0; i < *nSynth; i++ {
			exs = append(exs, syn.make(templates, true))
		}
		r.Shuffle(len(exs), func(i, j int) { exs[i], exs[j] = exs[j], exs[i] })
		var loss float64
		var n int
		for i := 0; i+batch <= len(exs); i += batch {
			step++
			lr := 0.003 * math.Max(0.03, 0.5*(1+math.Cos(math.Pi*math.Min(1, float64(step)/float64(total)))))
			l, k := tr.Batch(exs[i:i+batch], lr)
			loss += l
			n += k
		}
		m := params.Model()
		d, s := eval(m, ewtDev, 0), eval(m, synDev, 0)
		_, _, f := d.prf()
		_, _, f2 := s.prf()
		f = (f + f2) / 2
		log.Printf("epoch %2d  loss %.4f  %4.0fs  dev %v  synth %v", e, loss/float64(n), time.Since(start).Seconds(), d, s)
		if f > best {
			best = f
			if err := os.WriteFile(*out, params.Encode(), 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}
	b, _ := os.ReadFile(*out)
	m, _ := nn.Load(b)
	log.Printf("best model (%d KB):", len(b)/1024)
	report(m, 0)
}
