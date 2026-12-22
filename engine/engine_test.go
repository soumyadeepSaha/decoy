package engine

import (
	"fmt"
	"math/rand/v2"
	"net/netip"
	"strings"
	"testing"
)

func engine() *Engine { return NewWithKey([]byte("test key")) }

// wants maps a prompt to the private values that must not survive in it.
var wants = []struct {
	text   string
	hidden []string
}{
	{"Hi, I'm Priya Sharma. Email priya.sharma@acme.in, phone +91 98765 43210.", []string{"Priya", "Sharma", "priya.sharma", "acme.in", "98765 43210"}},
	{"Tell Mr. Rao that Anita will be late.", []string{"Rao", "Anita"}},
	{"Regards,\nSoumyadeep Saha", []string{"Soumyadeep", "Saha"}},
	{"Patient name: Maria Gonzalez, DOB: 14/03/1991", []string{"Maria", "Gonzalez", "14/03"}},
	{"born on March 4, 1988 in Pune", []string{"March 4"}},
	{"card 4111 1111 1111 1111", []string{"4111 1111 1111 1111"}},
	{"amex 378282246310005", []string{"378282246310005"}},
	{"SSN 123-45-6789", []string{"123-45-6789"}},
	{"my social security number is 123 45 6789", []string{"123 45 6789"}},
	{"aadhaar 2341 2341 2346", []string{"2341 2341 2346"}},
	{"PAN ABCPS1234F and GSTIN 27ABCPS1234F1Z5", []string{"ABCPS1234F"}},
	{"IBAN GB82 WEST 1234 5698 7654 32", []string{"1234 5698 7654 32"}},
	{"pay to rahul.k@okhdfcbank", []string{"rahul.k@okhdfcbank"}},
	{"passport no: K1234567", []string{"K1234567"}},
	{"account number 50100234567891", []string{"50100234567891"}},
	{"NI number QQ 12 34 56 C is fake but AB 12 34 56 C is not", []string{"AB 12 34 56 C"}},
	{"Call (415) 867-2671 or 212.867.5309", []string{"867-2671", "867.5309"}},
	{"call me on 9876543210", []string{"9876543210"}},
	{"UK mobile 07911 123456 and +44 7911 123456", []string{"123456"}},
	{"I live at 221B Baker Street, London", []string{"221B Baker"}},
	{"ship to Flat 4B, 12 MG Road, Bengaluru", []string{"12 MG"}},
	{"server is 54.231.10.9 and 2a02:26f0:9500::1", []string{"54.231.10.9", "2a02:26f0"}},
	{"mac 3c:22:fb:9a:10:4e", []string{"3c:22:fb"}},
	{"OPENAI_API_KEY=sk-proj-abcdEFGH1234abcdEFGH5678", []string{"abcdEFGH1234"}},
	{"use AKIAIOSFODNN7EXAMPLE please", []string{"IOSFODNN7"}},
	{"token ghp_16C7e42F292c6912E7710c838347Ae178B4a", []string{"16C7e42F"}},
	{"Authorization: Bearer abcdef0123456789abcdef", []string{"abcdef0123456789"}},
	{"postgres://admin:s3cr3tPw!@db.internal/app", []string{"s3cr3tPw!"}},
	{`{"password": "correct horse 9", "user": "x"}`, []string{"correct horse 9"}},
	{"DB_PASS=hunter2", []string{"hunter2"}},
	{"the password is Tr0ub4dor&3", []string{"Tr0ub4dor&3"}},
	{"aws_secret_access_key = wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEZ1", []string{"wJalrXUtnFEMI"}},
	{"-----BEGIN RSA PRIVATE KEY-----\nMIIEow\nabc\n-----END RSA PRIVATE KEY-----", []string{"MIIEow"}},
	{"send 0x52908400098527886E0F7030069857D2E4169EE7", []string{"5290840009"}},
}

func TestHidesPrivateValues(t *testing.T) {
	for _, w := range wants {
		e := engine()
		out, _ := e.Cloak(w.text)
		for _, h := range w.hidden {
			if strings.Contains(out, h) {
				t.Errorf("leaked %q\n in  %s\n out %s", h, w.text, out)
			}
		}
		if back := e.Restore(out); back != w.text {
			t.Errorf("restore\n want %q\n got  %q", w.text, back)
		}
	}
}

