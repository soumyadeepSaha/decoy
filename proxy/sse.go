package proxy

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/soumyadeepSaha/decoy/engine"
)

// events relays a server-sent event stream. A decoy can be split over many
// events, so each run of text gets its own restorer. When a run ends, whatever
// the restorer still holds goes out as one extra event of the same shape.
func (p *Proxy) events(w http.ResponseWriter, body io.Reader) {
	fl, _ := w.(http.Flusher)
	s := &sse{p: p, w: w, runs: map[string]*run{}}
	br := bufio.NewReaderSize(body, 64<<10)
	var block [][]byte
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			block = append(block, line)
		}
		if err != nil || len(bytes.TrimRight(line, "\r\n")) == 0 {
			if len(block) > 0 {
				s.event(block)
				block = nil
				if fl != nil {
					fl.Flush()
				}
			}
		}
		if err != nil {
			s.flush()
			return
		}
	}
}

type run struct {
	st    *engine.Stream
	block [][]byte // last event of this run, reused as a template
	data  int      // which line of block is the data line
	path  string
}

type sse struct {
	p     *Proxy
	w     io.Writer
	runs  map[string]*run
	order []string
}

var (
	runID  = regexp.MustCompile(`"(?:index|output_index|content_index|item_id)"\s*:\s*(?:"[^"]*"|\d+)`)
	ending = regexp.MustCompile(`"(?:finish_reason|finishReason)"\s*:\s*"|"type"\s*:\s*"[a-z_.]*(?:\.done|\.completed|_stop)"`)
	argsEv = regexp.MustCompile(`"type"\s*:\s*"[a-z_.]*arguments\.delta"`)
)

// deltaPath says whether a string is a fragment of a longer run of text.
func deltaPath(path []string) bool {
	last := path[len(path)-1]
	for _, k := range path {
		if k == "delta" {
			return last == "delta" || last == "content" || last == "text" || last == "partial_json" || last == "arguments" ||
				last == "refusal" || last == "reasoning_content" || last == "reasoning"
		}
		if k == "parts" {
			return last == "text"
		}
	}
	return last == "text" && len(path) == 3 && path[0] == "choices" // legacy completions
}

func (s *sse) event(block [][]byte) {
	di := -1
	for i, l := range block {
		if bytes.HasPrefix(l, []byte("data:")) {
			di = i
			break
		}
	}
	if di < 0 {
		s.write(block)
		return
	}
	line := block[di]
	data := bytes.TrimSpace(line[5:])
	if bytes.Equal(data, []byte("[DONE]")) {
		s.flush()
		s.write(block)
		return
	}
	end := ending.Match(data)
	id := string(bytes.Join(runID.FindAll(data, -1), nil))
	args := argsEv.Match(data)
	touched := map[string]bool{}
	out, err := rewrite(data, func(path []string, v string) string {
		if len(path) == 0 || !deltaPath(path) {
			return s.p.restoreValue(path, v)
		}
		ps := strings.Join(path, "/")
		key := id + "|" + ps
		r := s.runs[key]
		if r == nil {
			r = &run{st: s.p.Engine.Stream(), path: ps}
			if last := path[len(path)-1]; args || last == "partial_json" || last == "arguments" {
				r.st.Escape = escape
			}
			s.runs[key] = r
			s.order = append(s.order, key)
		}
		r.block, r.data = block, di
		touched[key] = true
		t := r.st.Write(v)
		if end {
			t += r.st.Close()
		}
		return t
	})
	if err != nil { // not JSON; nothing can be split safely, so restore what is whole
		out = []byte(s.p.Engine.Restore(string(data)))
	}
	if end {
		s.flush()
	}
	nb := append([][]byte{}, block...)
	nb[di] = append(append([]byte("data: "), out...), '\n')
	s.write(nb)
}

// flush closes every run and sends what it still held.
func (s *sse) flush() {
	for _, key := range s.order {
		r := s.runs[key]
		rest := r.st.Close()
		if rest == "" {
			continue
		}
		data := bytes.TrimSpace(r.block[r.data][5:])
		out, err := rewrite(data, func(path []string, v string) string {
			if strings.Join(path, "/") == r.path {
				return rest
			}
			if len(path) > 0 && deltaPath(path) {
				return "" // already sent
			}
			return v
		})
		if err != nil {
			continue
		}
		nb := append([][]byte{}, r.block...)
		nb[r.data] = append(append([]byte("data: "), out...), '\n')
		s.write(nb)
	}
	clear(s.runs)
	s.order = s.order[:0]
}

func (s *sse) write(block [][]byte) {
	for _, l := range block {
		s.w.Write(l)
	}
}
