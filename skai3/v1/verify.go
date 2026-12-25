package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// readOnly reads a log for verify and index, and says so if its last line was not finished.
func readOnly(path string, each func(*Entry) error) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	kept, err := scan(data, each)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if kept < len(data) {
		fmt.Fprintf(os.Stderr, "skai3: the last line is not finished: %d bytes left out\n", len(data)-kept)
	}
	return nil
}

func print(out io.Writer, o object) error {
	line, err := encode(o)
	if err == nil {
		_, err = out.Write(append(line, '\n'))
	}
	return err
}

// recorded is a crossing in the log, which says what could not be told in advance.
type recorded struct{ f *Handle }

func (r recorded) core(name string) *Handle {
	if kind(r.f) == "core" && r.f.str("core") == name {
		return r.f
	}
	return nil
}

func (r recorded) command(_, name string) *Handle {
	if kind(r.f) == "command" && r.f.str("name") == name {
		return r.f
	}
	return nil
}

// verify runs again what can be, and checks that everything follows from what is
// before it. It is told of programs so that a test can bring one that does not repeat.
func verify(path string, programs *Programs, out io.Writer) (good bool, err error) {
	l := newLog()
	checked, differ, broken := 0, 0, 0
	breaks := func(n int, why error) error {
		broken++
		return print(out, object{"n": num(n), "broken": clean(why.Error())})
	}
	stop := errors.New("nothing can be said of what comes after")

	err = readOnly(path, func(e *Entry) error {
		if err := l.know(e); err != nil {
			if err := breaks(e.Crossings[0].N, err); err != nil {
				return err
			}
			return stop
		}
		for i, c := range e.Crossings {
			why := l.follows(c)
			if f := l.handles[c.F]; c.Z != "" && c.Of == 0 && kind(f) != "actor" && kind(f) != "authority" {
				again, err := l.run(f, l.handles[c.X], programs)
				if err != nil {
					why = errors.Join(why, err)
				} else {
					checked++
					if z := again[len(again)-1].Name; z != c.Z {
						differ++
						if err := print(out, object{"n": num(c.N), "recorded": c.Z, "again": z}); err != nil {
							return err
						}
					}
				}
			}
			if err := l.take(c); why == nil {
				why = err
			}
			if why == nil && i == len(e.Crossings)-1 {
				why = l.ends(c)
			}
			if why != nil {
				if err := breaks(c.N, why); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, stop) {
		return false, err
	}
	return differ+broken == 0, print(out, object{
		"checked": num(checked), "differ": num(differ), "broken": num(broken), "open": l.open(),
	})
}

// follows checks that c is what the log so far calls for.
func (l *Log) follows(c Crossing) error {
	f, x, z := l.handles[c.F], l.handles[c.X], l.handles[c.Z]
	switch {
	case c.Of != 0:
		o, _ := z.Value.(object)
		_, exit := whole(o["exit"])
		if _, unrun := o["unrun"].(string); len(z.Parts) != 0 || !(unrun && len(o) == 1 || exit && has(o, "exit", "output", "stderr")) {
			return errors.New("this does not come out of a command")
		}
		return nil // take checks that it was waited for
	case c.After == 0 && kind(f) == "actor":
		if c.ID == "" {
			return errors.New("an act has no request id")
		}
		if l.shown[f.str("actor")][c.X] == 0 {
			return errors.New("the act was made from a frame this actor was not shown")
		}
		if name := f.str("actor"); f.Name != actor(name).Name {
			return errors.New("this is not an actor")
		}
		return nil
	case c.After == 0 && f.Name == look.Name:
		to := x.str("to")
		if len(x.Parts) != 1 || c.ID != "" || x.Name != handle(object{"to": to}, x.Parts[0]).Name {
			return errors.New("a look is given a name and a state")
		}
		return nil
	case c.After == 0:
		return errors.New("only an act and a look follow from nothing")
	case c.ID != "":
		return errors.New("only an act has a request id")
	}
	wantF, wantX, err := l.next(c.After, recorded{f})
	switch {
	case err != nil:
		return err
	case wantF == nil:
		return fmt.Errorf("the action had ended with crossing %d", c.After)
	case wantF.Name != c.F:
		return fmt.Errorf("something else acts after crossing %d", c.After)
	case wantX.Name != c.X:
		return errors.New("it was not given what was there to be given")
	case f.Name == authority.Name && !l.refuses(c.After, z):
		return errors.New("this is not what authority says here")
	}
	return nil
}

// refuses checks the form of what authority said. Why it did depends on the grants there were.
func (l *Log) refuses(n int, z *Handle) bool {
	key := "denied"
	if l.asks(n) > maxAsks {
		key = "failed"
	}
	return z.Name == handle(object{key: z.str(key)}).Name
}

// ends checks that an entry stops where one may: at an answer, or at a command.
func (l *Log) ends(c Crossing) error {
	n := c.N
	if c.Of != 0 {
		n = c.Of
	}
	if l.outputName(n) == "" || l.at(n).F == look.Name {
		return nil
	}
	if f, _, err := l.next(n, someone{}); err != nil || f != nil {
		return errors.New("the action stops here before it has ended")
	}
	return nil
}

// someone has a core, whatever it is called, and no command.
type someone struct{}

func (someone) core(name string) *Handle    { return handle(object{"core": name, "source": ""}) }
func (someone) command(_, _ string) *Handle { return nil }

// index prints, for each function and input, every time it was given and what came out.
func index(path string, out io.Writer) error {
	l := newLog()
	err := readOnly(path, func(e *Entry) error {
		if err := l.know(e); err != nil {
			return err
		}
		for _, c := range e.Crossings {
			if err := l.take(c); err != nil {
				return fmt.Errorf("crossing %d: %w", c.N, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	type given struct{ f, x string }
	observed := map[given]list{}
	var order []given
	for _, c := range l.crossings {
		if c.Of != 0 {
			continue
		}
		g := given{c.F, c.X}
		if observed[g] == nil {
			order = append(order, g)
		}
		var z any
		if name := l.outputName(c.N); name != "" {
			z = name
		}
		observed[g] = append(observed[g], object{"n": num(c.N), "z": z})
	}
	for _, g := range order {
		if err := print(out, object{"f": g.f, "x": g.x, "observed": observed[g]}); err != nil {
			return err
		}
	}
	return nil
}
