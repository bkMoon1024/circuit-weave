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
	if len(r.Issues) < 256 {
		r.Issues = append(r.Issues, Issue{code, id, msg, sev, pt})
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
}

func (c copper) minX() float64 { return min(c.a.X, c.b.X) - c.r }
func (c copper) maxX() float64 { return max(c.a.X, c.b.X) + c.r }
func (c copper) space(d copper) float64 {
	if c.first > d.last || c.last < d.first {
		return math.Inf(1)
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
			out = append(out, copper{part.ID + "." + pin.Num, pin.Net, a, a, max(pin.Width, pin.Height) / 2, start, end, true})
		}
	}
	for _, f := range p.Fills {
		out = append(out, f.lines()...)
	}
	for _, v := range p.Vias {
		out = append(out, copper{v.ID, v.Net, v.At, v.At, v.Width / 2, v.Start, v.End, false})
	}
	for _, t := range p.Tracks {
		for i := 1; i < len(t.Points); i++ {
			out = append(out, copper{t.ID, t.Net, t.Points[i-1], t.Points[i], t.Width / 2, t.Layer, t.Layer, false})
		}
	}
	return out
}
func (p Project) freeEdge(c copper) bool {
	if !p.contains(c.a) || !p.contains(c.b) || edgeDistance(c.a, c.b, p.Outline) < p.Rules.Edge+c.r-1e-7 {
		return false
	}
	for _, cut := range p.Cutouts {
		if edgeDistance(c.a, c.b, cut) < p.Rules.Edge+c.r-1e-7 {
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
		if !zone.Keepout && !p.filled(zone.ID) {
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
	pairs := 0
	for i, c := range objects {
		if !p.filled(c.id) {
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
			if d.net == c.net && c.net != "" {
				if gap <= 1e-7 {
					u.join(i, j)
				}
				continue
			}
			if gap >= p.Rules.Clearance-1e-7 {
				continue
			}
			if gap <= 0 {
				r.add("short", c.id, "与 "+d.id+" 铜箔短接", "error", c.a)
			} else {
				r.add("clearance", c.id, fmt.Sprintf("与 %s 间距 %.3f mm", d.id, gap), "error", c.a)
			}
		}
	}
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
