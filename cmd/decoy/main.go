// Command decoy keeps private values away from AI services.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/soumyadeepSaha/decoy/engine"
	"github.com/soumyadeepSaha/decoy/proxy"
)

var version = "0.1.0"

const usage = `decoy swaps private values for realistic fakes before an AI sees them,
and puts the real ones back in the answer. Everything happens on this machine.

  decoy run -- <command>     run an AI tool with its API traffic protected
  decoy proxy                keep a protecting proxy running
  decoy scan [file ...]      list private values; exits 1 if there are any
  decoy cloak   -map m.json  swap values in stdin, remember them in m.json
  decoy restore -map m.json  put them back

Add -h to a command for its options.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "run":
		err = run(args)
	case "proxy":
		err = serve(args)
	case "scan":
		err = scan(args)
	case "cloak":
		err = pipe(args, true)
	case "restore":
		err = pipe(args, false)
	case "version", "-v", "--version":
		fmt.Println("decoy", version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var ex *exec.ExitError
	if errors.As(err, &ex) {
		os.Exit(ex.ExitCode())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "decoy:", err)
		os.Exit(2)
	}
}

// common adds the options every command shares.
func common(fs *flag.FlagSet) func() (*engine.Engine, error) {
	words := fs.String("words", "", "file of extra words to hide, one per line")
	off := fs.String("off", "", "categories to leave alone, comma separated (name, phone, ip, ...)")
	return func() (*engine.Engine, error) {
		e := engine.New()
		if *words != "" {
			b, err := os.ReadFile(*words)
			if err != nil {
				return nil, err
			}
			e.SetWords(strings.Split(string(b), "\n"))
		}
		if *off != "" {
			known := map[string]bool{}
			for _, k := range engine.Kinds {
				known[string(k)] = true
			}
			var ks []engine.Kind
			for _, k := range strings.Split(*off, ",") {
				k = strings.TrimSpace(k)
				if !known[k] {
					return nil, fmt.Errorf("unknown category %q; there are %v", k, engine.Kinds)
				}
				ks = append(ks, engine.Kind(k))
			}
			e.SetOff(ks)
		}
		return e, nil
	}
}

func pipe(args []string, cloak bool) error {
	fs := flag.NewFlagSet("decoy", flag.ExitOnError)
	mk := common(fs)
	file := fs.String("map", "", "file that remembers which decoy stands for what (keep it private)")
	fs.Parse(args)
	if *file == "" {
		return errors.New("-map is needed, or the values could never be restored")
	}
	e, err := mk()
	if err != nil {
		return err
	}
	load := func() error {
		b, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		if err := e.Import(b); err != nil {
			return fmt.Errorf("%s: %w", *file, err)
		}
		return nil
	}
	if !cloak {
		s := e.Stream()
		buf := make([]byte, 32<<10)
		for first := true; ; first = false {
			n, err := os.Stdin.Read(buf)
			if first { // in a pipeline the map exists only once text arrives
				if err := load(); err != nil {
					return err
				}
			}
			fmt.Print(s.Write(string(buf[:n])))
			if err != nil {
				fmt.Print(s.Close())
				return nil
			}
		}
	}
	if err := load(); err != nil && !os.IsNotExist(err) {
		return err
	}
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	out, found := e.Cloak(string(in))
	if err := os.WriteFile(*file, e.Export(), 0o600); err != nil {
		return err
	}
	fmt.Print(out)
	fmt.Fprintln(os.Stderr, "decoy:", proxy.Summary(found))
	return nil
}

type hit struct {
	File  string      `json:"file"`
	Line  int         `json:"line"`
	Col   int         `json:"col"`
	Kind  engine.Kind `json:"kind"`
	Value string      `json:"value"`
}

func scan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	mk := common(fs)
	asJSON := fs.Bool("json", false, "print JSON")
	show := fs.Bool("show", false, "print values in full instead of masked")
	fs.Parse(args)
	e, err := mk()
	if err != nil {
		return err
	}
	files := fs.Args()
	if len(files) == 0 {
		files = []string{"-"}
	}
	hits := []hit{}
	for _, f := range files {
		var b []byte
		if f == "-" {
			b, err = io.ReadAll(os.Stdin)
		} else {
			b, err = os.ReadFile(f)
		}
		if err != nil {
			return err
		}
		text := string(b)
		for _, x := range e.Scan(text) {
			h := hit{f, 1 + strings.Count(text[:x.Start], "\n"), x.Start - strings.LastIndexByte(text[:x.Start], '\n'), x.Kind, x.Value}
			if !*show {
				h.Value = mask(x.Value)
			}
			hits = append(hits, h)
		}
	}
	if *asJSON {
		en := json.NewEncoder(os.Stdout)
		en.SetIndent("", "  ")
		en.Encode(hits)
	} else {
		for _, h := range hits {
			fmt.Printf("%s:%d:%d  %-9s %s\n", h.File, h.Line, h.Col, h.Kind, strings.ReplaceAll(h.Value, "\n", " "))
		}
	}
	if len(hits) > 0 {
		os.Exit(1)
	}
	return nil
}

func mask(v string) string {
	r := []rune(v)
	keep := min(2, len(r)/3)
	return string(r[:keep]) + strings.Repeat("█", min(len(r)-keep, 10))
}

func proxyFlags(fs *flag.FlagSet) func() (*proxy.Proxy, error) {
	mk := common(fs)
	uploads := fs.Bool("allow-uploads", false, "forward file uploads, which cannot be checked")
	return func() (*proxy.Proxy, error) {
		e, err := mk()
		if err != nil {
			return nil, err
		}
		return &proxy.Proxy{Engine: e, Routes: proxy.Defaults(), AllowOpaque: *uploads,
			Log: func(s string) { fmt.Fprintln(os.Stderr, "decoy:", s) }}, nil
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("proxy", flag.ExitOnError)
	mk := proxyFlags(fs)
	listen := fs.String("listen", "127.0.0.1:7777", "address to listen on")
	to := fs.String("to", "", "upstream for paths other than /openai, /anthropic and /gemini, for example http://localhost:11434")
	fs.Parse(args)
	p, err := mk()
	if err != nil {
		return err
	}
	if *to != "" {
		u, err := url.Parse(*to)
		if err != nil || u.Host == "" {
			return fmt.Errorf("-to needs a full URL, not %q", *to)
		}
		p.Routes[""] = u
	}
	l, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	at := "http://" + l.Addr().String()
	if a := l.Addr().(*net.TCPAddr); !a.IP.IsLoopback() {
		p.AnyHost = true
		fmt.Fprintln(os.Stderr, "decoy: warning: other machines can reach this proxy and read restored values")
	}
	fmt.Fprintf(os.Stderr, `decoy is listening. Point your tools at it:

  export OPENAI_BASE_URL=%s/openai/v1
  export ANTHROPIC_BASE_URL=%s/anthropic
  export GOOGLE_GEMINI_BASE_URL=%s/gemini

