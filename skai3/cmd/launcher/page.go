package launcher

import (
	"encoding/json"
	"fmt"
	"log"
	"time"
)

type page struct {
	engine       Engine
	session      string
	pid          int
	waited, quit bool
	waitErr      error

	suspended         int
	answers           [][]byte
	heartbeat, status []byte
	nextBeat          time.Time
	tick, ack         int
	unresponsive      bool
	showWarning       func() func()
	dismiss           func()

	delivery                            int
	view                                []byte
	started                             time.Time
	pending, retried, fallback, stalled bool
	resync, dirty                       bool
}

func (p *page) next() frame {
	switch {
	case len(p.answers) > 0:
		return frame{kind: 'A', data: p.answers[0]}
	case p.heartbeat != nil:
		return frame{kind: 'H', data: p.heartbeat}
	case p.status != nil:
		return frame{kind: 'S', data: p.status}
	case p.pending:
		return frame{kind: 'V', data: p.view}
	}
	return frame{}
}

func (p *page) sent(kind byte) {
	switch kind {
	case 'A':
		p.answers[0] = nil
		p.answers = p.answers[1:]
	case 'H':
		p.heartbeat = nil
	case 'S':
		p.status = nil
	case 'V':
		p.pending = false
	}
}

func (p *page) prepare(fallback bool) error {
	id, view, err := p.engine.Prepare(p.session)
	if err != nil {
		return err
	}
	return p.offer(id, view, fallback)
}

func (p *page) offer(id int, view []byte, fallback bool) error {
	if id <= 0 || len(view)+header > 32<<20 {
		return fmt.Errorf("invalid full delivery %d (%d bytes)", id, len(view))
	}
	p.delivery, p.view, p.started = id, view, time.Now()
	p.pending, p.retried, p.fallback = true, false, fallback
	p.resync, p.dirty = false, false
	return nil
}

func (p *page) dismissWarning() {
	if p.dismiss != nil {
		p.dismiss()
		p.dismiss = nil
	}
}

// A delivery receipt and a heartbeat can recover independently.
func (p *page) updateStatus() {
	switch {
	case p.unresponsive:
		p.status = []byte(`{"status":"unresponsive"}`)
	case p.stalled:
		p.status = []byte(`{"status":"stalled"}`)
	default:
		p.status = []byte(`{"status":"recovered"}`)
	}
}

func (p *page) installed() error {
	p.delivery, p.view, p.pending = 0, nil, false
	p.resync = false
	if p.stalled {
		p.stalled = false
		p.updateStatus()
		return p.observe("recovery", "delivery acknowledged")
	}
	return nil
}

func (p *page) receive(f frame) error {
	switch f.kind {
	case 'F':
		log.Printf("studio=%d active", p.pid)
	case 'Q':
		if string(f.data) != "{}" {
			return nil
		}
		p.quit = true
		return p.observe("close", "quit")
	case 'H':
		var pong struct{ Tick int }
		if json.Unmarshal(f.data, &pong) == nil && pong.Tick > p.ack && pong.Tick <= p.tick {
			p.ack = pong.Tick
			if p.unresponsive && p.tick-p.ack < 3 {
				p.unresponsive = false
				p.dismissWarning()
				p.updateStatus()
				return p.observe("recovery", "heartbeat resumed")
			}
		}
	case 'R':
		p.resync = true
	case 'I':
		var receipt struct {
			Session  string
			Delivery int
		}
		if json.Unmarshal(f.data, &receipt) != nil || receipt.Session != p.session || receipt.Delivery != p.delivery || p.delivery == 0 {
			return nil
		}
		if err := p.engine.Installed(p.session, p.delivery); err != nil {
			return err
		}
		if err := p.installed(); err != nil {
			return err
		}
		if p.dirty {
			return p.prepare(false)
		}
	case 'A':
		answer, id, view, implicit, err := p.engine.Act(p.session, f.data, p.delivery)
		if err != nil {
			return err
		}
		if implicit != 0 && implicit == p.delivery {
			if err := p.installed(); err != nil {
				return err
			}
		}
		return p.complete(answer, id, view)
	}
	return nil
}

func (p *page) complete(answer []byte, id int, view []byte) error {
	if answer == nil {
		p.suspended++
		return nil
	}
	if len(answer)+header > 64<<10 {
		return fmt.Errorf("oversized answer")
	}
	p.answers = append(p.answers, answer)
	if id != 0 {
		return p.offer(id, view, false)
	}
	if p.delivery != 0 {
		p.dirty = true
	} else if p.dirty {
		return p.prepare(false)
	}
	return nil
}

func (p *page) timer(now time.Time, blocked bool) error {
	if !now.Before(p.nextBeat) {
		if p.tick-p.ack >= 3 && !p.unresponsive {
			p.unresponsive = true
			if err := p.observe("heartbeat-failure", "three missed replies"); err != nil {
				return err
			}
			p.updateStatus()
			if p.showWarning != nil {
				p.dismiss = p.showWarning()
			}
		}
		p.nextBeat = now.Add(time.Second)
		p.tick++
		p.heartbeat = fmt.Appendf(nil, `{"tick":%d}`, p.tick)
	}
	age := now.Sub(p.started)
	if p.resync && !blocked && age >= 2*time.Second {
		return p.prepare(false)
	}
	if p.delivery == 0 || age < 2*time.Second {
		return nil
	}
	if age >= 4*time.Second && !p.fallback {
		if !blocked {
			return p.prepare(true)
		}
		p.resync = true
	}
	if (p.fallback && age >= 4*time.Second || age >= 8*time.Second) && !p.stalled {
		p.stalled = true
		p.updateStatus()
		return p.observe("stall", fmt.Sprintf("delivery %d", p.delivery))
	}
	if !p.retried && !blocked && !p.stalled {
		p.retried, p.pending = true, true
	}
	return nil
}
