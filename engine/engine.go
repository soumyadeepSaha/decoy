// Package engine finds private values in text, swaps each for a realistic
// decoy, and puts the real values back in whatever comes out the other side.
//
// It does no I/O and never logs. The mapping lives in memory unless the caller
// chooses to save the result of Export.
package engine

import (
	"crypto/rand"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/soumyadeepSaha/decoy/nn"
)

// Finding is one private value in a scanned text. Offsets are bytes.
type Finding struct {
	Kind  Kind   `json:"kind"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Value string `json:"value"`
	Decoy string `json:"decoy"`
	// Kept is true when the user chose to send this value as it is.
	Kept bool `json:"kept,omitempty"`
}

type entry struct {
	Real  string `json:"r"`
	Decoy string `json:"d"`
	Kind  Kind   `json:"k"`
	// Sweep means: hide this exact text again wherever it reappears, even if
	// no rule or model would catch it there.
	Sweep bool `json:"s,omitempty"`
}

// Engine holds the mapping between real values and decoys. It is safe for
// concurrent use.
type Engine struct {
	mu    sync.Mutex
	key   []byte
	model *nn.Model
	bias  float32
	real  map[string]*entry
	fake  map[string]*entry
	names map[string]string // lower-case name word -> decoy word
	taken map[string]string // decoy word (lower) or digits -> what it stands for
	keep  map[string]bool   // values the user allows through, lower case
	words []string          // extra words to hide
	off   map[Kind]bool
	index map[byte][]*entry // decoys by first byte, long ones first
	seen  map[string][]nn.Span
	undo  []func() // set while peeking
	peek  bool
}

var (
	sharedModel *nn.Model
	modelOnce   sync.Once
)

// New returns an engine with a random key, so decoys differ between sessions.
func New() *Engine {
	k := make([]byte, 32)
	rand.Read(k)
	return NewWithKey(k)
}

// NewWithKey returns an engine whose decoys are a function of key alone.
func NewWithKey(key []byte) *Engine {
	modelOnce.Do(func() {
		m, err := nn.Default()
		if err != nil {
			panic(err)
		}
		sharedModel = m
	})
	return &Engine{
		key: key, model: sharedModel, bias: DefaultBias,
		real: map[string]*entry{}, fake: map[string]*entry{}, names: map[string]string{},
		taken: map[string]string{}, keep: map[string]bool{}, off: map[Kind]bool{}, index: map[byte][]*entry{},
		seen: map[string][]nn.Span{},
	}
}

// DefaultBias leans the model slightly toward hiding: a name hidden by mistake
// is restored on screen, a name missed is gone.
const DefaultBias = 0.5

// SetWords replaces the list of extra words to hide (project names, clients).
func (e *Engine) SetWords(ws []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.words = e.words[:0]
	for _, w := range ws {
		if w = strings.TrimSpace(w); utf8.RuneCountInString(w) >= 2 {
			e.words = append(e.words, w)
		}
	}
	sort.Slice(e.words, func(i, j int) bool { return len(e.words[i]) > len(e.words[j]) })
}

// SetOff switches categories off.
func (e *Engine) SetOff(ks []Kind) {
	e.mu.Lock()
	defer e.mu.Unlock()
	clear(e.off)
	for _, k := range ks {
		e.off[k] = true
	}
}

// Keep lets a value through as it is, or (on=false) hides it again.
func (e *Engine) Keep(value string, on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	l := strings.ToLower(value)
	if on {
		e.keep[l] = true
	} else {
		delete(e.keep, l)
	}
}

// Len is the number of values with a decoy.
func (e *Engine) Len() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.real)
}

// Pair is a decoy and what it stands for.
type Pair struct{ Decoy, Real string }

// Pairs lists every decoy handed out so far, single name words included.
func (e *Engine) Pairs() []Pair {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Pair, 0, len(e.fake))
	for d, en := range e.fake {
		out = append(out, Pair{d, en.Real})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Decoy < out[j].Decoy })
	return out
}

type cand struct {
	kind     Kind
	s, e     int
	surname  bool // single name after a title: "Mr. Rao"
	sweep    bool
	existing bool // already a decoy; must be left alone
}

// Scan finds private values and assigns each a decoy.
func (e *Engine) Scan(text string) []Finding {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.scan(text)
}

// Peek is Scan without remembering anything: for text still being typed, where
// "Pri" and "Priy" must not each earn a decoy. The decoys it reports are the
// ones Cloak would use.
func (e *Engine) Peek(text string) []Finding {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.peek = true
	fs := e.scan(text)
	e.peek = false
	for i := len(e.undo) - 1; i >= 0; i-- {
		e.undo[i]()
	}
	e.undo = nil
	return fs
}

// revert registers a step that Peek takes to forget what it just learned.
func (e *Engine) revert(f func()) {
	if e.peek {
		e.undo = append(e.undo, f)
	}
}

func (e *Engine) scan(text string) []Finding {
	if text == "" {
		return nil
	}
	var cs []cand
	used := make([]bool, len(text)) // bytes already claimed
	add := func(c cand) {
		if c.kind == Person {
			// "Ananya" may be known already when "Ananya Sen" turns up. Keep
			// the part that is new; neighbours are joined again below.
			for c.s < c.e && (used[c.s] || text[c.s] == ' ') {
				c.s++
			}
			for c.e > c.s && (used[c.e-1] || text[c.e-1] == ' ') {
				c.e--
			}
			if !hasWord(text[c.s:c.e]) {
				return
			}
		}
		for i := c.s; i < c.e; i++ {
			if used[i] {
				return
			}
		}
		for i := c.s; i < c.e; i++ {
			used[i] = true
		}
		cs = append(cs, c)
	}

	e.eachDecoy(text, 0, func(s, t int, _ string) { add(cand{s: s, e: t, existing: true}) })

	lower := strings.ToLower(text)
	same := len(lower) == len(text) // offsets agree
	if !e.off[Custom] {
		hay := lower
		if !same {
			hay = text
		}
		for _, w := range e.words {
			if same {
				w = strings.ToLower(w)
			}
			for at := 0; ; {
				i := strings.Index(hay[at:], w)
				if i < 0 {
					break
				}
				s := at + i
				at = s + len(w)
				if bounded(text, s, at) {
					add(cand{kind: Custom, s: s, e: at})
				}
			}
		}
	}

	digits := hasDigit(text)
	for i := range rules {
		r := &rules[i]
		if e.off[r.kind] || r.digit && !digits || r.hint != nil && !containsAny(lower, r.hint) {
			continue
		}
		for _, m := range r.re.FindAllStringSubmatchIndex(text, -1) {
			s, t := m[0], m[1]
			switch {
			case r.group > 0:
				s, t = m[2*r.group], m[2*r.group+1]
			case r.group < 0: // first group that matched
				for g := 2; g < len(m); g += 2 {
					if m[g] >= 0 {
						s, t = m[g], m[g+1]
						break
					}
				}
				for t > s && strings.IndexByte(".)]}", text[t-1]) >= 0 {
					t--
				}
			}
			if s < 0 || r.ok != nil && !r.ok(text[s:t]) || r.kind != PEM && !bounded(text, s, t) {
				continue
			}
			if (r.kind == Phone || r.kind == Card || r.kind == Aadhaar) && partOfNumber(text, s, t) {
				continue
			}
			add(cand{kind: r.kind, s: s, e: t, sweep: true})
		}
	}

	known := make([]*entry, 0, len(e.real))
	for _, en := range e.real {
		if en.Sweep && !e.off[en.Kind] && strings.Contains(text, en.Real) {
			known = append(known, en)
		}
	}
	sort.Slice(known, func(i, j int) bool {
		a, b := known[i].Real, known[j].Real
		return len(a) > len(b) || len(a) == len(b) && a < b
	})
	for _, en := range known {
		for at := 0; ; {
			i := strings.Index(text[at:], en.Real)
			if i < 0 {
				break
			}
			s := at + i
			at = s + len(en.Real)
			if bounded(text, s, at) {
				add(cand{kind: en.Kind, s: s, e: at})
			}
		}
	}

	if !e.off[Person] {
		for _, sp := range e.people(text) {
			if c, ok := nameCand(text, sp); ok {
				add(c)
			}
		}
	}

	// Two adjacent name findings ("Priya" known, "Sharma" new) read as one.
	sort.Slice(cs, func(i, j int) bool { return cs[i].s < cs[j].s })
	out := make([]Finding, 0, len(cs))
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		if c.existing {
			continue
		}
		for c.kind == Person && i+1 < len(cs) && cs[i+1].kind == Person && !cs[i+1].existing && text[c.e:cs[i+1].s] == " " {
			c.e = cs[i+1].e
			c.sweep = true
			i++
		}
		v := text[c.s:c.e]
		f := Finding{Kind: c.kind, Start: c.s, End: c.e, Value: v, Kept: e.keep[strings.ToLower(v)]}
		if c.kind == Person {
			f.Decoy = e.nameDecoy(v, c, text)
		} else {
			f.Decoy = e.decoy(c.kind, v, text)
		}
		out = append(out, f)
	}
	return out
}

// people runs the model paragraph by paragraph and remembers the results, so
// typing at the end of a long prompt, or resending a long conversation, only
// costs the paragraph that changed.
func (e *Engine) people(text string) []nn.Span {
	var out []nn.Span
	for at := 0; at < len(text); {
		end := len(text)
		if i := strings.Index(text[at:], "\n\n"); i >= 0 {
			end = at + i + 2
		}
		part := text[at:end]
		sp, ok := e.seen[part]
		if !ok {
			sp = e.model.People(part, e.bias)
			if len(e.seen) > 2000 {
				clear(e.seen)
			}
			e.seen[strings.Clone(part)] = sp
		}
		for _, x := range sp {
			x.Start += at
			x.End += at
			out = append(out, x)
		}
		at = end
	}
	return out
}

// Cloak replaces every private value with its decoy.
func (e *Engine) Cloak(text string) (string, []Finding) {
	e.mu.Lock()
	defer e.mu.Unlock()
	fs := e.scan(text)
	if len(fs) == 0 {
		return text, nil
	}
	var b strings.Builder
	at := 0
	for _, f := range fs {
		if f.Kept {
			continue
		}
		b.WriteString(text[at:f.Start])
		b.WriteString(f.Decoy)
		at = f.End
	}
	b.WriteString(text[at:])
	return b.String(), fs
}

// hasWord reports whether s has two letters in a row.
func hasWord(s string) bool {
	prev := false
	for _, r := range s {
		l := unicode.IsLetter(r)
		if l && prev {
			return true
		}
		prev = l
	}
	return false
}

func containsAny(s string, xs []string) bool {
	for _, x := range xs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

func (e *Engine) put(k Kind, real, decoy string, sweep bool) {
	if old := e.real[real]; old != nil {
		old.Sweep = old.Sweep || sweep && !e.peek
		return
	}
	en := &entry{Real: real, Decoy: decoy, Kind: k, Sweep: sweep && len(real) >= 4}
	e.real[real] = en
	e.fake[decoy] = en
	l := e.index[decoy[0]]
	i := sort.Search(len(l), func(i int) bool { return len(l[i].Decoy) < len(decoy) })
	l = append(l, nil)
	copy(l[i+1:], l[i:])
	l[i] = en
	e.index[decoy[0]] = l
	if d := digitKey(k, decoy); d != "" {
		if _, had := e.taken[d]; !had {
			e.taken[d] = seedOf(k, real)
			e.revert(func() { delete(e.taken, d) })
		}
	}
	e.revert(func() {
		delete(e.real, real)
		delete(e.fake, decoy)
		l := e.index[decoy[0]]
		for i := range l {
			if l[i] == en {
				e.index[decoy[0]] = append(l[:i:i], l[i+1:]...)
				break
			}
		}
	})
}

// digitKey is how a number is recognised after the assistant reformats it.
func digitKey(k Kind, decoy string) string {
	switch k {
	case Phone, Card, Aadhaar, SSN, Account:
		d := onlyDigits(decoy)
		if k == Phone && len(d) > 10 {
			d = d[len(d)-10:]
		}
		return d
	}
	return ""
}

func (e *Engine) decoy(k Kind, v, text string) string {
	if en := e.real[v]; en != nil {
		return en.Decoy
	}
	seed := seedOf(k, v)
	for try := 0; ; try++ {
		d := ""
		if k == Email && try == 0 {
			d = e.emailLike(v)
		}
		if d == "" {
			d = mint(newStream(e.key, string(k)+"\x00"+seed+strings.Repeat("\x00", try)), k, v)
		}
		dk := digitKey(k, d)
		if try < 50 && (d == v || e.fake[d] != nil || strings.Contains(text, d) || dk != "" && e.taken[dk] != "" && e.taken[dk] != seed) {
			continue
		}
		e.put(k, v, d, true)
		return d
	}
}

// emailLike keeps an address in step with the name beside it: if Priya Sharma
// became Rowan Hartwell, priya.sharma@acme.in becomes rowan.hartwell@example.com.
func (e *Engine) emailLike(v string) string {
	local := strings.ToLower(v[:strings.IndexByte(v, '@')])
	hit := false
	var b strings.Builder
	for i := 0; i < len(local); {
		j := i
		for j < len(local) && local[j] >= 'a' && local[j] <= 'z' {
			j++
		}
		switch {
		case j == i:
			if local[i] >= '0' && local[i] <= '9' {
				b.WriteByte('0' + (local[i]-'0'+3)%10)
			} else {
				b.WriteByte(local[i])
			}
			i++
			continue
		case e.names[local[i:j]] != "":
			b.WriteString(strings.ToLower(e.names[local[i:j]]))
			hit = true
		case j-i == 1:
			b.WriteByte('a' + (local[i]-'a'+7)%26)
		default:
			return "" // an unknown word could itself be private
		}
		i = j
	}
	if !hit {
		return ""
	}
	return b.String() + "@example.com"
}

var titles = map[string]bool{"mr": true, "mrs": true, "ms": true, "miss": true, "dr": true, "prof": true, "professor": true, "sir": true,
	"madam": true, "shri": true, "sri": true, "smt": true, "doctor": true, "uncle": true, "aunty": true, "aunt": true}

// notNames are capitalised words the model sometimes mistakes for people.
var notNames = set(`hi|hey|hello|dear|thanks|regards|team|sir|madam|manager|customer|patient|client|user|admin|best|kind|yours|sincerely|mom|dad|mum|papa|mummy|god|lord|king|queen|
gstin|gst|pan|aadhaar|aadhar|ssn|dob|iban|upi|ifsc|swift|cvv|otp|pin|passport|account|card|id|url|api|key|token|password|username|
null|undefined|true|false|string|error|name|email|phone|address|monday|tuesday|wednesday|thursday|friday|saturday|sunday|january|february|april|june|july|august|september|october|november|december|
london|berlin|tokyo|delhi|mumbai|bengaluru|bangalore|kolkata|chennai|hyderabad|pune|ahmedabad|jaipur|lucknow|dubai|singapore|toronto|vancouver|montreal|melbourne|brisbane|amsterdam|brussels|vienna|zurich|geneva|munich|hamburg|frankfurt|madrid|barcelona|lisbon|rome|milan|naples|athens|istanbul|cairo|lagos|nairobi|beijing|shanghai|seoul|osaka|bangkok|jakarta|manila|karachi|lahore|dhaka|kathmandu|colombo|moscow|warsaw|prague|budapest|stockholm|oslo|copenhagen|helsinki|dublin|edinburgh|manchester|liverpool|birmingham|boston|chicago|seattle|denver|miami|atlanta|philadelphia|california|texas|florida|europe|asia|africa|india|germany|france|spain|italy|japan|china|brazil|mexico|canada|australia|england|scotland|ireland|pakistan|bangladesh|nepal|
english|hindi|bengali|french|german|spanish|indian|american|internet|python|java|javascript|react|kubernetes|linux|windows|android|excel|google|microsoft|amazon|apple|facebook|instagram|whatsapp|youtube|twitter|netflix|marshal|unmarshal|handler|cookie|async|await|lambda|kernel|server|client`)

func nameCand(text string, sp nn.Span) (cand, bool) {
	c := cand{kind: Person, s: sp.Start, e: sp.End}
	toks := nn.Tokenize(text[c.s:c.e])
	base := c.s
	// Drop titles at the front.
	for len(toks) > 0 && titles[strings.ToLower(text[base+toks[0].Start:base+toks[0].End])] {
		toks = toks[1:]
		if len(toks) > 0 && text[base+toks[0].Start] == '.' {
			toks = toks[1:]
		}
		c.surname = true
	}
	// Drop punctuation at either end, except the dot of an initial.
	wordy := func(t nn.Token) bool {
		r, _ := utf8.DecodeRuneInString(text[base+t.Start:])
		return unicode.IsLetter(r)
	}
	for len(toks) > 0 && !wordy(toks[0]) {
		toks = toks[1:]
	}
	for len(toks) > 0 && !wordy(toks[len(toks)-1]) {
		toks = toks[:len(toks)-1]
	}
	if len(toks) == 0 {
		return c, false
	}
	c.s, c.e = base+toks[0].Start, base+toks[len(toks)-1].End
	v := text[c.s:c.e]
	letters := func(t nn.Token) int { return utf8.RuneCountInString(text[base+t.Start : base+t.End]) }
	words, long := 0, 0
	for _, t := range toks {
		if wordy(t) {
			words++
			if letters(t) > 1 {
				long++
			}
		}
	}
	if codeLine(text, c.s, c.e) {
		// Source code is full of short made-up words. Believe only a full
		// name in capitals and lower case, or one in quotes.
		first, _ := utf8.DecodeRuneInString(v)
		quoted := c.s > 0 && c.e < len(text) && strings.IndexByte("\"'`", text[c.s-1]) >= 0 && text[c.e] == text[c.s-1]
		if !unicode.IsUpper(first) || long < 2 && !quoted || !strings.Contains(v, " ") && !quoted {
			return c, false
		}
	}
	if long == 0 || dotted.MatchString(v) || hasDigit(v) || strings.ContainsAny(v, "@/\\_=\n") || publicFigure(v) {
		return c, false
	}
	if words == 1 {
		if notNames[strings.ToLower(v)] || camel.MatchString(v) || inCode(text, c.s, c.e) {
			return c, false
		}
		if !c.surname {
			c.surname = titled(text, c.s)
		}
		// One lower-case word needs more evidence than a capitalised one.
		if r, _ := utf8.DecodeRuneInString(v); unicode.IsLower(r) && sp.Score < 0.85 {
			return c, false
		}
	}
	first, _ := utf8.DecodeRuneInString(v)
	c.sweep = words > 1 || sp.Score > 0.9 && unicode.IsUpper(first)
	return c, true
}

