package weave

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

type Issue struct {
	Code     string `json:"code"`
	Object   string `json:"object"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
	At       Point  `json:"at"`
}
type Report struct {
	Issues   []Issue `json:"issues"`
	Errors   int     `json:"errors"`
	Unrouted int     `json:"unrouted"`
	Length   float64 `json:"length"`
	Vias     int     `json:"vias"`
	Nets     int     `json:"nets"`
}

func (r *Report) add(code, id, msg, sev string, pt Point) {
	if sev == "error" {
		r.Errors++
	}
	issue := Issue{code, id, msg, sev, pt}
	if len(r.Issues) < 256 {
		r.Issues = append(r.Issues, issue)
	} else if sev == "error" && r.Errors <= 256 {
		for i := len(r.Issues) - 1; i >= 0; i-- {
			if r.Issues[i].Severity != "error" {
				r.Issues[i] = issue
				break
			}
		}
	}
}
func canonical(p Project) map[string]string {
	out := map[string]string{}
	for _, refs := range p.Nets() {
		partition := strings.Join(refs, " ")
		for _, ref := range refs {
			out[ref] = partition
		}
	}
	for _, part := range p.Parts {
		for _, pin := range part.Pins {
			ref := part.ID + "." + pin.Num
			if pin.Mechanical && pin.Net == "" {
				continue
			}
			if pin.Net == "" {
				out[ref] = "open"
				if pin.NC {
					out[ref] = "nc"
				}
			}
		}
	}
	return out
}

// Compare compares endpoint partitions independently of labels and routing.
func Compare(want, got Project) []string {
	a, b := canonical(want), canonical(got)
	out := []string{}
	for k, v := range a {
		if b[k] != v {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}
func pointDistance(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	if dx == 0 && dy == 0 {
		return p.Distance(a)
	}
	t := min(1., max(0., ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy)
}
func cross(a, b, c Point) float64 { return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X) }
func distance(a, b, c, d Point) float64 {
	if cross(a, b, c)*cross(a, b, d) < 0 && cross(c, d, a)*cross(c, d, b) < 0 {
		return 0
	}
	return min(pointDistance(a, c, d), pointDistance(b, c, d), pointDistance(c, a, b), pointDistance(d, a, b))
}
func inside(pt Point, poly []Point) bool {
	ok := false
	for i, b := range poly {
		a := poly[(i+len(poly)-1)%len(poly)]
		if (a.Y > pt.Y) != (b.Y > pt.Y) && pt.X < (b.X-a.X)*(pt.Y-a.Y)/(b.Y-a.Y)+a.X {
			ok = !ok
		}
	}
	return ok
}
func edgeDistance(a, b Point, poly []Point) float64 {
	v := math.Inf(1)
	for i, pt := range poly {
		v = min(v, distance(a, b, pt, poly[(i+1)%len(poly)]))
	}
	return v
}
func (p Project) contains(pt Point) bool {
	if !inside(pt, p.Outline) {
		return false
	}
	for _, hole := range p.Cutouts {
		if inside(pt, hole) {
			return false
		}
	}
	return true
}

type copper struct {
	id, net     string
	a, b        Point
	r           float64
	first, last int
	terminal    bool
	rect        []Point
	cast        bool
	extra       bool
}

func (c copper) minX() float64 {
	if v := c.rect; v != nil {
		lo, _ := Bounds(v)
		return lo.X - c.r
	}
	return min(c.a.X, c.b.X) - c.r
}
func (c copper) maxX() float64 {
	if v := c.rect; v != nil {
		_, hi := Bounds(v)
		return hi.X + c.r
	}
	return max(c.a.X, c.b.X) + c.r
}
func (c copper) space(d copper) float64 {
	if c.first > d.last || c.last < d.first {
		return math.Inf(1)
	}
	if c.rect != nil && d.rect != nil {
		if inside(c.rect[0], d.rect[:]) || inside(d.rect[0], c.rect[:]) {
			return -c.r - d.r
		}
		separation := math.Inf(1)
		for i, a := range c.rect {
			separation = min(separation, edgeDistance(a, c.rect[(i+1)%len(c.rect)], d.rect[:]))
		}
		return separation - c.r - d.r
	}
	if d.rect != nil {
		c, d = d, c
	}
	if c.rect != nil {
		if inside(d.a, c.rect[:]) || inside(d.b, c.rect[:]) {
			return -c.r - d.r
		}
		return edgeDistance(d.a, d.b, c.rect[:]) - c.r - d.r
	}
	return distance(c.a, c.b, d.a, d.b) - c.r - d.r
}
func (p Project) copper() []copper {
	out := []copper{}
	n := len(p.Layers)
	for _, part := range p.Parts {
		for _, pin := range part.Pads() {
			a := part.Pad(pin)
			start, end := part.Side(n), part.Side(n)
			if pin.Hole > 0 {
				start = 0
				end = n - 1
			}
			out = append(out, padCopper(part, pin, a, start, end))
			for _, v := range pin.Extensions {
				extra := pin
				extra.Width, extra.Height = v.Width, v.Height
				extra.RadiusRatio = 0
				if v.Radius > 0 {
					extra.Shape = "circle"
					extra.Width = 2 * v.Radius
					extra.Height = extra.Width
				}
				pos := a.Add(v.Center.Rotate(part.Angle + pin.Angle))
				feature := padCopper(part, extra, pos, start, end)
				feature.terminal = false
				feature.extra = true
				out = append(out, feature)
			}
		}
	}
	for _, f := range p.Fills {
		out = append(out, f.lines()...)
	}
	for _, v := range p.Vias {
		out = append(out, copper{id: v.ID, net: v.Net, a: v.At, b: v.At, r: v.Width / 2, first: v.Start, last: v.End})
	}
	for _, t := range p.Tracks {
		for i := 1; i < len(t.Points); i++ {
			out = append(out, copper{id: t.ID, net: t.Net, a: t.Points[i-1], b: t.Points[i], r: t.Width / 2, first: t.Layer, last: t.Layer})
		}
	}
	return out
}
func padCopper(part Part, pin Pin, center Point, first, last int) copper {
	c := copper{id: part.ID + "." + pin.Num, net: pin.Net, a: center, b: center, r: max(pin.Width, pin.Height) / 2, first: first, last: last, terminal: true, cast: pin.Castellated}
	angle := part.Angle + pin.Angle
	center = center.Add(pin.CopperOffset.Rotate(angle))
	c.a, c.b = center, center
	if pin.Chamfer != 0 {
		dx, dy := pin.Width/2, pin.Height/2
		corner := pin.ChamferRatio * min(pin.Width, pin.Height)
		radius := pin.RadiusRatio * min(pin.Width, pin.Height)
		c.r = 0
		for i, v := range []Point{{-dx, -dy}, {dx, -dy}, {dx, dy}, {-dx, dy}} {
			add := func(q Point) { c.rect = append(c.rect, center.Add(q.Rotate(angle))) }
			if pin.Chamfer&(1<<i) != 0 {
				add(v.Add(Point{0, corner}.Rotate(i * 90)))
				add(v.Add(Point{corner, 0}.Rotate(i * 90)))
			} else if radius > 0 {
				for a := 0; a <= 90; a += 15 {
					add(v.Add(Point{radius, radius}.Rotate(i * 90)).Add(Point{-radius, 0}.Rotate(i*90 + a)))
				}
			} else {
				add(v)
			}
		}
		return c
	}
	switch pin.Shape {
	case "rect", "roundrect":
		c.r = pin.RadiusRatio * min(pin.Width, pin.Height)
		x, y := pin.Width/2-c.r, pin.Height/2-c.r
		if x > 0 && y > 0 {
			corners := [4]Point{{-x, -y}, {x, -y}, {x, y}, {-x, y}}
			for i, v := range corners {
				corners[i] = center.Add(v.Rotate(angle))
			}
			c.rect = corners[:]
		} else {
			delta := Point{x, y}.Rotate(angle)
			c.a, c.b = center.Add(delta), center.Sub(delta)
		}
	case "oval":
		c.r = min(pin.Width, pin.Height) / 2
		delta := Point{pin.Width/2 - c.r, pin.Height/2 - c.r}.Rotate(angle)
		c.a, c.b = center.Add(delta), center.Sub(delta)
	}
	return c
}
func (p Project) freeEdge(c copper) bool {
	if c.cast && !inside(c.a, p.Outline) && edgeDistance(c.a, c.a, p.Outline) > 1e-6 {
		return false
	}
	if c.rect != nil {
		for i, v := range c.rect {
			edge := c
			edge.rect = nil
			edge.a, edge.b = v, c.rect[(i+1)%len(c.rect)]
			if !c.cast && !p.freeEdge(edge) || c.cast && !p.freeInternalEdge(edge) {
				return false
			}
		}
		for _, cut := range p.Cutouts {
			if inside(cut[0], c.rect[:]) {
				return false
			}
		}
		for _, z := range p.Zones {
			if z.Keepout && c.first <= z.Layer && z.Layer <= c.last && inside(z.Points[0], c.rect[:]) {
				return false
			}
		}
		return true
	}
	if !c.cast && (!p.contains(c.a) || !p.contains(c.b) || edgeDistance(c.a, c.b, p.Outline) < p.Rules.Edge+c.r-1e-7) {
		return false
	}
	return p.freeInternalEdge(c)
}
func (p Project) freeInternalEdge(c copper) bool {
	for _, cut := range p.Cutouts {
		if inside(c.a, cut) || inside(c.b, cut) || edgeDistance(c.a, c.b, cut) < p.Rules.Edge+c.r-1e-7 {
			return false
		}
	}
	for _, z := range p.Zones {
		if z.Keepout && c.first <= z.Layer && z.Layer <= c.last && (inside(c.a, z.Points) || inside(c.b, z.Points) || edgeDistance(c.a, c.b, z.Points) < c.r) {
			return false
		}
	}
	return true
}

type groups []int

func (u groups) find(i int) int {
	for u[i] != i {
		u[i] = u[u[i]]
		i = u[i]
	}
	return i
}
func (u groups) join(a, b int) {
	a = u.find(a)
	b = u.find(b)
	if a != b {
		u[a] = b
	}
}
func Check(p Project) Report {
	r := Report{Issues: []Issue{}, Vias: len(p.Vias)}
	if e := p.Validate(); e != nil {
		r.add("invalid", "", e.Error(), "error", Point{})
		return r
	}
	nets := p.Nets()
	r.Nets = len(nets)
	for _, part := range p.Parts {
		if !p.contains(part.At) {
			r.add("outline", part.ID, "器件中心超出板框", "error", part.At)
		}
		if family, ok := FamilyOf(part.Kind); !ok || family.Behavior != part.Model || len(family.Pins) != len(part.Pins) {
			r.add("model", part.ID, "缺少可验证的行为模型", "warning", part.At)
		}
		for _, pin := range part.Pins {
			if pin.NC {
				continue
			}
			if pin.Net == "" {
				r.add("open", part.ID+"."+pin.Num, "引脚未连接", "error", part.Pad(pin))
			} else if len(nets[pin.Net]) == 1 {
				r.add("single", part.ID+"."+pin.Num, "网络 "+pin.Net+" 仅含一个端点", "warning", part.Pad(pin))
			}
			if pin.Hole > 0 && pin.Hole < p.Rules.Drill {
				r.add("drill", part.ID, "焊盘孔径过小", "error", part.Pad(pin))
			}
		}
	}
	for _, via := range p.Vias {
		if via.Hole < p.Rules.Drill {
			r.add("drill", via.ID, "过孔孔径过小", "error", via.At)
		}
	}
	for _, zone := range p.Zones {
		if !zone.Keepout && len(zone.Poured) == 0 && !p.filled(zone.ID) {
			r.add("zone", zone.ID, "区域边界已保留，整面铜连接需在源工具复核", "warning", zone.Points[0])
		}
	}
	for _, t := range p.Tracks {
		if t.Width < p.Rules.Width-1e-7 {
			r.add("width", t.ID, "线宽小于规则", "error", t.Points[0])
		}
	}
	objects := p.copper()
	sort.SliceStable(objects, func(i, j int) bool { return objects[i].minX() < objects[j].minX() })
	u := make(groups, len(objects))
	for i := range u {
		u[i] = i
	}
	type conflict struct {
		a, b copper
		gap  float64
	}
	conflicts := []conflict{}
	byPair := map[[2]string]int{}
	pairs := 0
	for i, c := range objects {
		if !c.terminal && !c.extra && !p.filled(c.id) {
			r.Length += c.a.Distance(c.b)
		}
		if !p.freeEdge(c) {
			r.add("edge", c.id, "铜箔越界或侵入禁布区", "error", c.a)
		}
		if c.net != "" && len(nets[c.net]) == 0 {
			r.add("orphan", c.id, "此段铜箔没有对应引脚", "warning", c.a)
		}
		for j := i + 1; j < len(objects); j++ {
			d := objects[j]
			if d.minX() > c.maxX()+p.Rules.Clearance {
				break
			}
			pairs++
			if pairs > 5000000 {
				r.add("limit", "", "几何检查超过计算上限，结果不完整", "error", Point{})
				return r
			}
			gap := c.space(d)
			if d.net == c.net && (c.net != "" || c.id == d.id) {
				if gap <= 1e-7 {
					u.join(i, j)
				}
				continue
			}
			if gap >= p.Rules.Clearance-1e-7 {
				continue
			}
			key := [2]string{min(c.id, d.id), max(c.id, d.id)}
			if k, ok := byPair[key]; ok {
				if gap < conflicts[k].gap {
					conflicts[k] = conflict{c, d, gap}
				}
				continue
			}
			if len(conflicts) >= 10000 {
				r.add("limit", "", "冲突对象过多，结果不完整", "error", Point{})
				return r
			}
			byPair[key] = len(conflicts)
			conflicts = append(conflicts, conflict{c, d, gap})
		}
	}
	for _, v := range conflicts {
		if v.gap <= 1e-8 {
			r.add("short", v.a.id, "与 "+v.b.id+" 铜箔短接", "error", v.a.a)
		} else {
			r.add("clearance", v.a.id, fmt.Sprintf("与 %s 间距 %.3f mm", v.b.id, v.gap), "error", v.a.a)
		}
	}
	p.connectPours(objects, u, &r)
	r.Length = round(r.Length)
	roots := map[string]map[int]bool{}
	for i, c := range objects {
		if !c.terminal || c.net == "" {
			continue
		}
		if roots[c.net] == nil {
			roots[c.net] = map[int]bool{}
		}
		root := u.find(i)
		if !roots[c.net][root] && len(roots[c.net]) > 0 {
			r.Unrouted++
			r.add("unrouted", c.id, "网络 "+c.net+" 尚未布通", "error", c.a)
		}
		roots[c.net][root] = true
	}
	return r
}
