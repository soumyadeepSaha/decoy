package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/soumyadeepSaha/decoy/engine"
)

const prompt = "Write to Priya Sharma at priya.sharma@acme.in, call +91 98765 43210"

var private = []string{"Priya", "Sharma", "acme.in", "98765", "hunter2"}

// setup runs a proxy in front of a fake API. The API sees the request body
// and answers however the test likes.
func setup(t *testing.T, api func(body string, w http.ResponseWriter)) (*httptest.Server, *string) {
	t.Helper()
	var seen string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen = r.URL.String() + "\n" + string(b)
		api(string(b), w)
	}))
	t.Cleanup(up.Close)
	u, _ := url.Parse(up.URL)
	p := httptest.NewServer(&Proxy{Engine: engine.New(), Routes: map[string]*url.URL{"": u, "x": u}})
	t.Cleanup(p.Close)
	return p, &seen
}

func post(t *testing.T, url, body string) string {
	t.Helper()
	res, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func noLeak(t *testing.T, seen string) {
	t.Helper()
	for _, s := range private {
		if strings.Contains(seen, s) {
			t.Errorf("upstream saw %q in %s", s, seen)
		}
	}
}

func lastText(body string) string {
	var r struct{ Messages []struct{ Content string } }
	json.Unmarshal([]byte(body), &r)
	return r.Messages[len(r.Messages)-1].Content
}

func TestPlainReply(t *testing.T) {
	p, seen := setup(t, func(body string, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": "x", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "You said: " + lastText(body)}}}})
	})
	got := post(t, p.URL+"/x/v1/chat/completions?a=1", `{"model":"gpt-x", "temperature":1.0,"messages":[{"role":"user","content":"`+prompt+`"}]}`)
	noLeak(t, *seen)
	if !strings.Contains(*seen, `{"model":"gpt-x", "temperature":1.0,"messages"`) || !strings.HasPrefix(*seen, "/v1/chat/completions?a=1\n") {
		t.Error("the rest of the request changed:", *seen)
	}
	if !strings.Contains(got, "You said: "+prompt) {
		t.Error(got)
	}
}

func collect(sse string, pick func(m map[string]any) string) string {
	var b strings.Builder
	for _, l := range strings.Split(sse, "\n") {
		d, ok := strings.CutPrefix(l, "data: ")
		if !ok || d == "[DONE]" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(d), &m) != nil {
			panic("bad event: " + d)
		}
		b.WriteString(pick(m))
	}
	return b.String()
}

func at(v any, path ...any) string {
	for _, k := range path {
		switch k := k.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			a, _ := v.([]any)
			if k >= len(a) {
				return ""
			}
			v = a[k]
		}
	}
	s, _ := v.(string)
	return s
}

func chunks(s string, n int) (out []string) {
	for ; len(s) > n; s = s[n:] {
		out = append(out, s[:n])
	}
	return append(out, s)
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestOpenAIStream(t *testing.T) {
	for n := 1; n < 12; n++ {
		p, seen := setup(t, func(body string, w http.ResponseWriter) {
			w.Header().Set("Content-Type", "text/event-stream")
			for _, c := range chunks("Sure. "+lastText(body), n) {
				fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%s},\"finish_reason\":null}]}\n\n", js(c))
			}
			io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		})
		got := post(t, p.URL+"/v1/chat/completions", `{"stream":true,"messages":[{"role":"user","content":"`+prompt+`"}]}`)
		noLeak(t, *seen)
		if s := collect(got, func(m map[string]any) string { return at(m, "choices", 0, "delta", "content") }); s != "Sure. "+prompt {
			t.Fatalf("chunk size %d: %q\n%s", n, s, got)
		}
		if i, j := strings.LastIndex(got, "\"content\""), strings.Index(got, "\"stop\""); i > j {
			t.Fatal("text arrived after the stop event")
		}
	}
}