// dotted matches a.b with letters on both sides: a path, not J. Smith.
var dotted = rx(`\p{L}{2}\.\p{L}`)

// camel matches MarshalJSON and userName, but not McDonald or DeSouza.
var camel = rx(`^(?:[^MDLVF].*|M[^ac].*|.{4,})\p{Ll}\p{Lu}`)

var codeRe = rx(`:=|==|!=|=>|->|\+\+|&&|\|\||\(\)|\);|[{};]\s*$|^\s*[}\])]|\w\(|\w\[|^\s*(?:import|package|func|def|class|const|var|let|return|if|for|while|else|case|type|public|private|static|void|int|from \S+ import|#include|SELECT|\$|//|/\*|\*|#!)\b.*[(){}=;:*.]|^\s*[\w.\[\]]+\s*[-+*/|&]?=\s`)

// codeLine reports whether the line around text[s:e] looks like source code.
func codeLine(text string, s, e int) bool {
	from := strings.LastIndexByte(text[:s], '\n') + 1
	to := len(text)
	if i := strings.IndexByte(text[e:], '\n'); i >= 0 {
		to = e + i
	}
	if to-from > 400 {
		return false
	}
	if codeRe.MatchString(text[from:to]) {
		return true
	}
	// A comment or a bare word counts as code when its neighbours are code.
	code, all := 0, 0
	look := func(l string) {
		if l = strings.TrimSpace(l); l != "" && len(l) < 400 {
			all++
			if codeRe.MatchString(l) {
				code++
			}
		}
	}
	for i, at := 0, from; i < 4 && at > 0; i++ {
		p := strings.LastIndexByte(text[:at-1], '\n') + 1
		look(text[p : at-1])
		at = p
	}
	for i, at := 0, to; i < 4 && at < len(text); i++ {
		n := len(text)
		if j := strings.IndexByte(text[at+1:], '\n'); j >= 0 {
			n = at + 1 + j
		}
		look(text[at+1 : n])
		at = n
	}
	return all >= 2 && code*2 >= all
}

