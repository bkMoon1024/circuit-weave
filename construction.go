package weave

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Construction stores the first appearance of each feature in an additive
// tutorial. Object order is inherited from the final drawing, even when the
// author teaches it in a different order.
type Construction struct {
	Outline int            `json:"outline"`
	Layers  int            `json:"layers"`
	Rules   int            `json:"rules"`
	Silk    int            `json:"silk,omitempty"`
	Cutouts []int          `json:"cutouts"`
	Parts   []int          `json:"parts"`
	Wires   []int          `json:"wires"`
	Tracks  []int          `json:"tracks"`
	Vias    []int          `json:"vias"`
	Zones   []int          `json:"zones"`
	Nets    map[string]int `json:"nets"`
}

type Builder struct {
	target    Project
	tape      Tape
	plan      *Construction
	partByID  map[string]int
	endpoints map[string][]string
}

func NewBuilder(target Project) *Builder {
	p := target.Clone()
	base := New(p.Title)
	base.Notes = slices.Clone(p.Notes)
	t := Start(base)
	t.Steps[0].Text = "新建空白工程"
	t.Steps[0].Detail = "从空白工程开始。先确定板框和层叠，再放置器件、连接引脚和布线。"
	t.Build = &Construction{Cutouts: make([]int, len(p.Cutouts)), Parts: make([]int, len(p.Parts)), Wires: make([]int, len(p.Wires)), Tracks: make([]int, len(p.Tracks)), Vias: make([]int, len(p.Vias)), Zones: make([]int, len(p.Zones)), Nets: map[string]int{}}
	lookup := map[string]int{}
	for i, c := range p.Parts {
		lookup[c.ID] = i
	}
	return &Builder{p, t, t.Build, lookup, p.Nets()}
}

func (b *Builder) Len() int { return len(b.tape.Steps) }

