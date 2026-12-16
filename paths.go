package weave

import (
	"errors"
	"math"
	"regexp"
	"strings"
)

var pathToken = regexp.MustCompile(`[MLAHVZmlahvz]|[-+]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?`)

func vectorPath(s string, closed bool) ([]Point, error) {
	var tokens []string
	if len(s) > 512000 {
		return nil, errors.New("path too large")
	}
	last := 0
	bad := errors.New("invalid region or arc path")
	for _, idx := range pathToken.FindAllStringIndex(s, -1) {
		if strings.Trim(s[last:idx[0]], " \n\r\t,") != "" {
			return nil, bad
		}
		last = idx[1]
		tokens = append(tokens, s[idx[0]:idx[1]])
	}
	if strings.TrimSpace(s[last:]) != "" || len(tokens) < 3 {
		return nil, bad
	}
	var pts []Point
	var current Point
	op := ""
	i := 0
	done := false
	for i < len(tokens) {
		if done || len(pts) > 20000 {
			return nil, bad
		}
		if len(tokens[i]) == 1 && strings.Contains("MLAHVZmlahvz", tokens[i]) {
			op = tokens[i]
			i++
		}
		if len(pts) == 0 && op != "M" && op != "m" {
			return nil, bad
		}
		pc := strings.ToUpper(op)
		rel := op != pc
		size := map[string]int{"M": 2, "L": 2, "H": 1, "V": 1, "A": 7, "Z": 0}[pc]
		if i+size > len(tokens) || pc == "" {
			return nil, bad
		}
		var data [7]float64
		for j := 0; j < size; j++ {
			n, e := number(tokens[i])
			if e != nil {
				return nil, bad
			}
			data[j] = n
			i++
		}
		next := Point{data[0], data[1]}
		if rel {
			next = next.Add(current)
		}
		switch pc {
		case "M":
			if len(pts) != 0 {
				return nil, errors.New("compound regions require separate contours")
			}
			if rel {
				op = "l"
			} else {
				op = "L"
			}
		case "L":
		case "H":
			next.Y = current.Y
		case "V":
			next = Point{current.X, data[0]}
			if rel {
				next.Y += current.Y
			}
		case "A":
			rx, ry := math.Abs(data[0]), math.Abs(data[1])
			if rx == 0 || math.Abs(rx-ry) > .00001 || data[3] != 0 && data[3] != 1 || data[4] != 0 && data[4] != 1 {
				return nil, errors.New("unsupported ellipse or invalid arc flags")
			}
			next = Point{data[5], data[6]}
			if rel {
				next = next.Add(current)
			}
			d := current.Distance(next)
			if d < 1e-8 {
				return nil, bad
			}
			radius := math.Max(rx, d*.5)
			height := math.Sqrt(math.Max(0, radius*radius-d*d/4))
			if data[3] == data[4] {
				height = -height
			}
			center := Point{(current.X+next.X)*.5 + (current.Y-next.Y)*height/d, (current.Y+next.Y)*.5 + (next.X-current.X)*height/d}
			start := math.Atan2(current.Y-center.Y, current.X-center.X)
			delta := math.Atan2(next.Y-center.Y, next.X-center.X) - start
			if data[4] == 1 && delta < 0 {
				delta += 2 * math.Pi
			}
			if data[4] == 0 && delta > 0 {
				delta -= 2 * math.Pi
			}
			count := int(math.Ceil(math.Abs(delta) * 18))
			for j := 1; j < count; j++ {
				a := start + delta*float64(j)/float64(count)
				pts = append(pts, Point{center.X + math.Cos(a)*radius, center.Y + math.Sin(a)*radius})
			}
		case "Z":
			done = true
			continue
		default:
			return nil, bad
		}
		current = next
		pts = append(pts, current)
	}
	for i, p := range pts {
		pts[i] = Point{p.X * easyUnit, p.Y * easyUnit}.Round()
	}
	if closed {
		if len(pts) > 1 && pts[0] == pts[len(pts)-1] {
			pts = pts[:len(pts)-1]
		}
		if !done || !validPolygon(pts) {
			return nil, bad
		}
	} else if done || !validatePoints(pts, 2) {
		return nil, bad
	}
	return pts, nil
}
func writePath(pts []Point) string {
	var s strings.Builder
	for i, p := range pts {
		if i == 0 {
			s.WriteString("M ")
		} else {
			s.WriteString(" L ")
		}
		s.WriteString(easy(p.X))
		s.WriteString(" ")
		s.WriteString(easy(p.Y))
	}
	s.WriteString(" Z")
	return s.String()
}
