package main

import (
	"errors"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Values: nil, bool, float64, string, []any, map[string]any.
func num(f float64) string {
	if f == 0 {
		return "0"
	}
	if FAULT == "numbers" {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	neg := ""
	if f < 0 {
		neg, f = "-", -f
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	m, e, _ := strings.Cut(s, "e")
	x, _ := strconv.Atoi(e)
	d := strings.Replace(m, ".", "", 1)
	k, n := len(d), x+1
	switch {
	case k <= n && n <= 21:
		return neg + d + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return neg + d[:n] + "." + d[n:]
	case -6 < n && n <= 0:
		return neg + "0." + strings.Repeat("0", -n) + d
	}
	sign := "+"
	if n-1 < 0 {
		sign = ""
	}
	if k > 1 {
		d = d[:1] + "." + d[1:]
	}
	return neg + d + "e" + sign + strconv.Itoa(n-1)
}
func quote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 32 {
				b.WriteString(`\u00` + string("0123456789abcdef"[r>>4]) + string("0123456789abcdef"[r&15]))
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}
func keysOf(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		a, b := utf16.Encode([]rune(ks[i])), utf16.Encode([]rune(ks[j]))
		for x := 0; x < len(a) && x < len(b); x++ {
			if a[x] != b[x] {
				return a[x] < b[x]
			}
		}
		return len(a) < len(b)
	})
	return ks
}
func write(b *strings.Builder, v any) {
	switch v := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case int:
		b.WriteString(num(float64(v)))
	case float64:
		b.WriteString(num(v))
	case string:
		quote(b, v)
	case []string:
		l := make([]any, len(v))
		for i, x := range v {
			l[i] = x
		}
		write(b, l)
	case []any:
		b.WriteByte('[')
		for i, x := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			write(b, x)
		}
		b.WriteByte(']')
	case map[string]any:
		b.WriteByte('{')
		for i, k := range keysOf(v) {
			if i > 0 {
				b.WriteByte(',')
			}
			quote(b, k)
			b.WriteByte(':')
			write(b, v[k])
		}
		b.WriteByte('}')
	default:
		panic("cannot write")
	}
}
func canon(v any) string { var b strings.Builder; write(&b, v); return b.String() }

// How deep lists and objects are in each other.
func deep(v any) int {
	d := 0
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			d = max(d, deep(x))
		}
	case map[string]any:
		for _, x := range v {
			d = max(d, deep(x))
		}
	default:
		return 0
	}
	return d + 1
}

type parser struct {
	s string
	i int
}

var errJSON = errors.New("not JSON with a canonical form")

func parse(s string) (v any, err error) {
	if !utf8.ValidString(s) {
		return nil, errJSON
	}
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				v, err = nil, e
				return
			}
			panic(r)
		}
	}()
	p := &parser{s: s}
	v = p.value()
	p.space()
	if p.i != len(s) {
		panic(errJSON)
	}
	return v, nil
}
func (p *parser) space() {
	for p.i < len(p.s) && strings.IndexByte(" \t\r\n", p.s[p.i]) >= 0 {
		p.i++
	}
}
func (p *parser) peek() byte {
	if p.i >= len(p.s) {
		panic(errJSON)
	}
	return p.s[p.i]
}
func (p *parser) eat(c byte) {
	if p.peek() != c {
		panic(errJSON)
	}
	p.i++
}
func (p *parser) value() any {
	p.space()
	for w, v := range map[string]any{"null": nil, "true": true, "false": false} {
		if strings.HasPrefix(p.s[p.i:], w) {
			p.i += len(w)
			return v
		}
	}
	switch c := p.peek(); {
	case c == '"':
		return p.str()
	case c == '[':
		p.i++
		l := []any{}
		if p.space(); p.peek() == ']' {
			p.i++
			return l
		}
		for {
			l = append(l, p.value())
			if p.space(); p.peek() == ',' {
				p.i++
				continue
			}
			p.eat(']')
			return l
		}
	case c == '{':
		p.i++
		m := map[string]any{}
		if p.space(); p.peek() == '}' {
			p.i++
			return m
		}
		for {
			p.space()
			k := p.str()
			p.space()
			p.eat(':')
			m[k] = p.value()
			if p.space(); p.peek() == ',' {
				p.i++
				continue
			}
			p.eat('}')
			return m
		}
	}
	return p.number()
}
func (p *parser) str() string {
	p.eat('"')
	var b strings.Builder
	hex := func() rune {
		if p.i+4 > len(p.s) {
			panic(errJSON)
		}
		n, e := strconv.ParseUint(p.s[p.i:p.i+4], 16, 32)
		if e != nil {
			panic(errJSON)
		}
		p.i += 4
		return rune(n)
	}
	for {
		c := p.peek()
		p.i++
		switch {
		case c == '"':
			return b.String()
		case c < 32:
			panic(errJSON)
		case c != '\\':
			b.WriteByte(c)
		default:
			e := p.peek()
			p.i++
			if e == 'u' {
				r := hex()
				if utf16.IsSurrogate(r) {
					if !strings.HasPrefix(p.s[p.i:], `\u`) {
						panic(errJSON)
					}
					p.i += 2
					if r = utf16.DecodeRune(r, hex()); r == utf8.RuneError {
						panic(errJSON)
					}
				}
				b.WriteRune(r)
			} else if j := strings.IndexByte(`"\/bfnrt`, e); j >= 0 {
				b.WriteByte("\"\\/\b\f\n\r\t"[j])
			} else {
				panic(errJSON)
			}
		}
	}
}
func (p *parser) number() any {
	st := p.i
	digits := func() {
		n := p.i
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
		}
		if n == p.i {
			panic(errJSON)
		}
	}
	if p.peek() == '-' {
		p.i++
	}
	if p.peek() == '0' {
		p.i++
	} else {
		digits()
	}
	if p.i < len(p.s) && p.s[p.i] == '.' {
		p.i++
		digits()
	}
	if p.i < len(p.s) && (p.s[p.i] == 'e' || p.s[p.i] == 'E') {
		if p.i++; p.peek() == '+' || p.peek() == '-' {
			p.i++
		}
		digits()
	}
	t := p.s[st:p.i]
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsInf(f, 0) {
		panic(errJSON)
	}
	if math.Abs(f) >= 1<<53 && !strings.ContainsAny(t, ".eE") {
		x, _ := new(big.Int).SetString(t, 10)
		y, _ := new(big.Float).SetFloat64(f).Int(nil)
		if x.Cmp(y) != 0 && num(f) != t && FAULT != "rounds" {
			panic(errJSON)
		}
	}
	if f == 0 {
		f = 0
	}
	return f
}
