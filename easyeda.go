package weave

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const easyUnit = .254

type fields []string

func (a fields) at(i int) string {
	if i < 0 || i >= len(a) {
		return ""
	}
	return a[i]
}
func (a fields) n(i int) float64 {
	v, e := number(a.at(i))
	if e != nil {
		return math.NaN()
	}
	return v
}
func (a fields) pt(i int) Point { return Point{a.n(i) * easyUnit, a.n(i+1) * easyUnit}.Round() }
func easyPts(s string) []Point {
	a := fields(strings.Fields(strings.ReplaceAll(s, ",", " ")))
	var pts []Point
	for i := 0; i < len(a); i += 2 {
		pts = append(pts, a.pt(i))
	}
	return pts
}
func easyLayer(i, n int) int {
	if i == 0 {
		return 1
	}
	if i == n-1 {
		return 2
	}
	return 20 + i
}
func layerIndex(s string, n int) int {
	v, e := strconv.Atoi(s)
	if e != nil {
		return -1
	}
	if v == 1 {
		return 0
	}
	if v == 2 {
		return n - 1
	}
	if v >= 21 && v-20 < n-1 {
		return v - 20
	}
	return -1
}

type easySource struct {
	Head struct {
		Type    any      `json:"docType"`
		Version string   `json:"editorVersion"`
		Title   string   `json:"title"`
		Notices []string `json:"cwNotices"`
	} `json:"head"`
	Type   any      `json:"docType"`
	Shape  []string `json:"shape"`
	Layers []string `json:"layers"`
	Sheets []struct {
		Data json.RawMessage `json:"dataStr"`
	} `json:"schematics"`
}