// inCode spots identifiers: os.getenv, print(x), $user, <div.
func inCode(text string, s, e int) bool {
	if s > 0 && strings.IndexByte("_.$</\\#", text[s-1]) >= 0 {
		return true
	}
	if e >= len(text) {
		return false
	}
	return text[e] == '_' || text[e] == '(' || text[e] == '=' || text[e] == '[' ||
		text[e] == '.' && e+1 < len(text) && text[e+1] >= 'a' && text[e+1] <= 'z'
}

func titled(text string, s int) bool {
	before := strings.TrimRight(text[max(0, s-12):s], " .")
	i := strings.LastIndexFunc(before, func(r rune) bool { return !unicode.IsLetter(r) })
	return titles[strings.ToLower(before[i+1:])]
}

func (e *Engine) nameDecoy(v string, c cand, text string) string {
	if en := e.real[v]; en != nil {
		en.Sweep = en.Sweep || c.sweep && len(v) >= 4 && !e.peek
		return en.Decoy
	}
	toks := nn.Tokenize(v)
	letters := func(t nn.Token) int { return utf8.RuneCountInString(v[t.Start:t.End]) }
	last := -1
	words := 0
	for i, t := range toks {
		if letters(t) > 1 {
			last = i
			words++
		}
	}
	var b strings.Builder
	at := 0
	for i, t := range toks {
		b.WriteString(v[at:t.Start])
		at = t.End
		w := v[t.Start:t.End]
		r, n := utf8.DecodeRuneInString(w)
		switch {
		case !unicode.IsLetter(r):
			b.WriteString(w)
		case n == len(w): // an initial
			s := newStream(e.key, "initial\x00"+v+string(rune(i)))
			b.WriteByte(s.letter("BDFGHKNPRTVW"))
		default:
			d := e.nameWord(w, i == last && (words > 1 || c.surname || i > 0), text)
			b.WriteString(d)
			e.put(Person, w, d, c.sweep && unicode.IsUpper(r)) // lower-case words are too often ordinary ones
		}
	}
	d := b.String()
	if words > 1 || len(toks) > 1 {
		e.put(Person, v, d, c.sweep)
	}
	return d
}

