package weave

import "slices"

// Export each path atomically. A foreign junction or terminal on an edge
// would join distinct nets in the target reader, so retain labels there.
func (p Project) exportWires() ([]diagramLine, int) {
	type terminal struct {
		pos Point
		net string
	}
	pins := map[string]terminal{}
	for _, c := range p.Parts {
		for _, pin := range c.Pins {
			pins[c.ID+"."+pin.Num] = terminal{c.Terminal(pin), pin.Net}
		}
	}
	wires := p.Wires
	if len(wires) == 0 {
		wires = diagramWires(p, p.Nets())
	}
	if len(wires) > 1600 || len(pins) > 2400 {
		return nil, len(wires)
	}
	var lines []diagramLine
	named := 0
	budget := 8000000
	add := func(w Wire) bool {
		if w.Named {
			return false
		}
		a, b := pins[w.From], pins[w.To]
		pts := append([]Point{a.pos}, w.Points...)
		pts = slices.Compact(append(pts, b.pos))
		for i := 1; i < len(pts); i++ {
			u, v := pts[i-1], pts[i]
			budget -= len(pins) + len(lines)
			if budget < 0 {
				return false
			}
			for _, t := range pins {
				if t.net != a.net && pointDistance(t.pos, u, v) < .0001 {
					return false
				}
			}
			for _, s := range lines {
				if s.net != a.net && touchesEnd(u, v, s.a, s.b) {
					return false
				}
			}
		}
		for i := 1; i < len(pts); i++ {
			edge := diagramLine{pts[i-1], pts[i], a.net}
			if !slices.Contains(lines, edge) && !slices.Contains(lines, diagramLine{edge.b, edge.a, a.net}) {
				lines = append(lines, edge)
			}
		}
		return true
	}
	for _, w := range wires {
		if !add(w) {
			named++
		}
	}
	return lines, named
}

func touchesEnd(a, b, c, d Point) bool {
	return pointDistance(a, c, d) < .0001 || pointDistance(b, c, d) < .0001 || pointDistance(c, a, b) < .0001 || pointDistance(d, a, b) < .0001
}