func TestAnthropicStreamWithTool(t *testing.T) {
	const pw = `hun"ter2\x9`
	p, seen := setup(t, func(body string, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		text := lastText(body)
		fmt.Fprintf(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		for _, c := range chunks(text, 4) {
			fmt.Fprintf(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":%s}}\n\n", js(c))
		}
		io.WriteString(w, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		for _, c := range chunks(js(map[string]string{"cmd": text}), 5) {
			fmt.Fprintf(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":%s}}\n\n", js(c))
		}
		io.WriteString(w, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":1}\n\n")
	})
	full := prompt + ` password='` + pw + `'`
	got := post(t, p.URL+"/v1/messages", `{"stream":true,"messages":[{"role":"user","content":`+js(full)+`}]}`)
	noLeak(t, *seen)
	if s := collect(got, func(m map[string]any) string { return at(m, "delta", "text") }); s != full {
		t.Errorf("text: %q\nsent %s", s, *seen)
	}
	args := collect(got, func(m map[string]any) string { return at(m, "delta", "partial_json") })
	var a struct{ Cmd string }
	if err := json.Unmarshal([]byte(args), &a); err != nil || a.Cmd != full {
		t.Errorf("tool input: %v %q", err, args)
	}
}

func TestResponsesStream(t *testing.T) {
	p, seen := setup(t, func(body string, w http.ResponseWriter) {
		var r struct{ Input string }
		json.Unmarshal([]byte(body), &r)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, c := range chunks(r.Input, 3) {
			fmt.Fprintf(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"m\",\"output_index\":0,\"content_index\":0,\"delta\":%s}\n\n", js(c))
		}
		fmt.Fprintf(w, "event: response.output_text.done\ndata: {\"type\":\"response.output_text.done\",\"item_id\":\"m\",\"output_index\":0,\"content_index\":0,\"text\":%s}\n\n", js(r.Input))
	})
	got := post(t, p.URL+"/v1/responses", `{"input":"`+prompt+`"}`)
	noLeak(t, *seen)
	if s := collect(got, func(m map[string]any) string { return at(m, "delta") }); s != prompt {
		t.Error(s)
	}
	if s := collect(got, func(m map[string]any) string { return at(m, "text") }); s != prompt {
		t.Error("done event:", s)
	}
}

func TestGeminiStream(t *testing.T) {
	p, seen := setup(t, func(body string, w http.ResponseWriter) {
		var r struct {
			Contents []struct{ Parts []struct{ Text string } }
		}
		json.Unmarshal([]byte(body), &r)
		w.Header().Set("Content-Type", "text/event-stream")
		cs := chunks(r.Contents[0].Parts[0].Text, 6)
		for i, c := range cs {
			fin := ""
			if i == len(cs)-1 {
				fin = `,"finishReason":"STOP"`
			}
			fmt.Fprintf(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":%s}]}%s}]}\r\n\r\n", js(c), fin)
		}
	})
	got := post(t, p.URL+"/v1beta/models/g:streamGenerateContent?alt=sse", `{"contents":[{"parts":[{"text":"`+prompt+`"}]}]}`)
	noLeak(t, *seen)
	if s := collect(got, func(m map[string]any) string { return at(m, "candidates", 0, "content", "parts", 0, "text") }); s != prompt {
		t.Error(s)
	}
}

func TestToolTrafficIsChecked(t *testing.T) {
	p, seen := setup(t, func(body string, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	})
	req := `{"model":"m","tools":[{"name":"send","description":"d"}],"messages":[` +
		`{"role":"assistant","content":[{"type":"thinking","thinking":"t","signature":"s"},{"type":"tool_use","id":"toolu_1","name":"send","input":{"name":"Priya Sharma","type":"call +91 98765 43210"}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"DB_PASS=hunter2"}]},` +
		`{"role":"assistant","tool_calls":[{"id":"c","type":"function","function":{"name":"send","arguments":"{\"to\":\"priya.sharma@acme.in\"}"}}]}]}`
	got := post(t, p.URL+"/v1/messages", req)
	noLeak(t, *seen)
	for _, s := range []string{`"id":"toolu_1"`, `"name":"send","input"`, `"tool_use_id":"toolu_1"`, `"signature":"s"`, `"model":"m"`} {
		if !strings.Contains(*seen, s) {
			t.Error("protocol field changed:", s)
		}
	}
	if got != req {
		t.Errorf("round trip\n want %s\n got  %s", req, got)
	}
}

func TestRefusesWhatItCannotCheck(t *testing.T) {
	called := false
	p, _ := setup(t, func(string, http.ResponseWriter) { called = true })
	res, err := http.Post(p.URL+"/v1/files", "multipart/form-data; boundary=x", strings.NewReader("--x\r\nPriya Sharma\r\n--x--"))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 415 || called {
		t.Error("an unreadable upload was forwarded", res.StatusCode)
	}
	r, _ := http.NewRequest("POST", p.URL+"/v1/messages", strings.NewReader("{}"))
	r.Host = "evil.example"
	if res, _ := http.DefaultClient.Do(r); res.StatusCode != 403 || called {
		t.Error("a foreign Host was accepted", res.StatusCode)
	}
}

func FuzzRewrite(f *testing.F) {
	f.Add([]byte(`{"a": [1, "x\n", {"b":null}], "c":"é"}`))
	f.Add([]byte(` "\ud83d\ude00" `))
	f.Fuzz(func(t *testing.T, b []byte) {
		out, err := rewrite(b, func(_ []string, s string) string { return s + "!" })
		if err != nil {
			return
		}
		if !json.Valid(out) {
			t.Fatalf("%q became invalid %q", b, out)
		}
		same, _ := rewrite(b, func(_ []string, s string) string { return s })
		if string(same) != string(b) {
			t.Fatal("changed without being asked")
		}
	})
}