var tails = []string{"", "wick", "ford", "by", "ton", "mere", "stead", "worth", "brook"}

func (e *Engine) nameWord(w string, surname bool, text string) string {
	l := strings.ToLower(w)
	d := e.names[l]
	for try := 0; d == ""; try++ {
		s := newStream(e.key, "name\x00"+l+strings.Repeat("\x00", try))
		pool := firstPool
		if surname {
			pool = lastPool
		}
		x := s.of(pool) + tails[min(try/60, len(tails)-1)]
		lx := strings.ToLower(x)
		if lx != l && (try > 600 || e.taken[lx] == "" && !strings.Contains(text, x)) {
			d = x
			e.names[l] = d
			e.taken[lx] = l
			e.revert(func() { delete(e.names, l); delete(e.taken, lx) })
		}
	}
	return matchCase(w, d)
}

// matchCase writes d in the letter case of w.
func matchCase(w, d string) string {
	switch {
	case w == strings.ToUpper(w):
		return strings.ToUpper(d)
	case w == strings.ToLower(w):
		return strings.ToLower(d)
	}
	return d
}

type saved struct {
	Key   []byte            `json:"key"`
	Items []*entry          `json:"items"`
	Names map[string]string `json:"names"`
	Keep  []string          `json:"keep"`
}

