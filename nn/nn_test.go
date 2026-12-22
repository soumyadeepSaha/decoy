package nn

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestTokenize(t *testing.T) {
	s := "Priya's e-mail, O’Brien: don't! Émile 日本"
	var got []string
	for _, k := range Tokenize(s) {
		got = append(got, s[k.Start:k.End])
	}
	want := "Priya|'|s|e|-|mail|,|O’Brien|:|don|'|t|!|Émile|日本"
	if strings.Join(got, "|") != want {
		t.Errorf("%q", got)
	}
}

func TestFindsNames(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"Email Oluwaseun Adebayo about the invoice.": "Oluwaseun Adebayo",
		"my name is katarzyna nowak":                 "katarzyna nowak",
		"Attendees: Wei Zhang, Fatima Noor":          "Wei Zhang|Fatima Noor",
		"Deploy Kubernetes to the new cluster.":      "",
	} {
		var got []string
		for _, s := range m.People(text, 0.5) {
			got = append(got, text[s.Start:s.End])
		}
		if strings.Join(got, "|") != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

// A few steps on one sentence must teach it that sentence, through the same
// quantised file format that ships.
func TestTrainingLearns(t *testing.T) {
	text := "ask Zyx Qwv today"
	ex := Example{Text: text, Toks: Tokenize(text), Tags: []uint8{O, BPer, IPer, O}}
	p := NewParams(rand.New(rand.NewPCG(1, 1)))
	tr := NewTrainer(p, 1, 1)
	first, _ := tr.Batch([]Example{ex}, 0.01)
	var last float64
	for i := 0; i < 80; i++ {
		last, _ = tr.Batch([]Example{ex}, 0.01)
	}
	if last > first/3 {
		t.Errorf("loss went from %.2f to %.2f", first, last)
	}
	if s := p.Model().People(text, 0); len(s) != 1 || text[s[0].Start:s[0].End] != "Zyx Qwv" {
		t.Errorf("%+v", s)
	}
}

func TestLoadRejectsJunk(t *testing.T) {
	if _, err := Load([]byte("DCY1 not a model")); err == nil {
		t.Error("junk was accepted")
	}
}
