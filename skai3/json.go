package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// A JSON value is nil, a bool, a float64, a string, a list or an object.
type (
	object = map[string]any
	list   = []any
)

// raw is canonical JSON already.
type raw []byte

// maxDepth keeps every value we write readable again: encoding/json gives up at 10,000 levels.
const maxDepth = 1000

// encode writes canonical JSON (RFC 8785), or says why the value has none.
func encode(v any) ([]byte, error) { return appendJSON(nil, v, 0) }

func appendJSON(b []byte, v any, depth int) (_ []byte, err error) {
	switch v.(type) {
	case list, object:
		if depth > maxDepth {
			return nil, fmt.Errorf("nested more than %d levels deep", maxDepth)
		}
	}
	switch v := v.(type) {
	case raw:
		return append(b, v...), nil
	case nil:
		return append(b, "null"...), nil
	case bool:
		return strconv.AppendBool(b, v), nil
	case float64:
		return appendNumber(b, v)
	case string:
		return appendString(b, v)
	case list:
		b = append(b, '[')
		for i, item := range v {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = appendJSON(b, item, depth+1); err != nil {
				return nil, err
			}
		}
		return append(b, ']'), nil
	case object:
		b = append(b, '{')
		for i, key := range keys(v) {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = appendString(b, key); err != nil {
				return nil, err
			}
			b = append(b, ':')
			if b, err = appendJSON(b, v[key], depth+1); err != nil {
				return nil, err
			}
		}
		return append(b, '}'), nil
	}
	return nil, fmt.Errorf("a %T is not JSON", v)
}

// appendNumber writes a number as ECMAScript does.
func appendNumber(b []byte, f float64) ([]byte, error) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, errors.New("a number is not finite")
	}
	if f == 0 {
		return append(b, '0'), nil // -0 too
	}
	if size := math.Abs(f); size >= 1e-6 && size < 1e21 {
		return strconv.AppendFloat(b, f, 'f', -1, 64), nil
	}
	text := strconv.FormatFloat(f, 'e', -1, 64)
	return append(b, strings.Replace(text, "e-0", "e-", 1)...), nil
}

// appendString writes a string as ECMAScript's JSON.stringify does.
func appendString(b []byte, s string) ([]byte, error) {
	if !utf8.ValidString(s) {
		return nil, errors.New("a text is not valid Unicode")
	}
	b = append(b, '"')
	from := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= ' ' && c != '"' && c != '\\' {
			continue
		}
		b = append(b, s[from:i]...)
		from = i + 1
		if short := strings.IndexByte("\"\\\b\f\n\r\t", c); short >= 0 {
			b = append(b, '\\', `"\bfnrt`[short])
		} else {
			b = fmt.Appendf(b, `\u%04x`, c)
		}
	}
	return append(append(b, s[from:]...), '"'), nil
}

// keys are an object's keys in canonical order, which is by UTF-16 code units.
func keys[V any](o map[string]V) []string {
	out := make([]string, 0, len(o))
	for key := range o {
		out = append(out, key)
	}
	slices.SortFunc(out, func(a, b string) int {
		if !beyondBMP(a) && !beyondBMP(b) {
			return strings.Compare(a, b) // UTF-8 sorts the same way
		}
		return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
	})
	return out
}

func beyondBMP(s string) bool {
	for i := range len(s) {
		if s[i] >= 0xF0 {
			return true
		}
	}
	return false
}

// decode reads one JSON value exactly, or says why it cannot be kept exactly.
func decode(text []byte) (any, error) {
	if !utf8.Valid(text) || loneSurrogate(text) {
		return nil, errors.New("a text is not valid Unicode")
	}
	d := json.NewDecoder(bytes.NewReader(text))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("more than one JSON value")
	}
	return exact(v)
}

// loneSurrogate looks for an escaped half of a character, which encoding/json would quietly replace.
func loneSurrogate(text []byte) bool {
	unit := func(i int) rune {
		if i+6 > len(text) || text[i] != '\\' || text[i+1] != 'u' {
			return 0
		}
		n, _ := strconv.ParseUint(string(text[i+2:i+6]), 16, 16)
		return rune(n)
	}
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' {
			continue
		}
		if u := unit(i); utf16.IsSurrogate(u) {
			if utf16.DecodeRune(u, unit(i+6)) == utf8.RuneError {
				return true
			}
			i += 11
		} else {
			i++ // what is escaped may be a backslash
		}
	}
	return false
}

// exact turns the digits in v into numbers, in place.
func exact(v any) (_ any, err error) {
	switch v := v.(type) {
	case json.Number:
		return exactNumber(string(v))
	case list:
		for i := range v {
			if v[i], err = exact(v[i]); err != nil {
				return nil, err
			}
		}
	case object:
		for key := range v {
			if v[key], err = exact(v[key]); err != nil {
				return nil, err
			}
		}
	}
	return v, nil
}

// exactNumber accepts digits that say exactly what a binary64 is, or that are the
// shortest way to name one, as 0.1 is. Others would silently become another number.
func exactNumber(digits string) (float64, error) {
	f, err := strconv.ParseFloat(digits, 64)
	if f == 0 {
		f = 0 // and not -0
	}
	shortest := strconv.FormatFloat(f, 'g', -1, 64)
	if err == nil && digits == shortest {
		return f, nil
	}
	sent := decimal(digits)
	if err != nil || sent != decimal(shortest) && sent != decimal(strconv.FormatFloat(f, 'e', 766, 64)) {
		return 0, fmt.Errorf("%.40s is not exactly a binary64", digits)
	}
	return f, nil
}

// decimal writes a number in one way only: its digits without outer zeros, and the power of ten after them.
func decimal(s string) string {
	s, power, _ := strings.Cut(strings.ToLower(s), "e")
	sign := ""
	if strings.HasPrefix(s, "-") {
		s, sign = s[1:], "-"
	}
	whole, fraction, _ := strings.Cut(s, ".")
	digits := whole + fraction
	short := strings.TrimRight(digits, "0")
	exp, err := strconv.Atoi(power)
	if err != nil && power != "" {
		exp = math.MaxInt32 // no binary64 is there
	}
	exp += len(digits) - len(short) - len(fraction)
	short = strings.TrimLeft(short, "0")
	if short == "" {
		return "0"
	}
	return fmt.Sprintf("%s%se%d", sign, short, exp)
}

// num is a whole number as JSON has it.
func num(n int) any { return float64(n) }

// whole reads a whole number.
func whole(v any) (int, bool) {
	f, ok := v.(float64)
	return int(f), ok && f == math.Trunc(f) && math.Abs(f) <= 1<<53
}

func texts(names []string) list {
	out := make(list, len(names))
	for i, name := range names {
		out[i] = name
	}
	return out
}

// names reads a list of texts.
func names(v any) ([]string, bool) {
	items, ok := v.(list)
	out := make([]string, len(items))
	for i := range items {
		var is bool
		out[i], is = items[i].(string)
		ok = ok && is
	}
	return out, ok
}

// has says whether o has exactly these keys.
func has(o object, want ...string) bool {
	for _, key := range want {
		if _, ok := o[key]; !ok {
			return false
		}
	}
	return len(o) == len(want)
}

func length(s string) int { return utf8.RuneCountInString(s) }
