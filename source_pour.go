package weave

import (
	"math"
	"slices"
)

// Poured rings are nanometre deltas in board coordinates. A ring represents
// one connected island. KiCad encodes holes by traversing a cut twice.
func encodeContour(points []Point) []int64 {
	var x, y int64
	data := make([]int64, 0, 2*len(points))
	for _, p := range points {
		a, b := int64(math.Round(p.X*1e6)), int64(math.Round(p.Y*1e6))
		data = append(data, a-x, b-y)
		x, y = a, b
	}
	return data
}
func validContour(values []int64) bool {
	if len(values) < 6 || len(values)%2 != 0 {
		return false
	}
	xy := [2]int64{}
	for i, v := range values {
		if v < -2e11 || v > 2e11 {
			return false
		}
		xy[i%2] += v
		if xy[i%2] < -1e11 || xy[i%2] > 1e11 {
			return false
		}
	}
	return true
}
func decodeContour(values []int64) []Point {
	path := make([]Point, 0, len(values)/2)
	var x, y int64
	for i := 0; i+1 < len(values); i += 2 {
		x += values[i]
		y += values[i+1]
		path = append(path, Point{float64(x) * 1e-6, float64(y) * 1e-6})
	}
	return path
}

func padExtensions(primitives *expr) ([]PadPrimitive, bool) {
	var result []PadPrimitive
	for _, prim := range primitives.all("") {
		if !prim.has("fill") || prim.get("fill").arg(1) != "yes" || prim.get("width") != nil && prim.get("width").num(1) != 0 {
			return nil, false
		}
		switch prim.arg(0) {
		case "gr_circle":
			center := prim.get("center").point()
			radius := center.Distance(prim.get("end").point())
			result = append(result, PadPrimitive{Center: center, Radius: round(radius)})
		case "gr_poly":
			v := prim.get("pts").pts()
			if len(v) != 4 {
				return nil, false
			}
			lo, hi := Bounds(v)
			for i, a := range v {
				b := v[(i+1)%4]
				if a.X != b.X && a.Y != b.Y || a == b || slices.Contains(v[:i], a) {
					return nil, false
				}
			}
			result = append(result, PadPrimitive{Center: Point{(lo.X + hi.X) / 2, (lo.Y + hi.Y) / 2}.Round(), Width: round(hi.X - lo.X), Height: round(hi.Y - lo.Y)})
		default:
			return nil, false
		}
	}
	return result, len(result) > 0 && len(result) <= 32
}

type pourIndex struct {
	points []Point
	bins   [][]int
	lo, hi Point
}

func (p pourIndex) bin(y float64) int {
	step := float64(len(p.bins)) / max(.01, p.hi.Y-p.lo.Y)
	return max(0, min(len(p.bins)-1, int((y-p.lo.Y)*step)))
}
func indexPour(path []Point) *pourIndex {
	lo, hi := Bounds(path)
	item := &pourIndex{path, make([][]int, min(128, 1+len(path)/30)), lo, hi}
	for i, v := range path {
		u := path[(i+1)%len(path)]
		left, right := item.bin(min(v.Y, u.Y)), item.bin(max(v.Y, u.Y))
		for b := left; b <= right; b++ {
			item.bins[b] = append(item.bins[b], i)
		}
	}
	return item
}

// Test whole segments and pad outlines, rather than only pad centres. Thermal
// relief spokes often meet the edge of a pad while its centre is in a hole.
func (p pourIndex) touches(c copper, budget *int) bool {
	x1, x2 := c.minX(), c.maxX()
	y1, y2 := min(c.a.Y, c.b.Y)-c.r, max(c.a.Y, c.b.Y)+c.r
	if rect := c.rect; rect != nil {
		lo, hi := Bounds(rect)
		y1, y2 = lo.Y-c.r, hi.Y+c.r
	}
	if x2 < p.lo.X || x1 > p.hi.X || y2 < p.lo.Y || y1 > p.hi.Y {
		return false
	}
	middle := p.bin(c.a.Y)
	hit := false
	for n, end := p.bin(y1), p.bin(y2); n <= end; n++ {
		*budget -= len(p.bins[n])
		if *budget < 0 {
			return false
		}
		for _, i := range p.bins[n] {
			a, b := p.points[i], p.points[(i+1)%len(p.points)]
			if n == middle && (a.Y > c.a.Y) != (b.Y > c.a.Y) && c.a.X < (b.X-a.X)*(c.a.Y-a.Y)/(b.Y-a.Y)+a.X {
				hit = !hit
			}
			if max(a.X, b.X) < x1 || min(a.X, b.X) > x2 || max(a.Y, b.Y) < y1 || min(a.Y, b.Y) > y2 {
				continue
			}
			if c.space(copper{a: a, b: b, first: c.first, last: c.last}) <= 1e-7 {
				return true
			}
		}
	}
	return hit
}

func (p Project) connectPours(objects []copper, u groups, r *Report) {
	budget := 24000000
	for _, zone := range p.Zones {
		for _, values := range zone.Poured {
			budget -= len(objects) + len(values)
			if budget < 0 {
				r.add("limit", zone.ID, "铺铜检查超出计算上限，结果不完整", "error", zone.Points[0])
				return
			}
			shape := indexPour(decodeContour(values))
			root := -1
			for i, obj := range objects {
				if zone.Layer < obj.first || zone.Layer > obj.last || obj.minX() > shape.hi.X || obj.maxX() < shape.lo.X {
					continue
				}
				touched := shape.touches(obj, &budget)
				if budget < 0 {
					r.add("limit", zone.ID, "铺铜检查超出计算上限，结果不完整", "error", zone.Points[0])
					return
				}
				if !touched {
					continue
				}
				if obj.net != zone.Net {
					r.add("short", obj.id, "与 "+zone.ID+" 铺铜短接", "error", obj.a)
					continue
				}
				if root < 0 {
					root = i
				} else {
					u.join(root, i)
				}
			}
		}
	}
}
