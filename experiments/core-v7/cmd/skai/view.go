package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

// This file is the projection: time and mass, worked out from how handles were
// made. It saves nothing, not even between two calls. Nothing else refers to it.

func init() { projections["view"] = view }

// The supervisor makes these itself, so no core can have these producers.
const (
	inputProducer    = "input@1"
	observerProducer = "observer@1"
)

type Seen struct {
	Handle string  `json:"handle"`
	Time   int     `json:"time"`
	Mass   float64 `json:"mass"`
}

type View struct {
	From *string `json:"from"`
	Seen []Seen  `json:"seen"`
}

func view(a *App, by string, args Object) (any, error) {
	if now := a.handles[a.holders[by]]; now != nil && now.producer != observerProducer {
		return nil, fmt.Errorf("%s is not an observer", by)
	}
	from := a.holders[by]
	if args["from"] != nil {
		var ok bool
		if from, ok = args["from"].(string); !ok || from == "" {
			return nil, errors.New("from must be a handle")
		}
	}
	if from == "" {
		return View{Seen: []Seen{}}, nil
	}
	return project(a.handles, a.holders, from)
}

// project needs the holders only to know which revisions have been undone.
func project(handles map[string]*Handle, holders map[string]string, from string) (any, error) {
	walked := walk(handles, holders)
	if walked[from] == nil {
		return nil, fmt.Errorf("%q is not something that can be viewed from", from)
	}
	references := map[string][]string{} // to each walked handle
	steps := map[string][]string{}      // both ways
	join := func(a, b string) {
		steps[a] = append(steps[a], b)
		steps[b] = append(steps[b], a)
	}
	for name, h := range walked {
		for _, d := range distinct(h.dependencies) {
			if walked[d] != nil {
				references[d] = append(references[d], name)
				join(name, d)
			}
		}
		if h.producer == observerProducer && h.previous != "" {
			join(name, h.previous)
		}
	}

	times := timesFrom(from, steps)
	seen := []Seen{}
	for name, h := range walked {
		time, reached := times[name]
		if reached && h.revision && h.producer != observerProducer {
			seen = append(seen, Seen{name, time, mass(references[name], times)})
		}
	}
	slices.SortFunc(seen, func(a, b Seen) int {
		return cmp.Or(cmp.Compare(b.Mass, a.Mass), cmp.Compare(a.Time, b.Time), cmp.Compare(a.Handle, b.Handle))
	})
	return View{&from, seen}, nil
}

// walk finds every input, and every holder's revisions by following previous
// from the current one. That leaves out what has been undone.
func walk(handles map[string]*Handle, holders map[string]string) map[string]*Handle {
	walked := map[string]*Handle{}
	for name, h := range handles {
		if h.producer == inputProducer {
			walked[name] = h
		}
	}
	for _, current := range holders {
		for h := handles[current]; h != nil; h = handles[h.previous] {
			walked[h.name] = h
		}
	}
	return walked
}

// timesFrom counts the fewest steps to everything that can be reached.
func timesFrom(from string, steps map[string][]string) map[string]int {
	times := map[string]int{from: 0}
	for queue := []string{from}; len(queue) > 0; queue = queue[1:] {
		for _, next := range steps[queue[0]] {
			if _, reached := times[next]; !reached {
				times[next] = times[queue[0]] + 1
				queue = append(queue, next)
			}
		}
	}
	return times
}

func mass(references []string, times map[string]int) (sum float64) {
	var reached []int
	for _, r := range references {
		if time, ok := times[r]; ok {
			reached = append(reached, time)
		}
	}
	slices.Sort(reached) // so equal times add up to exactly equal masses
	for _, time := range reached {
		sum += 1 / float64(1+time)
	}
	return sum
}

func distinct(names []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(names)))
}