// Add assigns original object indices to one operation. A net may only be
// joined after its parts exist. Copper always follows its logical net.
func (b *Builder) Add(stage, title, detail string, c Command, indices ...int) error {
	if b.plan == nil || len(b.tape.Steps) >= 5001 || strings.TrimSpace(stage) == "" || strings.TrimSpace(title) == "" || strings.TrimSpace(detail) == "" {
		return errors.New("invalid or completed construction")
	}
	n := len(b.tape.Steps)
	p, s := b.target, b.plan
	var at *int
	var slots []int
	single := true
	switch c.Op {
	case "outline":
		c.Points = slices.Clone(p.Outline)
		at = &s.Outline
	case "rules":
		c.Rules = &p.Rules
		at = &s.Rules
	case "layers":
		c.Layers = slices.Clone(p.Layers)
		at = &s.Layers
	case "silk":
		at = &s.Silk
	case "cutout":
		slots = s.Cutouts
	case "place":
		slots = s.Parts
	case "wire":
		slots = s.Wires
	case "track":
		slots = s.Tracks
		single = false
	case "via":
		slots = s.Vias
	case "zone", "keepout":
		slots = s.Zones
		single = false
	case "net":
		if len(indices) != 0 || c.Net == "" || s.Nets[c.Net] != 0 || len(b.endpoints[c.Net]) == 0 {
			return errors.New("unknown or duplicate network")
		}
		for _, ref := range b.endpoints[c.Net] {
			key, _, _ := strings.Cut(ref, ".")
			i, found := b.partByID[key]
			if !found || s.Parts[i] == 0 {
				return fmt.Errorf("unplaced terminal %s", ref)
			}
		}
		refs := b.endpoints[c.Net]
		c.From, c.To = refs[0], refs[len(refs)-1]
		s.Nets[c.Net] = n
	default:
		return errors.New("unknown construction operation")
	}
	if at != nil {
		if *at != 0 || len(indices) != 0 || c.Op == "silk" && len(p.Silk) == 0 {
			return errors.New("duplicate or empty setup step")
		}
		*at = n
	} else if c.Op != "net" {
		if len(indices) == 0 || single && len(indices) != 1 {
			return errors.New("invalid feature count")
		}
		seen := make(map[int]bool, len(indices))
		for _, i := range indices {
			if i < 0 || i >= len(slots) || slots[i] != 0 || seen[i] {
				return errors.New("invalid or duplicate object index")
			}
			seen[i] = true
			switch c.Op {
			case "cutout":
				c.Points = slices.Clone(p.Cutouts[i])
			case "place":
				a := p.Parts[i]
				if a.ID != c.ID || s.Outline == 0 || s.Layers == 0 || s.Rules == 0 {
					return errors.New("expected configured board and correct reference")
				}
				c.At = a.At
			case "wire":
				w := p.Wires[i]
				pin := p.Pin(w.From)
				if pin == nil || p.Pin(w.To) == nil || p.Pin(w.To).Net != c.Net || w.From != c.From || w.To != c.To || s.Nets[c.Net] == 0 || pin.Net != c.Net {
					return errors.New("wire endpoints must already share a net")
				}
				c.Named = w.Named
				c.Points = slices.Clone(w.Points)
			case "track":
				v := p.Tracks[i]
				if v.Net != c.Net || v.Layer != c.Layer || s.Nets[c.Net] == 0 || v.Width < p.Rules.Width-1e-8 {
					return errors.New("track differs from net, layer or minimum width")
				}
				if i == indices[0] {
					if c.ID != v.ID {
						return errors.New("wrong trace reference")
					}
					c.Width = v.Width
				}
				if v.Width != c.Width {
					return errors.New("width change needs a separate operation")
				}
			case "via":
				v := p.Vias[i]
				if c.ID != v.ID || v.Net != c.Net || s.Nets[c.Net] == 0 || v.Hole < p.Rules.Drill-1e-8 {
					return errors.New("invalid via or missing network")
				}
				c.At = v.At
				c.Start = v.Start
				c.End = v.End
				c.Hole = v.Hole
				c.Width = v.Width
			case "zone", "keepout":
				v := p.Zones[i]
				if i == indices[0] && c.ID != v.ID {
					return errors.New("wrong copper region")
				}
				if len(c.Points) > 0 && (len(indices) != 1 || !slices.Equal(c.Points, v.Points)) {
					return errors.New("copper region outline differs from target")
				}
				if v.Layer != c.Layer || v.Net != c.Net || v.Keepout != (c.Op == "keepout") || !v.Keepout && s.Nets[c.Net] == 0 {
					return errors.New("invalid copper region")
				}
			}
		}
		if c.Op == "track" {
			if len(indices) == 1 && len(c.Points) == 0 {
				c.Points = slices.Clone(p.Tracks[indices[0]].Points)
			}
			if !samePath(p.Tracks, indices, c.Points) {
				return errors.New("trace path differs from target")
			}
		}
		for _, i := range indices {
			slots[i] = n
		}
	}
	b.tape.Steps = append(b.tape.Steps, Step{Stage: stage, Text: title, Detail: detail, Number: n, Actor: "example", Command: c, Status: "ok"})
	return nil
}

func samePath(tracks []Track, indices []int, points []Point) bool {
	if len(points) < 2 {
		return false
	}
	type edge struct{ a, b Point }
	between := func(a, b Point) edge {
		if a.X > b.X || a.X == b.X && a.Y > b.Y {
			return edge{b, a}
		}
		return edge{a, b}
	}
	remaining := map[edge]int{}
	first := tracks[indices[0]].Points
	if len(first) < 2 || points[0] != first[0] && points[0] != first[len(first)-1] {
		return false
	}
	for _, i := range indices {
		path := tracks[i].Points
		if len(path) < 2 {
			return false
		}
		for j := 1; j < len(path); j++ {
			remaining[between(path[j-1], path[j])]++
		}
	}
	for i := 1; i < len(points); i++ {
		k := between(points[i-1], points[i])
		if remaining[k] == 0 {
			return false
		}
		remaining[k]--
		if remaining[k] == 0 {
			delete(remaining, k)
		}
	}
	return len(remaining) == 0
}

