package weave

import (
	"errors"
	"math"
	"slices"
	"sort"
)

// Connect only vertices lying on a source stroke. A plain crossing does not
// introduce a vertex unless a pin, junction or segment endpoint is present.
func (g graph) paths(pts []Point, u groups) ([][]int, error) {
	adjacent := make([][]int, len(pts))
	count := 0
	for _, stroke := range g.wires {
		var row []int
		for i, pt := range pts {
			if pointDistance(pt, stroke.a, stroke.b) < .00001 {
				row = append(row, i)
			}
		}
		if len(row) < 2 {
			continue
		}
		sort.Slice(row, func(i, j int) bool {
			a, b := pts[row[i]], pts[row[j]]
			if a.X == b.X {
				return a.Y < b.Y
			}
			return a.X < b.X
		})
		count += len(row)
		if count > 200000 {
			return nil, errors.New("schematic wire complexity limit")
		}
		for i := 1; i < len(row); i++ {
			a, b := row[i-1], row[i]
			u.join(a, b)
			adjacent[a] = append(adjacent[a], b)
			adjacent[b] = append(adjacent[b], a)
		}
	}
	return adjacent, nil
}

// A multi-source traversal retains bends and junctions without producing an
// all-pairs path for a large rail. Disconnected strokes with the same label
// remain separate on the page.
func traceWires(p *Project, ids map[Point]int, points []Point, adj [][]int) error {
	type pin struct{ ref, net string }
	var terms []pin
	owners := make([]int, len(points))
	previous := make([]int, len(points))
	for i := range owners {
		owners[i] = -1
		previous[i] = -1
	}
	var queue []int
	p.Wires = []Wire{}
	byRef := map[string]int{}
	var joined groups
	total := 0
	connect := func(a, b int, pts []Point, named bool) {
		if joined.find(a) == joined.find(b) || terms[a].net != terms[b].net {
			return
		}
		joined.join(a, b)
		wire := Wire{From: terms[a].ref, To: terms[b].ref, Named: named}
		for i := 1; i+1 < len(pts); i++ {
			if math.Abs(cross(pts[i-1], pts[i], pts[i+1])) > 1e-8 {
				wire.Points = append(wire.Points, pts[i])
			}
		}
		total += len(wire.Points)
		p.Wires = append(p.Wires, wire)
	}
	for _, c := range p.Parts {
		for _, v := range c.Pins {
			if v.Net == "" || v.NC {
				continue
			}
			ref := c.ID + "." + v.Num
			if _, ok := byRef[ref]; ok {
				continue
			}
			i := len(terms)
			byRef[ref] = i
			terms = append(terms, pin{ref, v.Net})
			joined = append(joined, i)
			point := ids[c.Terminal(v).Round()]
			if prior := owners[point]; prior >= 0 {
				connect(prior, i, nil, false)
				continue
			}
			owners[point] = i
			queue = append(queue, point)
		}
	}
	walk := func(i int) []Point {
		var path []Point
		for ; i >= 0; i = previous[i] {
			path = append(path, points[i])
		}
		return path
	}
	traversed := 0
	for pos := 0; pos < len(queue); pos++ {
		v := queue[pos]
		for _, w := range adj[v] {
			if owners[w] < 0 {
				owners[w] = owners[v]
				previous[w] = v
				queue = append(queue, w)
				continue
			}
			a, b := owners[v], owners[w]
			if joined.find(a) == joined.find(b) {
				continue
			}
			route := walk(v)
			slices.Reverse(route)
			route = append(route, walk(w)...)
			traversed += len(route)
			if traversed > 500000 || total > 100000 {
				return errors.New("schematic route limit")
			}
			connect(a, b, route, false)
		}
	}
	first := map[string]int{}
	for i, t := range terms {
		if a, ok := first[t.net]; ok {
			connect(a, i, nil, true)
		} else {
			first[t.net] = i
		}
	}
	return nil
}
