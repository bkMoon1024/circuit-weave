package weave

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type Span struct {
	X1 float64 `json:"x1"`
	X2 float64 `json:"x2"`
	Y  float64 `json:"y"`
}
type Fill struct {
	Zone  string  `json:"zone"`
	Layer int     `json:"layer"`
	Net   string  `json:"net"`
	Width float64 `json:"width"`
	Spans []Span  `json:"spans"`
}

func (p Project) filled(id string) bool {
	return slices.ContainsFunc(p.Fills, func(f Fill) bool { return f.Zone == id && len(f.Spans) > 0 })
}
func (f Fill) lines() []copper {
	lines := make([]copper, 0, len(f.Spans))
	for _, s := range f.Spans {
		lines = append(lines, copper{id: f.Zone, net: f.Net, a: Point{s.X1, s.Y}, b: Point{s.X2, s.Y}, r: f.Width * .5, first: f.Layer, last: f.Layer})
	}
	return lines
}
func (p Project) validateFills() error {
	zones := map[string]Zone{}
	for _, z := range p.Zones {
		if !z.Keepout {
			zones[z.ID] = z
		}
	}
	n := 0
	for _, f := range p.Fills {
		z, ok := zones[f.Zone]
		if !ok || z.Net != f.Net || z.Layer != f.Layer || !positive(f.Width) || len(f.Spans) == 0 {
			return errors.New("invalid poured region")
		}
		delete(zones, f.Zone)
		n += len(f.Spans)
		if n > 24000 {
			return errors.New("excessive fill spans")
		}
		for _, s := range f.Spans {
			if s.X1 > s.X2 || !(Point{s.X1, s.Y}).valid() || !(Point{s.X2, s.Y}).valid() {
				return errors.New("invalid poured geometry")
			}
		}
	}
	return nil
}
func (p *Project) clearFills() {
	p.Fills = nil
	for i := range p.Zones {
		p.Zones[i].Poured = nil
	}
}
func (p *Project) refill() error {
	p.clearFills()
	existing := p.copper()
	var work float64
	for _, z := range p.Zones {
		if z.Keepout {
			continue
		}
		if p.Layers[z.Layer].Locked {
			return errors.New("铜层已锁定，不能重新铺铜")
		}
		if z.Net == "" || len(p.Nets()[z.Net]) == 0 {
			return fmt.Errorf("%s 缺少网络，无法铺铜", z.ID)
		}
		if !validPolygon(z.Points) {
			return errors.New("铜区轮廓无法计算")
		}
		first, last := Bounds(z.Points)
		pitch := math.Max(.1, p.Rules.Width*.8)
		radius := p.Rules.Width * .5
		width, height := last.X-first.X, last.Y-first.Y
		operations := (math.Ceil(width/pitch) + 1) * (math.Ceil(height/pitch) + 1)
		boundaries := len(z.Points) + len(p.Outline)
		for _, cut := range p.Cutouts {
			boundaries += len(cut)
		}
		for _, k := range p.Zones {
			if k.Keepout {
				boundaries += len(k.Points)
			}
		}
		work += operations * float64(boundaries+len(existing))
		if operations > 1200000 || work > 65000000 {
			return errors.New("铺铜超出交互计算范围，请缩小区域或提高最小线宽")
		}
		f := Fill{Zone: z.ID, Layer: z.Layer, Net: z.Net, Width: p.Rules.Width}
		available := func(a, b Point) bool {
			if !inside(b, z.Points) || edgeDistance(a, b, z.Points) < radius-1e-7 {
				return false
			}
			wire := copper{net: z.Net, a: a, b: b, r: radius, first: z.Layer, last: z.Layer}
			if !p.freeEdge(wire) {
				return false
			}
			for _, o := range existing {
				if z.Net == o.net || o.first > z.Layer || o.last < z.Layer {
					continue
				}
				if o.minX() > wire.maxX()+p.Rules.Clearance || o.maxX() < wire.minX()-p.Rules.Clearance {
					continue
				}
				if wire.space(o) < p.Rules.Clearance-1e-7 {
					return false
				}
			}
			return true
		}
		for row := 0; row <= int(height/pitch); row++ {
			y := round(first.Y + radius + pitch*float64(row))
			var start, previous Point
			active := false
			flush := func() {
				if active && previous.X > start.X {
					f.Spans = append(f.Spans, Span{start.X, previous.X, y})
				}
				active = false
			}
			for col := 0; col <= int(width/pitch); col++ {
				v := Point{round(first.X + radius + pitch*float64(col)), y}
				if active && available(previous, v) {
					previous = v
					continue
				}
				flush()
				if available(v, v) {
					active = true
					start = v
					previous = v
				}
			}
			flush()
		}
		if len(f.Spans) == 0 {
			return fmt.Errorf("%s 没有满足间距要求的可用铜面", z.ID)
		}
		p.Fills = append(p.Fills, f)
		existing = append(existing, f.lines()...)
	}
	if len(p.Fills) == 0 {
		return errors.New("没有可填充的铜区")
	}
	return p.validateFills()
}
