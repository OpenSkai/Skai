package studio

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Paper coordinates are session-local. Only numeric observations cross the
// model boundary. The message itself is held verbatim, separate from layout.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type Nearby struct {
	Handle int     `json:"handle"`
	DX     float64 `json:"dx"`
	DY     float64 `json:"dy"`
}
type PaperNote struct {
	Text string `json:"text"`
	Point
	Nearby []Nearby `json:"nearby"`
}
type PaperMove struct {
	Handle   int
	From, To Point
}
type PaperChange struct {
	Kind                    string
	Handle, Parent, Blocker int
	Fixed                   bool
	At, Attempt             *Point
	Moved                   []PaperMove
	More                    int
}
type Paper struct {
	Recent   []PaperChange `json:"recent,omitempty"`
	Previous []PaperNote   `json:"previous,omitempty"`
	Point
	Nearby []Nearby `json:"nearby"`
}
type packet struct {
	Previous []packet `json:"previous,omitempty"`
	Text     string   `json:"text"`
	Origin   *Point   `json:"origin,omitempty"`
	View     string   `json:"view,omitempty"`
}

func (r Request) input() string {
	p := paperPacket(r.Text, r.Paper)
	if r.Paper != nil {
		for _, note := range r.Paper.Previous {
			p.Previous = append(p.Previous, paperPacket(note.Text, &Paper{Point: note.Point, Nearby: note.Nearby}))
		}
	}
	data, _ := json.Marshal(p)
	return string(data)
}
func paperPacket(text string, paper *Paper) packet {
	p := packet{Text: text}
	if paper != nil {
		p.Origin = &paper.Point
		var view strings.Builder
		fmt.Fprintf(&view, "at x=%g y=%g. Nearby:", p.Origin.X, p.Origin.Y)
		for _, h := range paper.Nearby[:min(40, len(paper.Nearby))] {
			if h.Handle < 1 {
				continue
			}
			slope := "vertical"
			if h.DX != 0 {
				slope = fmt.Sprintf("%.3g", h.DY/h.DX)
			} else if h.DY == 0 {
				slope = "coincident"
			}
			fmt.Fprintf(&view, "\n$%d dx=%g dy=%g distance=%.1f slope=%s", h.Handle, h.DX, h.DY, math.Hypot(h.DX, h.DY), slope)
		}
		// Keep this in the journaled observation so existing conversations
		// can use the new layout without changing their approved image.
		view.WriteString("\nTo write between two handles, use placement.between as a pair of strings, e.g. [\"$2\",\"$3\"] instead of relative_to, x and y. Pencils opens the gap.")
		appendRecent(&view, paper.Recent)
		p.View = view.String()
	}
	return p
}

// Keep the bounded event list in the same replaceable tail as locations.
// Only render known actions and numeric fields, never local prose or draft text.
func appendRecent(view *strings.Builder, changes []PaperChange) {
	started := false
	for _, c := range changes[max(0, len(changes)-5):] {
		var line strings.Builder
		switch c.Kind {
		case "user", "reply", "inspect":
			if c.Handle <= 0 || c.At == nil {
				continue
			}
			switch c.Kind {
			case "user":
				fmt.Fprintf(&line, "Human wrote $%d", c.Handle)
			case "inspect":
				fmt.Fprintf(&line, "Human inspected $%d", c.Handle)
			case "reply":
				fmt.Fprintf(&line, "Agent reply $%d", c.Handle)
				if c.Parent > 0 {
					fmt.Fprintf(&line, " to $%d", c.Parent)
				}
				if c.Attempt != nil {
					fmt.Fprintf(&line, " rejected at (%g,%g)", c.Attempt.X, c.Attempt.Y)
					if c.Blocker > 0 {
						fmt.Fprintf(&line, " by $%d", c.Blocker)
					}
					if c.Fixed {
						line.WriteString(" (fixed)")
					}
					line.WriteString(", landed")
				}
			}
			fmt.Fprintf(&line, " at (%g,%g)", c.At.X, c.At.Y)
		case "pin", "unpin":
			if c.Handle <= 0 {
				continue
			}
			verb := "pinned"
			if c.Kind == "unpin" {
				verb = "unpinned"
			}
			fmt.Fprintf(&line, "Human %s $%d", verb, c.Handle)
		case "resize":
			line.WriteString("Human resized paper")
		case "layout":
			line.WriteString("Layout changed")
		default:
			continue
		}
		for _, m := range c.Moved[:min(5, len(c.Moved))] {
			if m.Handle > 0 {
				fmt.Fprintf(&line, ", moved $%d (%g,%g) to (%g,%g)", m.Handle, m.From.X, m.From.Y, m.To.X, m.To.Y)
			}
		}
		if c.More > 0 {
			fmt.Fprintf(&line, ", plus %d more", c.More)
		}
		if !started {
			view.WriteString("\nRecent changes (oldest first, absolute coordinates at the time, current map takes precedence):")
			started = true
		}
		view.WriteString("\n- " + line.String())
	}
}

func (b *Bridge) replayUsers(raw string) error {
	var p packet
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return err
	}
	for _, note := range append(p.Previous, p) {
		if err := b.out.Encode(event{Kind: "user", Text: note.Text, Origin: note.Origin}); err != nil {
			return err
		}
	}
	return nil
}

type Placement struct {
	RelativeTo string   `json:"relative_to"`
	Between    []string `json:"between,omitempty"`
	X          *float64 `json:"x"`
	Y          *float64 `json:"y"`
}

func replyEvent(raw string) event {
	var a struct {
		Message                   string
		MessageHandle, UserHandle int
		Placement                 json.RawMessage
	}
	json.Unmarshal([]byte(raw), &a)
	e := event{Kind: "reply", Text: a.Message, MessageHandle: a.MessageHandle, UserHandle: a.UserHandle}
	// Invalid model geometry never discards an otherwise valid reply.
	var pos Placement
	if json.Unmarshal(a.Placement, &pos) == nil {
		switch {
		case len(pos.Between) == 2 && pos.Between[0] != pos.Between[1]:
			e.Placement = &Placement{Between: pos.Between}
		case pos.X != nil && pos.Y != nil && math.Abs(*pos.X) <= 10000 && math.Abs(*pos.Y) <= 10000:
			pos.Between = nil
			e.Placement = &pos
		}
	}
	return e
}
