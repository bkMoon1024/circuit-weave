package weave

import (
	"math"
	"slices"
	"sort"
)

func normalizeZero(data []byte) []byte {
	inString := false
	end := 0
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if inString && ch == '\\' && i+1 < len(data) {
			data[end] = ch
			end++
			i++
			data[end] = data[i]
			end++
			continue
		}
		if ch == '"' {
			inString = !inString
		}
		if !inString && ch == '-' && i+2 < len(data) && data[i+1] == '0' && slices.Contains([]byte{',', '}', ']'}, data[i+2]) {
			continue
		}
		data[end] = ch
		end++
	}
	return data[:end]
}
func validPolygon(poly []Point) bool {
	if !validatePoints(poly, 3) || len(poly) > 4096 {
		return false
	}
	bounds := make([]int, len(poly))
	area := 0.
	for i, b := range poly {
		a, c := poly[(i+len(poly)-1)%len(poly)], poly[(i+1)%len(poly)]
		if a.Distance(b) < 1e-6 {
			return false
		}
		if math.Abs(cross(a, b, c)) < 1e-12 && (a.X-b.X)*(c.X-b.X)+(a.Y-b.Y)*(c.Y-b.Y) > 0 {
			return false
		}
		bounds[i] = i
		area += a.X*b.Y - b.X*a.Y
	}
	if math.Abs(area) < 1e-9 {
		return false
	}
	left := func(i int) float64 { return min(poly[i].X, poly[(i+1)%len(poly)].X) }
	sort.Slice(bounds, func(i, j int) bool { return left(bounds[i]) < left(bounds[j]) })
	for k, i := range bounds {
		a, b := poly[i], poly[(i+1)%len(poly)]
		for _, j := range bounds[k+1:] {
			if left(j) > max(a.X, b.X) {
				break
			}
			if (j+1)%len(poly) == i || (i+1)%len(poly) == j {
				continue
			}
			c, d := poly[j], poly[(j+1)%len(poly)]
			if max(c.Y, d.Y) < min(a.Y, b.Y) || min(c.Y, d.Y) > max(a.Y, b.Y) {
				continue
			}
			if distance(a, b, c, d) < 1e-7 {
				return false
			}
		}
	}
	return true
}
func polysTouch(a, b []Point) bool {
	alo, ahi := Bounds(a)
	blo, bhi := Bounds(b)
	if alo.X > bhi.X || alo.Y > bhi.Y || ahi.X < blo.X || ahi.Y < blo.Y {
		return false
	}
	for i, pt := range a {
		if edgeDistance(pt, a[(i+1)%len(a)], b) < 1e-7 {
			return true
		}
	}
	return false
}
