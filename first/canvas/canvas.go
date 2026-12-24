// Package canvas owns the shape and composition of ink. No runtime access.
package canvas

import "first"

type Mark struct {
	Color  string      `json:"color"`
	Size   float64     `json:"size"`
	Points [][]float64 `json:"points"`
}

func Config() first.Config {
	return first.Config{Cores: map[string]first.Core{"mark/1": create(mark), "char/1": create(character), "undo/1": undo}}
}

func reject(reason string) first.H { return first.New(first.Output{Failure: reason}) }

func create(build func(first.Input) first.H) first.Core {
	return func(h first.H) first.H {
		var in first.Input
		if h.Value(&in) != nil || len(in.Cells) == 0 || in.Cells[0].Rev != 0 {
			return reject("need fresh key")
		}
		data := build(in)
		if data == "" {
			return reject("invalid creation")
		}
		return first.New(first.Output{Writes: map[string]first.H{in.Cells[0].Key: data}, Reply: data})
	}
}

func mark(in first.Input) first.H {
	var m Mark
	if len(in.Cells) != 1 || in.Body.Value(&m) != nil || m.Color == "" || m.Size <= 0 || len(m.Points) == 0 {
		return ""
	}
	// JSON rejects non-finite floats. Reject null coordinates too.
	var raw struct{ Points [][]*float64 }
	if in.Body.Value(&raw) != nil {
		return ""
	}
	for _, p := range raw.Points {
		if len(p) != 2 || p[0] == nil || p[1] == nil {
			return ""
		}
	}
	return first.New("mark", in.Body)
}

func character(in first.Input) first.H {
	var letter string
	if len(in.Cells) < 2 || in.Body.Value(&letter) != nil || letter == "" {
		return ""
	}
	var parts []first.H
	for _, c := range in.Cells[1:] {
		if _, ok := readMark(c.Data); !ok {
			return ""
		}
		parts = append(parts, c.Data)
	}
	return first.New(letter, parts...)
}

func undo(h first.H) first.H {
	var in first.Input
	if h.Value(&in) != nil || len(in.Cells) != 1 || in.Cells[0].Data == "" {
		return reject("no live creation")
	}
	return first.New(first.Output{Writes: map[string]first.H{in.Cells[0].Key: ""}, Reply: first.New("removed")})
}

func readMark(h first.H) (m Mark, ok bool) {
	var label string
	if h != "" && h.Value(&label) == nil && label == "mark" {
		if p := h.Parts(); len(p) == 1 && p[0].Value(&m) == nil && len(m.Points) > 0 {
			return m, true
		}
	}
	return m, false
}

type Stroke struct {
	ID string `json:"id"`
	Mark
}

func Project(cells []first.Cell) []Stroke {
	strokes := []Stroke{}
	for _, c := range cells {
		if m, ok := readMark(c.Data); ok {
			strokes = append(strokes, Stroke{c.Key, m})
		}
	}
	return strokes
}

func Marks(cells []first.Cell) []Mark {
	marks := []Mark{}
	for _, s := range Project(cells) {
		marks = append(marks, s.Mark)
	}
	return marks
}