`, at, at, at)
	return http.Serve(l, p)
}

// run starts a proxy on a free port and the user's command behind it.
func run(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	mk := proxyFlags(fs)
	quiet := fs.Bool("q", false, "print nothing until the command ends")
	fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("what should I run? For example: decoy run -- python app.py")
	}
	p, err := mk()
	if err != nil {
		return err
	}
	if *quiet {
		p.Log = nil
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	at := "http://" + l.Addr().String()
	env := os.Environ()
	for _, v := range []struct{ name, route, suffix string }{
		{"OPENAI_BASE_URL", "openai", "/v1"},
		{"ANTHROPIC_BASE_URL", "anthropic", ""},
		{"GOOGLE_GEMINI_BASE_URL", "gemini", ""},
	} {
		// A base URL the user already set stays the real destination.
		if old := os.Getenv(v.name); old != "" {
			u, err := url.Parse(old)
			if err != nil || u.Host == "" {
				return fmt.Errorf("%s is not a URL: %q", v.name, old)
			}
			p.Routes[v.route] = u
			env = append(env, v.name+"="+at+"/"+v.route)
		} else {
			env = append(env, v.name+"="+at+"/"+v.route+v.suffix)
		}
	}
	go http.Serve(l, p)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	signal.Ignore(os.Interrupt) // Ctrl-C belongs to the command
	c := exec.CommandContext(ctx, fs.Arg(0), fs.Args()[1:]...)
	c.Env = env
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = c.Run()
	fmt.Fprintf(os.Stderr, "decoy: %d private values stayed on this machine\n", p.Engine.Len())
	return err
}
