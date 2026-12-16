package weave

import (
	"bytes"
	"errors"
	"math"
	"strings"
)

func symbolPoint(point Point, angle int, mirror string) Point {
	point.Y = -point.Y
	if mirror == "" {
		return point.Round()
	}
	p := point.Rotate(angle)
	if mirror == "x" {
		p.Y = -p.Y
	} else {
		p.X = -p.X
	}
	return p.Rotate(-angle)
}

func glyphMarks(c Part, n *expr, shapes, pins []*expr) ([]Mark, error) {
	mirror := n.get("mirror").arg(1)
	if mirror != "" && mirror != "x" && mirror != "y" {
		return nil, errors.New("invalid schematic mirror")
	}
	var marks []Mark
	local := func(a Point) Point { return symbolPoint(a, c.SchAngle, mirror) }
	for _, v := range shapes {
		m := Mark{Role: "body", Width: .22}
		if w := v.get("stroke").get("width"); w != nil && w.num(1) > 0 {
			m.Width = w.num(1)
		}
		switch v.arg(0) {
		case "polyline":
			m.Points = v.get("pts").pts()
		case "rectangle":
			a, b := v.get("start").point(), v.get("end").point()
			m.Points = []Point{a, {b.X, a.Y}, b, {a.X, b.Y}, a}
		case "arc":
			m.Points = arcPoints(v.get("start").point(), v.get("mid").point(), v.get("end").point())
		case "circle":
			center, radius := v.get("center").point(), v.get("radius").num(1)
			if !positive(radius) {
				return nil, errors.New("invalid symbol radius")
			}
			for i := 0; i <= 360; i += 15 {
				m.Points = append(m.Points, center.Add(Point{radius, 0}.Rotate(i)))
			}
		case "bezier":
			v := v.get("pts").pts()
			if len(v) != 4 {
				return nil, errors.New("unsupported symbol curve")
			}
			for j := 0; j <= 24; j++ {
				t := float64(j) / 24
				u := 1 - t
				var pt Point
				for k, w := range []float64{u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t} {
					pt.X += w * v[k].X
					pt.Y += w * v[k].Y
				}
				m.Points = append(m.Points, pt)
			}
		case "text":
			if v.arg(1) == "" || v.has("hide") {
				continue
			}
			m.Text = v.arg(1)
			m.Points = []Point{v.get("at").point()}
			m.Size = 1.27
			m.Role = "text"
		default:
			continue
		}
		for i, pt := range m.Points {
			m.Points[i] = local(pt)
		}
		marks = append(marks, m)
	}
	if len(marks) == 0 {
		return nil, nil
	}
	for _, pin := range pins {
		if pin.has("hide") {
			continue
		}
		a := pin.get("at").point()
		length := pin.get("length").num(1)
		if !positive(length) {
			continue
		}
		end := a.Add(Point{length, 0}.Rotate(-pin.get("at").rot()))
		marks = append(marks, Mark{Role: "pin", Points: []Point{local(a), local(end)}, Width: .18})
		name := pin.get("name").arg(1)
		if len(pins) > 2 && name != "" && name != "~" && !pin.get("name").has("hide") {
			marks = append(marks, Mark{Role: "pin-name", Points: []Point{local(end)}, Text: name, Size: 1.05, Width: .15})
		}
	}
	for _, prop := range n.all("property") {
		kind := strings.ToLower(prop.arg(1))
		if kind != "reference" && kind != "value" || prop.has("hide") || prop.get("effects").has("hide") || prop.get("at") == nil || prop.arg(2) == "" {
			continue
		}
		at := prop.get("at").point().Sub(c.Sch).Rotate(-c.SchAngle)
		marks = append(marks, Mark{Role: kind, Points: []Point{at}, Text: prop.arg(2), Width: .18, Size: 1.27})
	}
	if !validMarks(marks) {
		return nil, errors.New("invalid symbol drawing")
	}
	return marks, nil
}

func writeGlyph(out *bytes.Buffer, c Part, name string) {
	write(out, " (symbol %q\n", name+"_0_1")
	for _, m := range c.Glyph {
		if m.Role == "pin" || m.Text != "" {
			continue
		}
		write(out, "  (polyline (pts")
		for _, pt := range m.Points {
			write(out, " (xy %s %s)", fnum(pt.X), fnum(-pt.Y))
		}
		write(out, ") (stroke (width %s) (type default)) (fill (type none)))\n", fnum(m.Width))
	}
	write(out, " )\n")
}
func lead(c Part, pin Pin) (int, float64) {
	for _, m := range c.Glyph {
		if m.Role != "pin" || len(m.Points) != 2 || m.Points[0].Distance(pin.Symbol) > .00001 {
			continue
		}
		d := m.Points[1].Sub(m.Points[0])
		angle := int(math.Round(math.Atan2(-d.Y, d.X)*2/math.Pi)) * 90
		return (angle + 360) % 360, math.Hypot(d.X, d.Y)
	}
	return 0, 0
}
