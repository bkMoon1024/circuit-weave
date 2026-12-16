package weave

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type Group struct {
	Role  string   `json:"role"`
	Parts []string `json:"parts"`
}
type Reconstruction struct {
	Project Project  `json:"project"`
	Groups  []Group  `json:"groups"`
	Unknown []string `json:"unknown"`
	Ready   bool     `json:"ready"`
}
type Candidate struct {
	Project Project `json:"project"`
	Report  Report  `json:"report"`
	Trials  int     `json:"trials"`
	Goal    string  `json:"goal"`
}

func category(c Part) int {
	switch c.Kind {
	case "source", "ground", "sine", "clock":
		return 0
	case "switch", "pot", "header":
		return 1
	case "resistor", "inductor", "capacitor":
		return 2
	case "npn", "timer", "and", "or", "xor", "not", "opamp", "buffer", "buffer16", "nand", "nor", "xnor", "mux", "dff", "tff":
		return 3
	case "led", "diode", "pin":
		return 4
	default:
		return 5
	}
}
func assignGroups(p Project) []Group {
	roles := []string{"供电与参考", "输入与接口", "无源网络", "控制与驱动", "输出与观测", "待识别器件"}
	out := []Group{}
	for i, name := range roles {
		g := Group{Role: name}
		for _, part := range p.Parts {
			if category(part) == i {
				g.Parts = append(g.Parts, part.ID)
			}
		}
		if len(g.Parts) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Reconstruct preserves pin membership and reports all unresolved data.
func Reconstruct(source Project, bom []BOMItem) (Reconstruction, error) {
	if e := source.Validate(); e != nil {
		return Reconstruction{}, e
	}
	nets := source.Nets()
	if len(nets) == 0 {
		return Reconstruction{}, errors.New("没有可用于重建的电气网络")
	}
	p := source.Clone()
	groups := assignGroups(p)
	result := Reconstruction{Groups: groups, Unknown: []string{}}
	if len(bom) > 0 {
		result.Unknown = MatchBOM(p, bom)
	}
	for i := range p.Parts {
		c := &p.Parts[i]
		if c.Kind == "custom" || c.Footprint == "" || c.Model == "" {
			result.Unknown = append(result.Unknown, c.ID+" 型号或封装映射待确认")
		}
		for _, pin := range c.Pins {
			if !pin.NC && pin.Net == "" {
				result.Unknown = append(result.Unknown, c.ID+"."+pin.Num+" 未确认接线")
			}
		}
	}
	if len(p.Tracks) > 0 {
		r := Check(p)
		for _, i := range r.Issues {
			if i.Code == "short" || i.Code == "unrouted" || i.Code == "zone" {
				result.Unknown = append(result.Unknown, i.Object+" "+i.Message)
			}
		}
	}
	col := 0
	for _, g := range groups {
		row := 0
		for _, id := range g.Parts {
			c := p.Part(id)
			if !c.Locked {
				if row >= 6 {
					col++
					row = 0
				}
				c.Sch = Point{25.4 + float64(col)*38.1, 25.4 + float64(row)*30.48}.Round()
				c.SchAngle = 0
				if c.Kind == "source" {
					c.SchAngle = 180
				}
			}
			row++
		}
		col++
	}
	p.Wires = diagramWires(p, nets)
	if diff := Compare(source, p); len(diff) > 0 {
		return Reconstruction{}, errors.New("重建改变了网络端点")
	}
	result.Project = p
	result.Ready = len(result.Unknown) == 0
	return result, p.Validate()
}

func padBounds(c Part) (Point, Point) {
	pts := []Point{c.At}
	for _, pin := range c.Pads() {
		center := c.Pad(pin)
		r := max(pin.Width, pin.Height) / 2
		pts = append(pts, Point{center.X - r, center.Y - r}, Point{center.X + r, center.Y + r})
	}
	return Bounds(pts)
}
func placementOK(p Project, c Part, placed []Part) bool {
	if !p.contains(c.At) {
		return false
	}
	for _, pin := range c.Pads() {
		q := c.Pad(pin)
		i := c.Side(len(p.Layers))
		j := i
		if pin.Hole > 0 {
			i = 0
			j = len(p.Layers) - 1
		}
		if !p.freeEdge(copper{a: q, b: q, r: max(pin.Width, pin.Height) / 2, first: i, last: j}) {
			return false
		}
	}
	a, b := padBounds(c)
	for _, o := range placed {
		if o.Bottom != c.Bottom {
			continue
		}
		lo, hi := padBounds(o)
		space := max(.6, p.Rules.Clearance)
		if b.X+space > lo.X && hi.X+space > a.X && b.Y+space > lo.Y && hi.Y+space > a.Y {
			return false
		}
	}
	return true
}
func layoutScore(p Project) float64 {
	var total float64
	for _, name := range keys(p.Nets()) {
		var points []Point
		for _, c := range p.Parts {
			for _, pin := range c.Pads() {
				if pin.Net == name {
					points = append(points, c.Pad(pin))
				}
			}
		}
		lo, hi := Bounds(points)
		total += hi.X - lo.X + hi.Y - lo.Y
	}
	return total
}
func refine(p *Project, alt bool) bool {
	fixed := []Part{}
	moving := []int{}
	for i, c := range p.Parts {
		if c.Locked || p.Layers[c.Side(len(p.Layers))].Locked {
			if !placementOK(*p, c, fixed) {
				return false
			}
			fixed = append(fixed, c)
		} else {
			moving = append(moving, i)
		}
	}
	lo, hi := Bounds(p.Outline)
	for _, i := range moving {
		c := p.Parts[i]
		if !placementOK(*p, c, fixed) {
			found := false
			for r := 1; r < 26 && !found; r++ {
				for j := 0; j < 12; j++ {
					x := 2 * math.Pi * float64(j) / 12
					candidate := p.Parts[i].At.Add(Point{math.Cos(x) * float64(r) * (hi.X - lo.X) / 42, math.Sin(x) * float64(r) * (hi.Y - lo.Y) / 42})
					c.At = candidate
					if placementOK(*p, c, fixed) {
						found = true
						break
					}
				}
			}
			if !found {
				return false
			}
			p.Parts[i] = c
		}
		fixed = append(fixed, c)
	}
	if len(p.Parts) > 40 {
		return true
	}
	best := layoutScore(*p)
	for iter := range 2 {
		if (iter == 0) == alt {
			slices.Reverse(moving)
		}
		for _, i := range moving {
			before := p.Parts[i]
			chosen := before
			others := append(slices.Clone(p.Parts[:i]), p.Parts[i+1:]...)
			for _, offset := range []Point{{-2, 0}, {2, 0}, {0, -2}, {0, 2}, {0, 0}} {
				p.Parts[i] = before
				p.Parts[i].At = before.At.Add(offset)
				if offset == (Point{}) {
					p.Parts[i].Angle = (before.Angle + 90) % 360
				}
				if !placementOK(*p, p.Parts[i], others) {
					continue
				}
				if v := layoutScore(*p); v < best-.0001 {
					best = v
					chosen = p.Parts[i]
				}
			}
			p.Parts[i] = chosen
		}
	}
	return true
}

// Optimize compares legal complete routes from several placements. Variants
// share the same constraints but weight length and via count differently.
func Optimize(source Project, alternate bool) (Candidate, error) {
	if e := source.Validate(); e != nil {
		return Candidate{}, e
	}
	if len(source.Parts) < 2 || len(source.Nets()) == 0 {
		return Candidate{}, errors.New("缺少可布线的连接")
	}
	if len(source.Parts) > 80 || len(source.Nets()) > 128 || len(source.copper()) > 1600 || len(source.Outline) > 500 || len(source.Zones) > 64 || len(source.Cutouts) > 40 {
		return Candidate{}, errors.New("请分模块优化较大的设计")
	}
	var fixed []Part
	for _, c := range source.Parts {
		if c.Locked || source.Layers[c.Side(len(source.Layers))].Locked {
			if !placementOK(source, c, fixed) {
				return Candidate{}, fmt.Errorf("固定器件 %s 超出板框或与已锁定的封装冲突", c.ID)
			}
			fixed = append(fixed, c)
		}
	}
	best := Candidate{Goal: "较短走线"}
	if alternate {
		best.Goal = "较少过孔"
	}
	score := math.Inf(1)
	maxTrials := 4
	if len(source.Parts) > 20 {
		maxTrials = 2
	}
	for i := 0; i < maxTrials; i++ {
		p := source.Clone()
		if i > 0 {
			if e := layout(&p, alternate != (i%2 == 0)); e != nil {
				continue
			}
			if i == 3 {
				for j := range p.Parts {
					c := &p.Parts[j]
					if !c.Locked && !p.Layers[c.Side(len(p.Layers))].Locked {
						c.Angle = (c.Angle + 90) % 360
					}
				}
			}
		}
		if !refine(&p, alternate) {
			continue
		}
		layer := 0
		if alternate {
			layer = len(p.Layers) - 1
		}
		best.Trials++
		p, e := Apply(p, Command{Op: "route", Layer: layer})
		if e != nil || len(Compare(source, p)) > 0 {
			continue
		}
		report := Check(p)
		if report.Errors > 0 {
			continue
		}
		cost := report.Length + float64(report.Vias)*.25
		if alternate {
			cost = report.Length + float64(report.Vias)*1000000
		}
		if cost < score {
			score = cost
			best.Project = p
			best.Report = report
		}
	}
	if math.IsInf(score, 1) {
		return Candidate{}, errors.New("没有通过检查的候选解，已保留原工程")
	}
	return best, nil
}