func TestLeavesOrdinaryTextAlone(t *testing.T) {
	for _, s := range []string{
		"Explain Einstein's theory and compare it with Newton.",
		"Is Rust better than Go for a CLI?",
		"What is the capital of France? Plan a trip to Paris and Rome in May.",
		"const token = getToken(); let password: string;",
		"password: process.env.DB_PASSWORD",
		"password = os.getenv('DB_PASSWORD')",
		"api_key: YOUR_API_KEY_HERE_123",
		"The password is incorrect and the token is invalid.",
		"from flask import Flask, Request\nclass UserService:\n    pass",
		"commit 3f786850e387550fdab836ed7e6dc881de23001b on 2024-01-02",
		"uuid 550e8400-e29b-41d4-a716-446655440000",
		"version 1.2.3.4567, pi is 3.14159265358979",
		"listen on 127.0.0.1:8080 or 0.0.0.0",
		"git clone git@github.com:golang/go.git",
		"Order 1234567890123456 shipped",
		"SELECT * FROM users WHERE id = 42;",
		"func NewServer(addr string) *Server {",
		"mail someone@example.com",
		"The population is 1,428,627,663 in 2023.",
		"Write a poem about the sea.",
		"Deploy Kubernetes to the Berlin cluster.",
		"if err != nil {\n\treturn json.Unmarshal(data, &buf)\n}\n// Marshal calls the handler\nfunc (h Handler) ServeHTTP() {}",
		"Dear Hiring Manager,",
		"Sherlock Holmes lives at Baker Street",
	} {
		if out, fs := engine().Cloak(s); out != s {
			t.Errorf("changed %q\n to %q (%v)", s, out, fs)
		}
	}
}

func TestSameValueSameDecoy(t *testing.T) {
	e := engine()
	out, _ := e.Cloak("Priya Sharma wrote to Rahul Verma. Priya said Mr. Verma agreed.")
	w := strings.Fields(strings.NewReplacer(".", "", ",", "").Replace(out))
	// Priya Sharma wrote to Rahul Verma Priya said Mr Verma agreed
	if w[0] != w[6] || w[5] != w[9] {
		t.Errorf("names are not consistent: %s", out)
	}
	if got := e.Restore("Ask " + w[0] + " and Ms. " + w[1] + "'s lawyer, " + strings.ToUpper(w[4]) + "."); got != "Ask Priya and Ms. Sharma's lawyer, RAHUL." {
		t.Errorf("partial restore: %s", got)
	}
}

func TestHalfKnownName(t *testing.T) {
	e := engine()
	e.Cloak("Regards,\nAnanya")
	for i := 0; i < 20; i++ {
		out, fs := e.Cloak("Thanks,\nAnanya Sen")
		if strings.Contains(out, "Sen") || len(fs) != 1 || fs[0].Value != "Ananya Sen" {
			t.Fatalf("%s %+v", out, fs)
		}
	}
}

func TestEmailFollowsName(t *testing.T) {
	out, fs := engine().Cloak("Priya Sharma <priya.sharma@acme.in>")
	name := strings.ToLower(strings.ReplaceAll(fs[0].Decoy, " ", "."))
	if !strings.Contains(out, "<"+name+"@example.com>") {
		t.Error(out)
	}
}

