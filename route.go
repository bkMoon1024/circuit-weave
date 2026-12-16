package weave

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

func rebuild(p *Project, vertical bool) {
	cols := max(2, int(math.Ceil(math.Sqrt(float64(len(p.Parts))*1.4))))
	for i := range p.Parts {
		part := &p.Parts[i]
		if part.Locked {
			continue
		}
		x, y := i%cols, i/cols
		if vertical {
			x, y = y, x
		}
		part.Sch = Point{20.32 + float64(x)*35.56, 20.32 + float64(y)*33.02}.Round()
		part.SchAngle = 0
	}
	p.Wires = nil
	nets := p.Nets()
	for _, net := range keys(nets) {
		refs := nets[net]
		for i := 1; i < len(refs); i++ {
			p.Wires = append(p.Wires, Wire{From: refs[i-1], To: refs[i]})
		}
	}
}
func layout(p *Project, alternate bool) error {
	lo, hi := Bounds(p.Outline)
	cols := max(1, int(math.Ceil(math.Sqrt(float64(len(p.Parts))*(hi.X-lo.X)/(hi.Y-lo.Y)))))
	rows := (len(p.Parts) + cols - 1) / cols
	for i := range p.Parts {
		part := &p.Parts[i]
		if part.Locked || p.Layers[part.Side(len(p.Layers))].Locked {
			continue
		}
		col, row := i%cols, i/cols
		if (row%2 == 1) != alternate {
			col = cols - 1 - col
		}
		pt := Point{lo.X + (hi.X-lo.X)*(float64(col)+.5)/float64(cols), lo.Y + (hi.Y-lo.Y)*(float64(row)+.5)/float64(rows)}
		if !p.contains(pt) {
			return fmt.Errorf("no legal placement for %s", part.ID)
		}
		part.At = pt.Round()
	}
	return nil
}
func keys[T any](m map[string]T) []string {
	o := make([]string, 0, len(m))
	for k := range m {
		o = append(o, k)
	}
	slices.Sort(o)
	return o
}

type terminal struct {
	pos     Point
	side    int
	through bool
}

func (p Project) term(ref string) terminal {
	id, num, _ := strings.Cut(ref, ".")
	part := p.Part(id)
	pad := part.Pin(num)
	return terminal{part.Pad(*pad), part.Side(len(p.Layers)), pad.Hole > 0}
}

