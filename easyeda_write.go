package weave

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func easy(v float64) string { return strconv.FormatFloat(v/easyUnit, 'f', 8, 64) }
func easyPairs(pts []Point) string {
	a := []string{}
	for _, pt := range pts {
		a = append(a, easy(pt.X), easy(pt.Y))
	}
	return strings.Join(a, " ")
}
func writeEasy(p Project, board bool, lines []diagramLine) ([]byte, error) {
	bad := func(s string) bool {
		return strings.ContainsAny(s, "~`\n\r") || strings.Contains(s, "^^") || strings.Contains(s, "#@$")
	}
	typ, canvas := "1", "CA~1000~1000~#FFFFFF~yes~#CCCCCC~5~1000~1000~line~5~pixel~5~0~0"
	if board {
		typ = "3"
		canvas = "CA~1000~1000~#000000~yes~#FFFFFF~10~1000~1000~line~0.5~mm~1~45~~0.5~0~0~0~none"
	}
	head := map[string]any{"docType": typ, "editorVersion": "6.5.46", "newgId": true, "title": p.Title, "x": 0, "y": 0, "c_para": map[string]string{}}
	doc := map[string]any{"head": head, "canvas": canvas}
	if len(p.Notes) > 0 {
		head["cwNotices"] = p.Notes
	}
	shapes := []string{}
	counter := 0
	id := func() string { counter++; return fmt.Sprintf("gge%d", counter) }
	for _, part := range p.Parts {
		if bad(part.ID + part.Label + part.Footprint + part.Kind) {
			return nil, errors.New("unsupported EasyEDA attribute delimiter")
		}
		at, rot, side := part.Sch, part.SchAngle, ""
		if board {
			at = part.At
			rot = part.Angle
			side = "1"
			if part.Bottom {
				side = "2"
			}
		}
		x, y := easy(at.X), easy(at.Y)
		attrs := "package`" + part.Footprint + "`CWKind`" + part.Kind + "`Prefix`" + part.ID + "`Value`" + part.Label + "`CWPorts`" + part.portString()
		sub := []string{fmt.Sprintf("LIB~%s~%s~%s~%d~~%s~%s~~~0~", x, y, attrs, rot, id(), side)}
		if board {
			for _, m := range part.Silk {
				rec, e := easySilk(m, &part, id())
				if e != nil {
					return nil, e
				}
				sub = append(sub, rec)
			}
		}
		for i, v := range []string{part.Label, part.ID} {
			if board && len(part.Silk) > 0 {
				continue
			}
			key := []string{"N", "P"}[i]
			ty := easy(at.Y - 3 - float64(i)*2)
			if board {
				sub = append(sub, fmt.Sprintf("TEXT~%s~%s~%s~0.5~0~~3~~3~%s~~none~%s~~0~", key, x, ty, v, id()))
			} else {
				sub = append(sub, fmt.Sprintf("T~%s~%s~%s~0~#005577~Arial~~~~~comment~%s~1~start~%s~0~", key, x, ty, v, id()))
			}
		}
		if !board {
			a, b := at.Add(Point{-4, -2.54}), at.Add(Point{4, 2.54})
			sub = append(sub, fmt.Sprintf("PL~%s~#245766~1~0~none~%s~0", easyPairs([]Point{a, {b.X, a.Y}, b, {a.X, b.Y}, a}), id()))
		}
		pins := part.Pins
		if board {
			pins = part.Pads()
		}
		for _, pin := range pins {
			if bad(pin.Net + pin.Num + pin.Name) {
				return nil, errors.New("unsupported EasyEDA pin delimiter")
			}
			if board {
				if pin.Slot > 0 || pin.Mechanical {
					return nil, errors.New("长圆孔及非金属化孔需先在源工具复核")
				}
				pt := part.Pad(pin)
				l := side
				if pin.Hole > 0 {
					l = "11"
				}
				shp := "ELLIPSE"
				if pin.Shape == "rect" {
					shp = "RECT"
				} else if pin.Shape == "oval" {
					shp = "OVAL"
				}
				sub = append(sub, fmt.Sprintf("PAD~%s~%s~%s~%s~%s~%s~%s~%s~%s~~%d~%s~0~~Y~0~~~%s,%s", shp, easy(pt.X), easy(pt.Y), easy(pin.Width), easy(pin.Height), l, pin.Net, pin.Num, easy(pin.Hole/2), rot+pin.Angle, id(), easy(pt.X), easy(pt.Y)))
			} else {
				pt := part.Terminal(pin)
				u, v := easy(pt.X), easy(pt.Y)
				end := at
				angle := 0
				if pt.X > at.X {
					end.X += 4
				} else if pt.X < at.X {
					end.X -= 4
					angle = 180
				} else if pt.Y > at.Y {
					end.Y += 2.54
					angle = 270
				} else {
					end.Y -= 2.54
					angle = 90
				}
				sub = append(sub, fmt.Sprintf("P~show~0~%s~%s~%s~%d~%s~0^^%s~%s^^M %s %s L %s %s~#800^^0~%s~%s~0~%s~end~~~#800^^1~%s~%s~0~%s~start~~~#800^^0~%s~%s^^0~", pin.Num, u, v, angle, id(), u, v, u, v, easy(end.X), easy(end.Y), u, v, pin.Name, u, v, pin.Num, u, v))
				if pin.Net != "" {
					shapes = append(shapes, fmt.Sprintf("N~%s~%s~0~#007777~%s~%s~start~%s~%s~Arial~8pt~0", u, v, pin.Net, id(), u, v))
				}
				if pin.NC {
					shapes = append(shapes, fmt.Sprintf("O~%s~%s~%s~#33cc33~0", u, v, id()))
				}
			}
		}
		shapes = append(shapes, strings.Join(sub, "#@$"))
	}
	if board {
		for _, m := range p.Silk {
			rec, e := easySilk(m, nil, id())
			if e != nil {
				return nil, e
			}
			shapes = append(shapes, rec)
		}
		for i, z := range p.Zones {
			if z.Keepout || bad(z.Net) || !validPolygon(z.Points) {
				return nil, errors.New("嘉立创标准版导出不支持此禁布区或复合轮廓")
			}
			shapes = append(shapes, fmt.Sprintf("COPPERAREA~%s~%d~%s~%s~%s~solid~%s~spoke~none~~0~~%d~1~1~1~yes~0", easy(p.Rules.Width), easyLayer(z.Layer, len(p.Layers)), z.Net, writePath(z.Points), easy(p.Rules.Clearance), id(), i+1))
		}
		layers := []string{"1~TopLayer~#FF0000~true~true~true~", "2~BottomLayer~#0000FF~true~false~true~", "3~TopSilkLayer~#FFCC00~true~false~true~", "4~BottomSilkLayer~#66CC33~true~false~true~", "10~BoardOutLine~#FF00FF~true~false~true~", "11~Multi-Layer~#999999~true~false~true~"}
		for i := 1; i < len(p.Layers)-1; i++ {
			layers = append(layers, fmt.Sprintf("%d~Inner%d~%s~true~false~true~", easyLayer(i, len(p.Layers)), i, p.Layers[i].Color))
		}
		doc["layers"] = layers
		for _, pts := range append([][]Point{p.Outline}, p.Cutouts...) {
			q := append([]Point{}, pts...)
			if q[0] != q[len(q)-1] {
				q = append(q, q[0])
			}
			shapes = append(shapes, fmt.Sprintf("TRACK~0.4~10~~%s~%s~0", easyPairs(q), id()))
		}
		for _, t := range p.Tracks {
			if bad(t.Net) {
				return nil, errors.New("invalid track label")
			}
			shapes = append(shapes, fmt.Sprintf("TRACK~%s~%d~%s~%s~%s~0", easy(t.Width), easyLayer(t.Layer, len(p.Layers)), t.Net, easyPairs(t.Points), id()))
		}
		for _, v := range p.Vias {
			if v.Start != 0 || v.End != len(p.Layers)-1 || bad(v.Net) {
				return nil, errors.New("无法无损导出此过孔的网络或层对")
			}
			shapes = append(shapes, fmt.Sprintf("VIA~%s~%s~%s~%s~%s~%s~0", easy(v.At.X), easy(v.At.Y), easy(v.Width), v.Net, easy(v.Hole/2), id()))
		}
	}
	for _, l := range lines {
		shapes = append(shapes, fmt.Sprintf("W~%s~#008800~1~0~none~%s~0", easyPairs([]Point{l.a, l.b}), id()))
	}
	doc["shape"] = shapes
	return json.MarshalIndent(doc, "", "  ")
}
