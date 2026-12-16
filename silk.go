package weave

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// A footprint stores strokes relative to its origin. Board markings use the
// board coordinate system. A bottom-side footprint mirrors its local X axis.
type Mark struct {
	Points []Point `json:"points"`
	Width  float64 `json:"width"`
	Bottom bool    `json:"bottom,omitempty"`
	Text   string  `json:"text,omitempty"`
	Role   string  `json:"role,omitempty"`
	Size   float64 `json:"size,omitempty"`
	Angle  int     `json:"angle,omitempty"`
}

func cloneMarks(a []Mark) []Mark {
	b := slices.Clone(a)
	for i := range b {
		b[i].Points = slices.Clone(b[i].Points)
	}
	return b
}
func validMarks(marks []Mark) bool {
	count := 0
	for _, m := range marks {
		minN := 2
		if m.Text != "" {
			minN = 1
		}
		if !validatePoints(m.Points, minN) || !positive(m.Width) || !textOK(strings.ReplaceAll(m.Text, "\n", " "), 1024) || !textOK(m.Role, 32) || m.Text != "" && !positive(m.Size) {
			return false
		}
		count += len(m.Points)
	}
	return count <= 65000
}
func (k *expr) silkMark(part *Part) (Mark, bool) {
	name := k.get("layer").arg(1)
	if (name != "F.SilkS" && name != "B.SilkS" && name != "F.Silkscreen" && name != "B.Silkscreen") || k.has("hide") {
		return Mark{}, false
	}
	m := Mark{Width: .15, Bottom: strings.HasPrefix(name, "B.")}
	if k.get("stroke").get("width") != nil {
		m.Width = k.get("stroke").get("width").num(1)
	} else if k.get("width") != nil {
		m.Width = k.get("width").num(1)
	}
	if m.Width >= -.000001 && m.Width <= 0 {
		m.Width = .15
	}
	key := strings.TrimPrefix(strings.TrimPrefix(k.arg(0), "fp_"), "gr_")
	a, b := k.get("start").point(), k.get("end").point()
	switch key {
	case "line":
		m.Points = []Point{a, b}
	case "rect":
		m.Points = []Point{a, {b.X, a.Y}, b, {a.X, b.Y}, a}
	case "arc":
		m.Points = arcPoints(a, k.get("mid").point(), b)
	case "circle":
		c := k.get("center").point()
		for i := 0; i <= 360; i += 10 {
			m.Points = append(m.Points, c.Add(b.Sub(c).Rotate(i)))
		}
	case "poly":
		m.Points = k.get("pts").pts()
		if len(m.Points) > 0 {
			m.Points = append(m.Points, m.Points[0])
		}
	case "text", "property":
		m.Text = k.arg(1)
		if k.arg(0) == "property" || k.arg(0) == "fp_text" {
			m.Text = k.arg(2)
			switch strings.ToLower(k.arg(1)) {
			case "reference":
				m.Role = "reference"
			case "value":
				m.Role = "value"
			}
		}
		if m.Text == "" {
			return Mark{}, false
		}
		at := k.get("at")
		m.Points = []Point{at.point()}
		m.Angle = at.rot()
		if part != nil {
			m.Angle -= part.Angle
		}
		font := k.get("effects").get("font")
		m.Size = 1
		if font.get("size") != nil {
			m.Size = font.get("size").num(1)
		}
		if font.get("thickness") != nil {
			m.Width = font.get("thickness").num(1)
		}
	default:
		return Mark{}, false
	}
	if part != nil {
		m.Bottom = m.Bottom != part.Bottom
		if part.Bottom {
			for i := range m.Points {
				m.Points[i].X = -m.Points[i].X
			}
		}
	}
	return m, true
}
func silkLayer(bottom bool) string {
	if bottom {
		return "B.SilkS"
	}
	return "F.SilkS"
}
func writeMarks(out *bytes.Buffer, marks []Mark, part *Part) {
	for _, m := range marks {
		name := "gr"
		angle := m.Angle
		layer := silkLayer(m.Bottom)
		pts := slices.Clone(m.Points)
		if part != nil {
			name = "fp"
			layer = silkLayer(m.Bottom != part.Bottom)
			angle += part.Angle
			if part.Bottom {
				for i := range pts {
					pts[i].X = -pts[i].X
				}
			}
		}
		if m.Text != "" {
			if part != nil && (m.Role == "reference" || m.Role == "value") {
				continue
			}
			tag := ""
			if part != nil {
				tag = "user "
			}
			write(out, " (%s_text %s%q (at %s %d) (layer %q) (effects (font (size %s %s)(thickness %s))))\n", name, tag, m.Text, xy(pts[0]), -angle, layer, fnum(m.Size), fnum(m.Size), fnum(m.Width))
			continue
		}
		for i, b := range pts[1:] {
			if pts[i] != b {
				write(out, " (%s_line (start %s) (end %s) (stroke (width %s)(type default)) (layer %q))\n", name, xy(pts[i]), xy(b), fnum(m.Width), layer)
			}
		}
	}
}
func easyMark(a fields, part *Part) (Mark, bool) {
	m := Mark{Width: .15}
	var layer string
	switch a.at(0) {
	case "TRACK":
		layer = a.at(2)
		m.Width = round(a.n(1) * easyUnit)
		m.Points = easyPts(a.at(4))
	case "TEXT":
		layer = a.at(7)
		m.Width = round(a.n(4) * easyUnit)
		m.Size = round(a.n(9) * easyUnit)
		if a.at(5) != "" {
			m.Angle = int(math.Round(a.n(5)))
		}
		m.Points = []Point{a.pt(2)}
		m.Text = a.at(10)
		if a.at(1) == "P" {
			m.Role = "reference"
		} else if a.at(1) == "N" {
			m.Role = "value"
		}
		if m.Text == "" {
			return Mark{}, false
		}
	case "CIRCLE":
		layer = a.at(5)
		m.Width = round(a.n(4) * easyUnit)
		c := a.pt(1)
		for deg := 0; deg <= 360; deg += 10 {
			m.Points = append(m.Points, c.Add(Point{a.n(3) * easyUnit, 0}.Rotate(deg)))
		}
	default:
		return Mark{}, false
	}
	if layer != "3" && layer != "4" {
		return Mark{}, false
	}
	m.Bottom = layer == "4"
	if part != nil {
		m.Bottom = m.Bottom != part.Bottom
		m.Angle -= part.Angle
		for i, pt := range m.Points {
			m.Points[i] = pt.Sub(part.At).Rotate(-part.Angle)
			if part.Bottom {
				m.Points[i].X = -m.Points[i].X
			}
		}
	}
	return m, true
}
func easySilk(mark Mark, part *Part, id string) (string, error) {
	m := mark
	pts := slices.Clone(m.Points)
	if part != nil {
		m.Bottom = m.Bottom != part.Bottom
		m.Angle += part.Angle
		for i, q := range pts {
			if part.Bottom {
				q.X = -q.X
			}
			pts[i] = part.At.Add(q.Rotate(part.Angle))
		}
	}
	l := "3"
	if m.Bottom {
		l = "4"
	}
	if m.Text != "" {
		if strings.ContainsAny(m.Text, "~`\n\r") || strings.Contains(m.Text, "#@$") {
			return "", fmt.Errorf("unsupported silk delimiter")
		}
		role := "L"
		if m.Role == "reference" {
			role = "P"
		} else if m.Role == "value" {
			role = "N"
		}
		return fmt.Sprintf("TEXT~%s~%s~%s~%s~%s~~%s~~%s~%s~~none~%s~~0~", role, easy(pts[0].X), easy(pts[0].Y), easy(m.Width), strconv.Itoa(m.Angle), l, easy(m.Size), m.Text, id), nil
	}
	return fmt.Sprintf("TRACK~%s~%s~~%s~%s~0", easy(m.Width), l, easyPairs(pts), id), nil
}