func selectBuilt[T any](items []T, added []int, n int) []T {
	if len(items) == 0 {
		return items
	}
	result := make([]T, 0, len(items))
	for i, x := range items {
		if added[i] > 0 && added[i] <= n {
			result = append(result, x)
		}
	}
	return result
}
func (s Construction) matches(p Project) bool {
	return len(s.Parts) == len(p.Parts) && len(s.Vias) == len(p.Vias) && len(s.Tracks) == len(p.Tracks) && len(s.Cutouts) == len(p.Cutouts) && len(s.Zones) == len(p.Zones) && len(s.Wires) == len(p.Wires)
}
func (s Construction) project(base, p Project, n int) Project {
	if n == 0 {
		return base
	}
	if s.Outline > n {
		p.Outline = base.Outline
	}
	if s.Rules > n {
		p.Rules = base.Rules
	}
	if s.Layers > n {
		p.Layers = base.Layers
	}
	if s.Silk > n {
		p.Silk = nil
	}
	p.Parts = selectBuilt(p.Parts, s.Parts, n)
	for i, c := range p.Parts {
		copied := false
		for j, pin := range c.Pins {
			if pin.Net != "" && s.Nets[pin.Net] > n {
				if !copied {
					p.Parts[i].Pins = slices.Clone(c.Pins)
					copied = true
				}
				p.Parts[i].Pins[j].Net = ""
			}
		}
	}
	p.Tracks = selectBuilt(p.Tracks, s.Tracks, n)
	p.Vias = selectBuilt(p.Vias, s.Vias, n)
	p.Zones = selectBuilt(p.Zones, s.Zones, n)
	p.Wires = selectBuilt(p.Wires, s.Wires, n)
	p.Cutouts = selectBuilt(p.Cutouts, s.Cutouts, n)
	return p
}
func (t Tape) assemble(n int) (Project, error) {
	base, ok := t.States[t.Steps[0].Hash]
	if !ok {
		return Project{}, errors.New("initial drawing missing")
	}
	target, ok := t.States[t.Steps[len(t.Steps)-1].Hash]
	if !ok || !t.Build.matches(target) {
		return Project{}, errors.New("invalid construction feature counts")
	}
	return t.Build.project(base, target, n), nil
}

// Finish computes the actual state digest of every step while retaining only
// the starting and completed snapshots. Attach checks only to the final design.
func (b *Builder) Finish(results ...Step) (Tape, error) {
	if b.plan == nil {
		return Tape{}, errors.New("already completed")
	}
	if err := b.target.Validate(); err != nil {
		return Tape{}, err
	}
	if len(b.target.Fills) > 0 {
		return Tape{}, errors.New("recompute zone fills after assembly")
	}
	t := b.tape
	s := b.plan
	if s.Outline == 0 || s.Rules == 0 || s.Layers == 0 || len(s.Nets) != len(b.endpoints) || len(b.target.Silk) > 0 && s.Silk == 0 {
		return Tape{}, errors.New("incomplete setup or network plan")
	}
	for _, v := range [][]int{s.Parts, s.Cutouts, s.Wires, s.Tracks, s.Vias, s.Zones} {
		if slices.Contains(v, 0) {
			return Tape{}, errors.New("incomplete construction")
		}
	}
	base := t.States[t.Steps[0].Hash]
	t.Steps[0].Stage = t.Steps[1].Stage
	for i := 1; i < len(t.Steps); i++ {
		step := &t.Steps[i]
		step.Hash = s.project(base, b.target, i).Hash()
		step.Revision = t.Steps[i-1].Revision
		if step.Hash != t.Steps[i-1].Hash {
			step.Revision++
		}
	}
	head := t.Steps[len(t.Steps)-1]
	if head.Hash != b.target.Hash() {
		return Tape{}, errors.New("assembly differs from target")
	}
	t.States[head.Hash] = b.target
	for _, x := range results {
		if x.Command.Op != "check" && x.Command.Op != "simulate" && x.Command.Op != "inspect" || x.Text == "" || x.Detail == "" || x.Stage == "" || x.Status != "ok" {
			return Tape{}, errors.New("invalid inspection")
		}
		x.Number = len(t.Steps)
		x.Hash = head.Hash
		x.Revision = head.Revision
		x.Actor = "example"
		t.Steps = append(t.Steps, x)
	}
	b.plan = nil
	return t, nil
}

