package weave

import (
	"errors"
	"slices"
	"strings"
)

func (p Project) placeFromSheet(part *Part, at Point, sheet string) error {
	if !at.valid() || !textOK(sheet, 256) {
		return errors.New("原理图坐标或图页名称无效")
	}
	if p.Layers[part.Side(len(p.Layers))].Locked {
		return errors.New("目标铜层已锁定")
	}
	part.Sch = at.Round()
	part.Sheet = sheet
	lo, hi := Bounds(p.Outline)
	for _, n := range []int{4, 9, 18} {
		for row := range n {
			for col := range n {
				part.At = Point{lo.X + (float64(col)+.5)*(hi.X-lo.X)/float64(n), lo.Y + (float64(row)+.5)*(hi.Y-lo.Y)/float64(n)}.Round()
				if placementOK(p, *part, p.Parts) {
					return nil
				}
			}
		}
	}
	return errors.New("板内没有合适的封装位置，请先调整板框或已有布局")
}

func (p *Project) moveTerminals(before, after Part) {
	positions := func(ref string) (Point, Point, bool) {
		id, num, _ := strings.Cut(ref, ".")
		if id != after.ID {
			return Point{}, Point{}, false
		}
		pin := after.Pin(num)
		return before.Terminal(*pin), after.Terminal(*pin), true
	}
	elbow := func(old, now, next Point) Point {
		if old.X == next.X {
			return Point{now.X, next.Y}
		}
		if old.Y == next.Y {
			return Point{next.X, now.Y}
		}
		return next
	}
	for i := range p.Wires {
		w := &p.Wires[i]
		pts := w.Points
		if len(pts) == 0 {
			continue
		}
		if old, now, ok := positions(w.From); ok {
			pts = slices.Insert(pts, 0, elbow(old, now, pts[0]))
		}
		if old, now, ok := positions(w.To); ok {
			pts = append(pts, elbow(old, now, pts[len(pts)-1]))
		}
		w.Points = slices.Compact(pts)
	}
}