func (d *Document) easy(b []byte) error {
	var j easySource
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	typ := fmt.Sprint(j.Head.Type)
	if j.Head.Type == nil {
		typ = fmt.Sprint(j.Type)
	}
	if typ == "5" {
		if len(j.Sheets) == 0 || len(j.Sheets) > 64 {
			return errors.New("invalid sheet list")
		}
		d.Format = "easyeda_sch"
		for k, sheet := range j.Sheets {
			data := sheet.Data
			if len(data) > 0 && data[0] == '"' {
				var s string
				if e := json.Unmarshal(data, &s); e != nil {
					return e
				}
				data = []byte(s)
			}
			var one easySource
			if e := json.Unmarshal(data, &one); e != nil || fmt.Sprint(one.Head.Type) != "1" {
				return errors.New("unsupported drawing in sheet list")
			}
			sub := Document{Project: New(d.Project.Title)}
			if e := sub.readEasy(one, false); e != nil {
				return e
			}
			for _, part := range sub.Project.Parts {
				part.Sheet = strconv.Itoa(k + 1)
				part.Sch.Y += float64(k) * 220
				d.Project.Parts = append(d.Project.Parts, part)
			}
			for _, wire := range sub.Project.Wires {
				for j := range wire.Points {
					wire.Points[j].Y += float64(k) * 220
				}
				d.Project.Wires = append(d.Project.Wires, wire)
			}
			for _, w := range sub.Warnings {
				d.warn(w)
			}
		}
		d.warn("多页图纸已展开，同名跨页网络需复核")
		placeMissing(&d.Project)
		return nil
	}
	if typ != "1" && typ != "3" && typ != "2" && typ != "4" {
		return errors.New("unsupported EasyEDA Standard document type")
	}
	isBoard := typ == "3" || typ == "4"
	if typ == "2" || typ == "4" {
		j.Shape = []string{"LIB~0~0~~0~~gge0~1#@$" + strings.Join(j.Shape, "#@$")}
		d.warn("库文件作为单器件导入，需检查原点")
	}
	return d.readEasy(j, isBoard)
}
func (d *Document) readEasy(j easySource, board bool) error {
	p := &d.Project
	p.Notes = append(p.Notes, j.Head.Notices...)
	if j.Head.Title != "" {
		p.Title = j.Head.Title
	}
	d.Format = "easyeda_sch"
	if board {
		d.Format = "easyeda_pcb"
		n := 2
		for _, l := range j.Layers {
			a := fields(strings.Split(l, "~"))
			id, e := strconv.Atoi(a.at(0))
			if e == nil && id >= 21 && id <= 50 && a.at(5) != "false" {
				n = max(n, id-18)
			}
		}
		for _, s := range j.Shape {
			if strings.HasPrefix(s, "TRACK~") || strings.HasPrefix(s, "COPPERAREA~") || strings.HasPrefix(s, "ARC~") || strings.HasPrefix(s, "SOLIDREGION~") {
				a := fields(strings.Split(s, "~"))
				index := 2
				if a.at(0) == "SOLIDREGION" {
					index = 1
				}
				id, _ := strconv.Atoi(a.at(index))
				if id >= 21 && id <= 50 {
					n = max(n, id-18)
				}
			}
		}
		p.Layers = DefaultLayers(n)
	}
	var g graph
	var edges []edge
	var polys [][]Point
	for _, raw := range j.Shape {
		a := fields(strings.Split(raw, "~"))
		cmd := a.at(0)
		if cmd == "LIB" {
			c, e := d.easyPart(raw, board)
			if e != nil {
				return e
			}
			p.Parts = append(p.Parts, c)
			continue
		}
		if board {
			if m, ok := easyMark(a, nil); ok {
				p.Silk = append(p.Silk, m)
				continue
			}
			switch cmd {
			case "TRACK":
				pts := easyPts(a.at(4))
				if !validatePoints(pts, 2) {
					return errors.New("invalid track points")
				}
				if a.at(2) == "10" {
					for i := 1; i < len(pts); i++ {
						edges = append(edges, edge{pts[i-1], pts[i]})
					}
					continue
				}
				l := layerIndex(a.at(2), len(p.Layers))
				if l < 0 {
					d.warn("非铜层绘图未导入")
					continue
				}
				p.Tracks = append(p.Tracks, Track{"T" + strconv.Itoa(len(p.Tracks)+1), a.at(3), l, round(a.n(1) * easyUnit), pts, a.at(6) == "1"})
			case "VIA":
				p.Vias = append(p.Vias, Via{"VIA" + strconv.Itoa(len(p.Vias)+1), a.at(4), a.pt(1), 0, len(p.Layers) - 1, round(a.n(3) * easyUnit), round(a.n(5) * 2 * easyUnit), a.at(7) == "1"})
			case "RECT":
				if a.at(5) == "10" {
					pt := a.pt(1)
					polys = append(polys, Rect(pt.X, pt.Y, a.n(3)*easyUnit, a.n(4)*easyUnit))
				} else {
					d.warn("矩形图元未参与电气检查")
				}
			case "HOLE":
				c := a.pt(1)
				r := a.n(3) * easyUnit
				var poly []Point
				for i := 0; i < 360; i += 10 {
					poly = append(poly, c.Add(Point{r, 0}.Rotate(i)))
				}
				polys = append(polys, poly)
			case "PAD":
				c, e := d.easyPart("LIB~"+a.at(2)+"~"+a.at(3)+"~~0~~gge0~1#@$"+raw, true)
				if e != nil {
					return e
				}
				p.Parts = append(p.Parts, c)
			case "ARC":
				pts, e := vectorPath(a.at(4), false)
				if e != nil {
					return e
				}
				width := round(a.n(1) * easyUnit)
				switch a.at(2) {
				case "10":
					for j := 1; j < len(pts); j++ {
						edges = append(edges, edge{pts[j-1], pts[j]})
					}
				case "3", "4":
					p.Silk = append(p.Silk, Mark{Points: pts, Width: width, Bottom: a.at(2) == "4"})
				default:
					index := layerIndex(a.at(2), len(p.Layers))
					if index < 0 {
						d.warn("非铜层弧线已略过")
						continue
					}
					p.Tracks = append(p.Tracks, Track{p.NextID("T"), a.at(3), index, width, pts, a.at(7) == "1"})
				}
				d.warn("弧线已离散化")
			case "COPPERAREA", "SOLIDREGION":
				i := 2
				if cmd == "SOLIDREGION" {
					i = 1
				}
				pts, e := vectorPath(a.at(i+2), true)
				if e != nil {
					return e
				}
				if a.at(i) == "10" || cmd == "SOLIDREGION" && a.at(4) == "npth" {
					polys = append(polys, pts)
					continue
				}
				l := layerIndex(a.at(i), len(p.Layers))
				if l < 0 {
					d.warn("非铜层实心区域未导入")
					continue
				}
				if cmd == "SOLIDREGION" && a.at(4) != "solid" {
					return errors.New("不支持的实心区域类型")
				}
				p.Zones = append(p.Zones, Zone{ID: p.NextID("Z"), Net: a.at(i + 1), Layer: l, Points: pts})
				d.warn("已保存铜区轮廓，填充和热焊盘需在源工具重算")
			default:
				d.warn("未导入 PCB 图元 " + cmd)
			}
		} else {
			switch cmd {
			case "N":
				g.labels = append(g.labels, labelAt{a.pt(1), a.at(5)})
			case "F":
				parts := fields(strings.Split(raw, "^^"))
				name := strings.Split(parts.at(2), "~")[0]
				if name != "" {
					g.labels = append(g.labels, labelAt{a.pt(2), name})
				}
			case "W":
				pts := easyPts(a.at(1))
				if !validatePoints(pts, 2) {
					return errors.New("invalid wire")
				}
				for i := 1; i < len(pts); i++ {
					g.wires = append(g.wires, edge{pts[i-1], pts[i]})
				}
			case "J":
				g.junctions = append(g.junctions, a.pt(1))
			case "O":
				g.nc = append(g.nc, a.pt(1))
			case "B", "BE":
				return errors.New("bus mapping required")
			default:
				d.warn("未导入原理图图元 " + cmd)
			}
		}
	}
	if board {
		if len(edges) > 6000 {
			return errors.New("complex outline")
		}
		a, e := joinEdges(edges)
		if e != nil {
			return e
		}
		polys = append(polys, a...)
		if len(polys) == 0 {
			fitOutline(p)
			d.warn("缺少板框，已生成参考板框")
		} else {
			setOutline(p, polys)
		}
		rebuild(p, false)
		d.warn("PCB 已按网络重建符号，需复核引脚与设计规则")
	} else {
		placeMissing(p)
		if e := g.link(p); e != nil {
			return e
		}
		d.warn("仅还原原理图连接，需确定实际封装与布局")
	}
	return nil
}
func (d *Document) easyPart(raw string, board bool) (Part, error) {
	parts := strings.Split(raw, "#@$")
	a := fields(strings.Split(parts[0], "~"))
	at := a.pt(1)
	rot := 0
	if a.at(4) != "" {
		angle, e := number(a.at(4))
		if e != nil {
			return Part{}, e
		}
		rot = int(math.Round(angle)) % 360
	}
	attrs := map[string]string{}
	params := strings.Split(a.at(3), "`")
	for i := 0; i+1 < len(params); i += 2 {
		attrs[params[i]] = params[i+1]
	}
	id, label := attrs["Prefix"], attrs["Value"]
	var pins []Pin
	for _, s := range parts[1:] {
		t := fields(strings.Split(s, "~"))
		switch t.at(0) {
		case "T", "TEXT":
			value := t.at(12)
			if t.at(0) == "TEXT" {
				value = t.at(10)
			}
			if t.at(1) == "P" {
				id = value
			} else if t.at(1) == "N" {
				label = value
			}
		case "PAD":
			shape := "circle"
			if t.at(1) == "RECT" {
				shape = "rect"
			} else if t.at(1) == "OVAL" {
				shape = "oval"
			} else if t.at(1) != "ELLIPSE" {
				d.warn("异形焊盘使用外接尺寸显示")
			}
			pos := t.pt(2).Sub(at).Rotate(-rot)
			if a.at(7) == "2" {
				pos.X = -pos.X
			}
			pin := Pin{Num: t.at(8), Net: t.at(7), Offset: pos, Width: round(t.n(4) * easyUnit), Height: round(t.n(5) * easyUnit), Shape: shape}
			if t.at(11) != "" {
				pin.Angle = (int(math.Round(t.n(11))) - rot) % 360
			}
			if t.at(9) != "" {
				pin.Hole = round(t.n(9) * 2 * easyUnit)
			}
			pins = append(pins, pin)
		case "P":
			chunks := fields(strings.Split(s, "^^"))
			name := fields(strings.Split(chunks.at(3), "~")).at(4)
			num := fields(strings.Split(chunks.at(4), "~")).at(4)
			if num == "" {
				num = t.at(3)
			}
			pins = append(pins, Pin{Num: num, Name: name, Symbol: t.pt(4).Sub(at).Rotate(-rot)})
		}
	}
	if id == "" {
		id = d.Project.NextID("X")
		d.warn("缺少位号，已分配临时标识")
	}
	c := imported(id, attrs["CWKind"], label, attrs["package"], at)
	c.Pins = pins
	if board {
		c.Pins = nil
		for _, pin := range pins {
			if pin.Num == "MP" && pin.Net == "" {
				pin.NC = true
			}
			if e := c.addPad(pin); e != nil {
				return c, e
			}
		}
		c.Bottom = a.at(7) == "2"
		c.Angle = rot
		c.Locked = a.at(10) == "1"
		for _, field := range parts[1:] {
			if m, ok := easyMark(fields(strings.Split(field, "~")), &c); ok {
				c.Silk = append(c.Silk, m)
			}
		}
		symbolDefaults(&c)
	} else {
		c.SchAngle = rot
		names := make([]string, len(pins))
		for i, v := range pins {
			names[i] = v.Name
		}
		c.Pins = DefaultPins(names)
		for i, pin := range pins {
			c.Pins[i].Symbol = pin.Symbol
			c.Pins[i].Num = pin.Num
		}
	}
	return c, c.loadPorts(attrs["CWPorts"])
}