type gridNode struct{ x, y int }
type entry struct {
	cell        gridNode
	cost, prior float64
}
type queue []entry

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	if q[i].prior == q[j].prior {
		return q[i].cost > q[j].cost
	}
	return q[i].prior < q[j].prior
}
func (q queue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(v any)   { *q = append(*q, v.(entry)) }
func (q *queue) Pop() any     { a := *q; v := a[len(a)-1]; *q = a[:len(a)-1]; return v }
func simplify(path []Point) []Point {
	out := []Point{}
	for _, pt := range path {
		n := len(out)
		if n > 0 && pt == out[n-1] {
			continue
		}
		if n > 1 && math.Abs(cross(out[n-2], out[n-1], pt)) < 1e-8 {
			out[n-1] = pt
		} else {
			out = append(out, pt)
		}
	}
	return out
}
func routePath(p Project, objects []copper, net string, a, b Point, layer int, budget *int) []Point {
	if p.Layers[layer].Locked {
		return nil
	}
	keep := make([]copper, 0, len(objects))
	for _, d := range objects {
		if d.net != net && layer >= d.first && layer <= d.last {
			keep = append(keep, d)
		}
	}
	clear := func(x, y Point) bool {
		*budget -= 1 + len(keep)/8
		if *budget < 0 {
			return false
		}
		c := copper{net: net, a: x, b: y, r: p.Rules.Width / 2, first: layer, last: layer}
		if !p.freeEdge(c) {
			return false
		}
		for _, d := range keep {
			if d.minX() > c.maxX()+p.Rules.Clearance || d.maxX() < c.minX()-p.Rules.Clearance {
				continue
			}
			if c.space(d) < p.Rules.Clearance-1e-7 {
				return false
			}
		}
		return true
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	diag := min(math.Abs(dx), math.Abs(dy))
	offset := Point{math.Copysign(diag, dx), math.Copysign(diag, dy)}
	for _, corner := range []Point{a.Add(offset), b.Sub(offset), {a.X, b.Y}, {b.X, a.Y}} {
		if clear(a, corner) && clear(corner, b) {
			return simplify([]Point{a, corner, b})
		}
	}
	if !clear(a, a) || !clear(b, b) {
		return nil
	}
	step := math.Max(.5, math.Min(1, p.Rules.Width+p.Rules.Clearance))
	pos := func(n gridNode) Point { return Point{a.X + step*float64(n.x), a.Y + step*float64(n.y)}.Round() }
	start := gridNode{}
	q := queue{{start, 0, a.Distance(b)}}
	prev := map[gridNode]gridNode{}
	cost := map[gridNode]float64{start: 0}
	dirs := []gridNode{{1, 0}, {0, 1}, {-1, 0}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	for len(q) > 0 && len(cost) < 18000 && *budget > 0 {
		c := heap.Pop(&q).(entry)
		if c.cost > cost[c.cell] {
			continue
		}
		pt := pos(c.cell)
		if pt.Distance(b) < step*1.5 && clear(pt, b) {
			path := []Point{b}
			n := c.cell
			for n != start {
				path = append(path, pos(n))
				n = prev[n]
			}
			path = append(path, a)
			slices.Reverse(path)
			return simplify(path)
		}
		for _, d := range dirs {
			n := gridNode{c.cell.x + d.x, c.cell.y + d.y}
			pt2 := pos(n)
			g := c.cost + pt.Distance(pt2)
			if pr, ok := prev[c.cell]; ok && (c.cell.x-pr.x != d.x || c.cell.y-pr.y != d.y) {
				g += .35
			}
			if v, ok := cost[n]; ok && v <= g {
				continue
			}
			if !clear(pt, pt2) {
				continue
			}
			prev[n] = c.cell
			cost[n] = g
			heap.Push(&q, entry{n, g, g + pt2.Distance(b)*1.08})
		}
	}
	return nil
}
func route(p *Project, target string, prefer int) error {
	if prefer < 0 || prefer >= len(p.Layers) {
		return errors.New("invalid preferred layer")
	}
	if len(p.Parts) > 500 || len(p.Outline) > 2000 || len(p.Tracks) > 4000 {
		return errors.New("routing limit exceeded")
	}
	nets := p.Nets()
	type pair struct {
		net    string
		a, b   terminal
		length float64
	}
	pairs := []pair{}
	for _, net := range keys(nets) {
		if target != "" && net != target {
			continue
		}
		refs := nets[net]
		terms := []terminal{}
		for _, ref := range refs {
			terms = append(terms, p.physicalTerms(ref)...)
		}
		if len(terms) < 2 {
			continue
		}
		if len(terms) > 512 {
			return errors.New("net too large for interactive router")
		}
		dist := make([]float64, len(terms))
		nearest := make([]int, len(terms))
		for i := range dist {
			dist[i] = math.Inf(1)
		}
		cur := 0
		for k := 1; k < len(terms); k++ {
			dist[cur] = -1
			best := -1
			for i, t := range terms {
				if dist[i] < 0 {
					continue
				}
				if d := terms[cur].pos.Distance(t.pos); d < dist[i] {
					dist[i] = d
					nearest[i] = cur
				}
				if best < 0 || dist[i] < dist[best] {
					best = i
				}
			}
			pairs = append(pairs, pair{net, terms[nearest[best]], terms[best], dist[best]})
			cur = best
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].length < pairs[j].length })
	budget := 2000000
	for _, item := range pairs {
		a, b := item.a, item.b
		if a.pos == b.pos && (a.through || b.through || a.side == b.side) {
			continue
		}
		objects := p.copper()
		ok := false
		for j := range p.Layers {
			layer := (prefer + j) % len(p.Layers)
			if !a.through && a.side != layer || !b.through && b.side != layer {
				continue
			}
			pts := routePath(*p, objects, item.net, a.pos, b.pos, layer, &budget)
			if len(pts) < 2 {
				continue
			}
			p.Tracks = append(p.Tracks, Track{p.NextID("T"), item.net, layer, p.Rules.Width, pts, false})
			ok = true
			break
		}
		if !ok {
			ok = bridge(p, objects, item.net, a, b, &budget)
		}
		if !ok {
			return fmt.Errorf("no legal route for %s", item.net)
		}
	}
	return nil
}
func bridge(p *Project, objects []copper, net string, a, b terminal, budget *int) bool {
	if p.layerLocked(0, len(p.Layers)-1) || *budget <= 0 {
		return false
	}
	l, r := a.side, b.side
	if l == r {
		if b.through {
			r = len(p.Layers) - 1 - l
		} else if a.through {
			l = len(p.Layers) - 1 - r
		} else {
			return false
		}
	}
	for _, off := range []float64{0, 2, -2, 4, -4, 7, -7, 10, -10} {
		at := Point{(a.pos.X + b.pos.X) / 2, (a.pos.Y+b.pos.Y)/2 + off}.Round()
		via := copper{net: net, a: at, b: at, r: .5, first: 0, last: len(p.Layers) - 1}
		if !p.freeEdge(via) {
			continue
		}
		free := true
		for _, d := range objects {
			if via.space(d) < p.Rules.Clearance {
				free = false
				break
			}
		}
		if !free {
			continue
		}
		left := routePath(*p, objects, net, a.pos, at, l, budget)
		if len(left) < 2 {
			continue
		}
		right := routePath(*p, objects, net, at, b.pos, r, budget)
		if len(right) < 2 {
			continue
		}
		p.Vias = append(p.Vias, Via{p.NextID("VIA"), net, at, 0, len(p.Layers) - 1, 1, .4, false})
		p.Tracks = append(p.Tracks, Track{p.NextID("T"), net, l, p.Rules.Width, left, false})
		p.Tracks = append(p.Tracks, Track{p.NextID("T"), net, r, p.Rules.Width, right, false})
		return true
	}
	return false
}