func TestRestoresReformattedNumbers(t *testing.T) {
	e := engine()
	out, _ := e.Cloak("+91 98765 43210")
	d := onlyDigits(out)
	for in, want := range map[string]string{
		"Call " + d[2:7] + "-" + d[7:] + ".": "Call 98765-43210.",
		"+" + d:                              "+919876543210",
		"(" + d[2:5] + ") " + d[5:8] + "-" + d[8:]: "(987) 654-3210",
	} {
		if got := e.Restore(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestKeepAndWords(t *testing.T) {
	e := engine()
	e.SetWords([]string{"Project Falcon"})
	e.Keep("Priya Sharma", true)
	out, fs := e.Cloak("Priya Sharma runs project falcon.")
	if !strings.HasPrefix(out, "Priya Sharma runs ") || strings.Contains(strings.ToLower(out), "falcon") {
		t.Error(out)
	}
	if len(fs) != 2 || !fs[0].Kept || fs[1].Kept {
		t.Errorf("%+v", fs)
	}
	e.SetOff([]Kind{Custom})
	if out, _ := e.Cloak("project falcon"); out != "project falcon" {
		t.Error("a switched-off category still ran:", out)
	}
}

func TestPeekLeavesNoTrace(t *testing.T) {
	e := engine()
	e.Cloak("Anita Rao")
	before := string(e.Export())
	for _, w := range wants {
		peek := e.Peek(w.text)
		if after := string(e.Export()); after != before || len(e.taken) != 2 || len(e.Pairs()) != 3 {
			t.Fatalf("peek at %q changed the engine", w.text)
		}
		f := engine()
		f.Cloak("Anita Rao")
		for i, x := range f.Scan(w.text) {
			if peek[i] != x {
				t.Errorf("peek said %+v, cloak did %+v", peek[i], x)
			}
		}
	}
}

func TestCloakTwiceIsStable(t *testing.T) {
	for _, w := range wants {
		e := engine()
		a, _ := e.Cloak(w.text)
		if b, _ := e.Cloak(a); a != b {
			t.Errorf("a decoy was swapped again\n 1 %s\n 2 %s", a, b)
		}
	}
}

func TestSavedMappingSurvives(t *testing.T) {
	a := engine()
	out, _ := a.Cloak(wants[0].text)
	b := New()
	if err := b.Import(a.Export()); err != nil {
		t.Fatal(err)
	}
	if b.Restore(out) != wants[0].text {
		t.Error("import lost a mapping")
	}
	if again, _ := b.Cloak(wants[0].text); again != out {
		t.Error("decoys changed after import")
	}
	b.Forget()
	if b.Restore(out) != out || b.Len() != 0 {
		t.Error("forget kept something")
	}
}

// Every decoy must be a value that cannot belong to anyone.
func TestDecoysAreNeverReal(t *testing.T) {
	s := newStream([]byte("k"), "real")
	for i := 0; i < 3000; i++ {
		seed := fmt.Sprint(i)
		m := func(k Kind, v string) string { return mint(newStream([]byte("k"), seed), k, v) }
		if d := m(Card, "4111-1111-1111-1111"); luhn(d) || len(d) != 19 {
			t.Fatal("card", d)
		}
		if d := m(Aadhaar, "2341 2341 2346"); verhoeff(d) || d[0] > '1' {
			t.Fatal("aadhaar", d)
		}
		if d := m(IBAN, "GB82 WEST 1234 5698 7654 32"); iban(d) {
			t.Fatal("iban", d)
		}
		if d := m(SSN, "123-45-6789"); !strings.HasPrefix(d, "000-") {
			t.Fatal("ssn", d)
		}
		if d := m(PAN, "ABCPS1234F"); d[3] != 'X' || len(d) != 10 {
			t.Fatal("pan", d)
		}
		if d := m(Email, "a@b.co"); !strings.Contains(d, "@example.") {
			t.Fatal("email", d)
		}
		if d := m(Phone, "(415) 867-5309"); !strings.Contains(d, ") 555-01") {
			t.Fatal("us phone", d)
		}
		if d := m(Phone, "+1 415 867 5309"); !strings.Contains(d, " 555 01") {
			t.Fatal("us phone", d)
		}
		if d := m(Phone, "+91 98765 43210"); !strings.HasPrefix(d, "+91 00") {
			t.Fatal("phone", d)
		}
		ip := m(IP, "8.8.8.8")
		ok := false
		for _, p := range []string{"203.0.113.0/24", "198.51.100.0/24", "192.0.2.0/24"} {
			ok = ok || netip.MustParsePrefix(p).Contains(netip.MustParseAddr(ip))
		}
		if !ok {
			t.Fatal("ip", ip)
		}
		if a := netip.MustParseAddr(m(IP, "2a02:26f0:9500::1")); !netip.MustParsePrefix("2001:db8::/32").Contains(a) {
			t.Fatal("ipv6", a)
		}
	}
	_ = s
}

// However a reply is cut into pieces, the stream must equal the whole.
func TestStreamMatchesWhole(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, w := range wants {
		e := engine()
		out, _ := e.Cloak("Note: " + w.text + " Thanks. " + w.text + "\nBye ROW 12 (3) A")
		want := e.Restore(out)
		for try := 0; try < 60; try++ {
			s := e.Stream()
			var b strings.Builder
			for rest := out; rest != ""; {
				n := min(len(rest), 1+r.IntN(1+try%12))
				b.WriteString(s.Write(rest[:n]))
				rest = rest[n:]
			}
			b.WriteString(s.Close())
			if b.String() != want {
				t.Fatalf("stream\n want %q\n got  %q", want, b.String())
			}
		}
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, w := range wants {
		f.Add(w.text)
	}
	f.Fuzz(func(t *testing.T, s string) {
		e := engine()
		out, fs := e.Cloak(s)
		if back := e.Restore(out); back != s {
			t.Fatalf("lost text\n in   %q\n out  %q\n back %q\n %+v", s, out, back, fs)
		}
	})
}
