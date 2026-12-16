package weave

import (
	"errors"
	"math"
	"slices"
	"sort"
	"strings"
)

type diagramPin struct {
	pos, exit Point
}
type diagramBox struct{ min, max Point }
type diagramLine struct {
	a, b Point
	net  string
}

func diagramWires(p Project, nets map[string][]string) []Wire {
	terminals := map[string]diagramPin{}
	boxes := make([]diagramBox, 0, len(p.Parts))
	for _, c := range p.Parts {
		dx, dy := 4.8, 4.8
		if len(c.Pins) == 1 {
			dy = 2.54
		}
		for _, pin := range c.Pins {
			a := c.Terminal(pin).Sub(c.Sch)
			dx = max(dx, math.Abs(a.X)-.1)
			dy = max(dy, math.Abs(a.Y)-.1)
		}
		box := diagramBox{c.Sch.Sub(Point{dx, dy}), c.Sch.Add(Point{dx, dy})}
		boxes = append(boxes, box)
		for _, pin := range c.Pins {
			a := c.Terminal(pin)
			off := a.Sub(c.Sch)
			b := a
			if math.Abs(off.X)/dx >= math.Abs(off.Y)/dy {
				b.X = round(c.Sch.X + math.Copysign(dx+2.64, off.X))
			} else {
				b.Y = round(c.Sch.Y + math.Copysign(dy+2.64, off.Y))
			}
			terminals[c.ID+"."+pin.Num] = diagramPin{a, b}
		}
	}
	out := []Wire{}
	used := []diagramLine{}
	for _, net := range keys(nets) {
		refs := slices.Clone(nets[net])
		sort.SliceStable(refs, func(i, j int) bool {
			a, b := terminals[refs[i]].pos, terminals[refs[j]].pos
			if a.X == b.X {
				return a.Y < b.Y
			}
			return a.X < b.X
		})
		for i := 1; i < len(refs); i++ {
			wire := Wire{From: refs[i-1], To: refs[i]}
			var path []Point
			if len(terminals) <= 360 && len(boxes) <= 150 {
				path = diagramPath(terminals[wire.From], terminals[wire.To], boxes, used, net)
			}
			if len(path) < 2 {
				wire.Named = true
			} else {
				wire.Points = slices.Clone(path[1 : len(path)-1])
				for i := 1; i < len(path); i++ {
					used = append(used, diagramLine{path[i-1], path[i], net})
				}
			}
			out = append(out, wire)
		}
	}
	return out
}

func diagramPath(a, b diagramPin, boxes []diagramBox, used []diagramLine, net string) []Point {
	x, y := a.exit, b.exit
	best := math.Inf(1)
	var out []Point
	try := func(bends ...Point) {
		chain := []Point{a.pos, x}
		chain = append(chain, bends...)
		chain = append(chain, y, b.pos)
		pts := make([]Point, 0, len(chain))
		for _, q := range chain {
			n := len(pts)
			if n > 0 && pts[n-1] == q {
				continue
			}
			if n >= 2 && math.Abs(cross(pts[n-2], pts[n-1], q)) < 1e-8 {
				if pointDistance(pts[n-1], pts[n-2], q) > .0001 {
					return
				}
				pts[n-1] = q
			} else {
				pts = append(pts, q)
			}
		}
		cost := 2.54 * float64(len(pts))
		for i := 1; i < len(pts); i++ {
			p, q := pts[i-1], pts[i]
			if p.X != q.X && p.Y != q.Y {
				return
			}
			cost += p.Distance(q)
			if cost >= best {
				return
			}
			l, r := min(p.X, q.X), max(p.X, q.X)
			t, bottom := min(p.Y, q.Y), max(p.Y, q.Y)
			for _, box := range boxes {
				if l < box.max.X && r > box.min.X && t < box.max.Y && bottom > box.min.Y {
					return
				}
			}
			for _, w := range used {
				if w.net == net || l > max(w.a.X, w.b.X) || r < min(w.a.X, w.b.X) || t > max(w.a.Y, w.b.Y) || bottom < min(w.a.Y, w.b.Y) {
					continue
				}
				if touchesEnd(p, q, w.a, w.b) {
					return
				}
				cost += 12.7
			}
		}
		if cost < best {
			out = pts
			best = cost
		}
	}
	try()
	try(Point{x.X, y.Y})
	try(Point{y.X, x.Y})
	for _, d := range []float64{0, 10.16, -10.16, 12.7, -12.7, 15.24, -15.24} {
		for _, u := range []float64{(x.Y + y.Y) / 2, x.Y, y.Y} {
			v := round(u + d)
			try(Point{x.X, v}, Point{y.X, v})
		}
		for _, u := range []float64{(x.X + y.X) / 2, x.X, y.X} {
			v := round(u + d)
			try(Point{v, x.Y}, Point{v, y.Y})
		}
	}
	return out
}

// A graphical wire only changes how an already declared net is drawn.
func (p *Project) wire(c Command) error {
	a, b := p.Pin(c.From), p.Pin(c.To)
	if c.View != "sch" || a == nil || b == nil || a == b || a.Net == "" || a.Net != b.Net || c.Net != "" && c.Net != a.Net || c.Named && len(c.Points) != 0 {
		return errors.New("graphical wire requires two different terminals of the same net")
	}
	p.Wires = slices.DeleteFunc(p.Wires, func(v Wire) bool {
		if c.On {
			return p.Pin(v.From).Net == a.Net
		}
		return v.From == c.From && v.To == c.To || v.From == c.To && v.To == c.From
	})
	p.Wires = append(p.Wires, Wire{From: c.From, To: c.To, Points: slices.Clone(c.Points), Named: c.Named})
	return nil
}

func (p Project) DiagramCommands(target Project) ([]Command, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if err := target.Validate(); err != nil {
		return nil, err
	}
	if len(Compare(p, target)) != 0 {
		return nil, errors.New("schematic endpoints differ")
	}
	out := []Command{}
	parts := map[string]*Part{}
	for i := range p.Parts {
		parts[p.Parts[i].ID] = &p.Parts[i]
	}
	for _, v := range target.Parts {
		before := parts[v.ID]
		if before == nil {
			return nil, errors.New("schematic symbol missing")
		}
		if before.Sch != v.Sch {
			out = append(out, Command{Op: "move", ID: v.ID, View: "sch", At: v.Sch})
		}
		if before.SchAngle != v.SchAngle {
			out = append(out, Command{Op: "rotate", ID: v.ID, View: "sch", Angle: v.SchAngle})
		}
	}
	seen := map[string]bool{}
	for _, v := range target.Wires {
		id, pin, _ := strings.Cut(v.From, ".")
		net := parts[id].Pin(pin).Net
		out = append(out, Command{Op: "wire", View: "sch", On: !seen[net], Named: v.Named, Net: net, From: v.From, To: v.To, Points: slices.Clone(v.Points)})
		seen[net] = true
	}
	return out, nil
}