func (t Tape) verifyBuild() error {
	if len(t.States) != 2 || len(t.Steps) < 4 || len(t.Steps) > 5001 {
		return errors.New("invalid construction dimensions")
	}
	target, ok := t.States[t.Steps[len(t.Steps)-1].Hash]
	if !ok || !t.Build.matches(target) || target.Validate() != nil {
		return errors.New("invalid final project")
	}
	b := NewBuilder(target)
	if t.Steps[0].Hash != b.tape.Steps[0].Hash || t.Steps[0].Actor != "system" || t.Steps[0].Status != "ok" || t.Steps[0].Solution != nil || t.Steps[0].Report != nil || t.Steps[0].Stimulus != nil || t.Steps[0].Analysis != nil {
		return errors.New("unexpected starting state")
	}
	indices := make([][]int, len(t.Steps))
	schedule := t.Build
	for _, items := range [][]int{schedule.Parts, schedule.Cutouts, schedule.Wires, schedule.Tracks, schedule.Vias, schedule.Zones} {
		for i, n := range items {
			if n < 1 || n >= len(indices) {
				return errors.New("invalid object step")
			}
			indices[n] = append(indices[n], i)
		}
	}
	last := 0
	for i := 1; i < len(t.Steps); i++ {
		x := t.Steps[i]
		if x.Actor != "example" || x.Status != "ok" || x.Stage == "" || x.Detail == "" || x.Text == "" {
			return fmt.Errorf("invalid build step %d", i)
		}
		if x.Command.Op == "check" || x.Command.Op == "simulate" || x.Command.Op == "inspect" {
			break
		}
		if x.Report != nil || x.Solution != nil || x.Stimulus != nil || x.Analysis != nil {
			return fmt.Errorf("unexpected inspection in step %d", i)
		}
		if x.Command.Op == "track" {
			pos := slices.IndexFunc(indices[i], func(j int) bool { return j < len(target.Tracks) && target.Tracks[j].ID == x.Command.ID })
			if pos < 0 {
				return errors.New("missing starting trace")
			}
			indices[i][0], indices[i][pos] = indices[i][pos], indices[i][0]
		}
		if e := b.Add(x.Stage, x.Text, x.Detail, x.Command, indices[i]...); e != nil {
			return fmt.Errorf("step %d: %w", i, e)
		}
		last = i
	}
	for _, x := range t.Steps[last+1:] {
		if x.Actor != "example" || (x.Command.Op == "simulate") != (x.Solution != nil) || (x.Command.Op == "simulate") != (x.Stimulus != nil) || (x.Command.Op == "check") != (x.Report != nil) {
			return errors.New("unexpected inspection data")
		}
	}
	verified, err := b.Finish(t.Steps[last+1:]...)
	if err != nil {
		return err
	}
	if !equalBuild(*verified.Build, *schedule) {
		return errors.New("construction does not match actions")
	}
	for i, x := range t.Steps {
		if !reflect.DeepEqual(x.Command, verified.Steps[i].Command) {
			return fmt.Errorf("invalid geometry at step %d", i)
		}
		if verified.Steps[i].Hash != x.Hash || verified.Steps[i].Revision != x.Revision {
			return fmt.Errorf("invalid digest at step %d", i)
		}
	}
	return nil
}
func equalBuild(a, b Construction) bool {
	if a.Outline != b.Outline || a.Layers != b.Layers || a.Rules != b.Rules || a.Silk != b.Silk || len(a.Nets) != len(b.Nets) {
		return false
	}
	for k, n := range a.Nets {
		if b.Nets[k] != n {
			return false
		}
	}
	return slices.Equal(a.Parts, b.Parts) && slices.Equal(a.Tracks, b.Tracks) && slices.Equal(a.Cutouts, b.Cutouts) && slices.Equal(a.Wires, b.Wires) && slices.Equal(a.Vias, b.Vias) && slices.Equal(a.Zones, b.Zones)
}