// Export returns the whole mapping, real values included. Treat it as secret.
func (e *Engine) Export() []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := saved{Key: e.key, Names: e.names}
	for _, en := range e.real {
		s.Items = append(s.Items, en)
	}
	sort.Slice(s.Items, func(i, j int) bool { return s.Items[i].Real < s.Items[j].Real })
	for k := range e.keep {
		s.Keep = append(s.Keep, k)
	}
	b, _ := json.Marshal(s)
	return b
}

// Import replaces the mapping with one from Export.
func (e *Engine) Import(b []byte) error {
	var s saved
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reset()
	if len(s.Key) > 0 {
		e.key = s.Key
	}
	for l, d := range s.Names {
		e.names[l] = d
		e.taken[strings.ToLower(d)] = l
	}
	for _, en := range s.Items {
		if en == nil || en.Real == "" || en.Decoy == "" {
			continue
		}
		e.put(en.Kind, en.Real, en.Decoy, en.Sweep)
	}
	for _, k := range s.Keep {
		e.keep[k] = true
	}
	return nil
}

// Forget wipes every mapping. Decoys already sent can no longer be restored.
func (e *Engine) Forget() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reset()
	rand.Read(e.key)
}

func (e *Engine) reset() {
	clear(e.real)
	clear(e.fake)
	clear(e.names)
	clear(e.taken)
	clear(e.keep)
	clear(e.index)
	clear(e.seen)
}
