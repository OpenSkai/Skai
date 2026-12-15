package reconstruction

import (
	"go/scanner"
	"go/token"
	"regexp"
	"strconv"
	"strings"
)

// Derive probes only on the verifier side, after Act has returned. Passing a
// quoted literal through Go's formatter preserves arbitrary bytes as data.
var intentLiteral = regexp.MustCompile("\x60([^\x60\n]+)\x60|" + `"([^"\n]+)"|'([^'\n]+)'|[.a-zA-Z_][a-zA-Z_0-9./-]*`)

func probes(source, intent string) []string {
	const limit = 128
	var seeds []string
	seen := map[string]bool{}
	for _, v := range edges {
		seen[v] = true
	}
	add := func(v string) {
		if v != "" && len(v) <= 256 && !seen[v] && len(seeds) < limit {
			seen[v] = true
			seeds = append(seeds, v)
		}
	}
	var scan scanner.Scanner
	scan.Init(token.NewFileSet().AddFile("leaf.go", -1, len(source)), []byte(source), nil, 0)
	for {
		_, kind, lit := scan.Scan()
		if kind == token.EOF {
			break
		}
		if kind == token.STRING || kind == token.CHAR {
			if v, err := strconv.Unquote(lit); err == nil {
				add(v)
			}
		}
	}
	for _, m := range intentLiteral.FindAllStringSubmatch(intent, limit) {
		if m[1] != "" {
			add(m[1])
		} else if m[2] != "" {
			if v, err := strconv.Unquote(m[0]); err == nil {
				add(v)
			} else {
				add(m[2])
			}
		} else if m[3] != "" {
			add(m[3])
		} else {
			token := strings.TrimSuffix(m[0], ".")
			if strings.ContainsAny(token, "._/") || strings.IndexAny(token, "0123456789") >= 0 {
				add(token)
			}
		}
	}
	// Probe literals both alone and in positions used by classifiers: directory
	// components, tokens with suffixes, and substrings of a larger message.
	inputs := append([]string(nil), seeds...)
	for _, v := range seeds {
		for _, s := range []string{v + "/sample.txt", "src/" + v + "/sample.txt", v + "0", v + "01", "before " + v + " after", strings.ToUpper(v)} {
			if !seen[s] {
				seen[s] = true
				inputs = append(inputs, s)
			}
		}
	}
	return inputs
}

var edges = []string{"", "\n", "\n\n", "a", "a\n", "a\n\n", "a\nb", "\r\n", "\x00", "\xff", "🍵\n世界", "\u2028", " \t\r"}

const Baseline = 5470

// Samples preserves runtime 110's ordered cases, including non-UTF8 input.
func Samples(source, intent string, challenge Suite) Suite {
	var s Suite
	add := func(input string) { s.Samples = append(s.Samples, Sample{Input: input}) }
	for _, v := range edges {
		add(v)
	}
	for size := 2; size <= 6; size++ {
		for n := 0; n < 1<<(2*size); n++ {
			buf := make([]byte, size)
			for i := range buf {
				buf[i] = "a\n\r\x00"[(n>>(2*i))&3]
			}
			add(string(buf))
		}
	}
	add(string(make([]byte, 65536)))
	for _, v := range probes(source, intent) {
		add(v)
	}
	s.Samples = append(s.Samples, challenge.Samples...)
	return s
}
