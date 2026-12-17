package weave

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type expr struct {
	v        string
	children []*expr
	list     bool
}

func parseS(b []byte) (*expr, error) {
	root := &expr{}
	stack := []*expr{root}
	for i, count := 0, 0; i < len(b); {
		if len(stack) > 120 || count > 1500000 {
			return nil, errors.New("S-expression limit")
		}
		c := b[i]
		if c <= ' ' {
			i++
			continue
		}
		if c == ';' || c == '#' {
			for i < len(b) && b[i] != '\n' {
				i++
			}
			continue
		}
		if c == ')' {
			if len(stack) < 2 {
				return nil, errors.New("unexpected )")
			}
			stack = stack[:len(stack)-1]
			i++
			continue
		}
		parent := stack[len(stack)-1]
		el := &expr{}
		parent.children = append(parent.children, el)
		count++
		switch c {
		case '(':
			el.list = true
			stack = append(stack, el)
			i++
		case '"':
			start := i
			i++
			for i < len(b) && b[i] != '"' {
				if b[i] == '\\' {
					i++
				}
				i++
			}
			if i >= len(b) {
				return nil, errors.New("unclosed string")
			}
			s, e := strconv.Unquote(string(b[start : i+1]))
			if e != nil {
				return nil, e
			}
			el.v = s
			i++
		default:
			start := i
			for i < len(b) && b[i] > ' ' && b[i] != '(' && b[i] != ')' {
				i++
			}
			el.v = string(b[start:i])
		}
	}
	if len(stack) != 1 || len(root.children) != 1 || !root.children[0].list {
		return nil, errors.New("incomplete S-expression")
	}
	return root.children[0], nil
}
func (n *expr) arg(i int) string {
	if n != nil && i >= 0 && len(n.children) > i {
		return n.children[i].v
	}
	return ""
}
func (n *expr) get(key string) *expr {
	if n != nil {
		for _, x := range n.children {
			if x.list && x.arg(0) == key {
				return x
			}
		}
	}
	return nil
}
func (n *expr) all(key string) []*expr {
	var result []*expr
	if n != nil {
		for _, x := range n.children {
			if x.list && (key == "" || x.arg(0) == key) {
				result = append(result, x)
			}
		}
	}
	return result
}
func (n *expr) has(key string) bool {
	if n == nil {
		return false
	}
	for _, x := range n.children {
		if x.v == key || x.list && x.arg(0) == key && x.arg(1) != "no" {
			return true
		}
	}
	return false
}
func (n *expr) prop(name string) string {
	for _, x := range n.all("property") {
		if x.arg(1) == name {
			return x.arg(2)
		}
	}
	for _, x := range n.all("fp_text") {
		if strings.EqualFold(x.arg(1), name) {
			return x.arg(2)
		}
	}
	return ""
}
func (n *expr) num(i int) float64 {
	f, e := number(n.arg(i))
	if e != nil {
		return math.NaN()
	}
	return f
}
func (n *expr) point() Point { return Point{n.num(1), n.num(2)} }
func (n *expr) rot() int {
	if n.arg(3) == "" {
		return 0
	}
	return -int(math.Round(n.num(3)))
}
func (n *expr) pts() []Point {
	var out []Point
	for _, x := range n.all("") {
		switch x.arg(0) {
		case "xy":
			out = append(out, x.point())
		case "arc":
			out = append(out, arcPoints(x.get("start").point(), x.get("mid").point(), x.get("end").point())...)
		}
	}
	return out
}
func parseKiCad(data []byte) (*expr, error) {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, errors.New("expected UTF-8 schematic")
	}
	n, e := parseS(data)
	if e != nil {
		return nil, e
	}
	if ver := n.get("version"); ver != nil {
		v, e := strconv.Atoi(ver.arg(1))
		if e != nil || v < 20200101 || v > 20261231 {
			return nil, errors.New("unsupported KiCad schema version")
		}
	}
	return n, nil
}
func (d *Document) kicad(data []byte) error {
	n, e := parseKiCad(data)
	if e != nil {
		return e
	}
	for _, note := range n.get("title_block").all("comment") {
		if text := note.arg(2); text != "" && len(d.Project.Notes) < 9 {
			d.Project.Notes = append(d.Project.Notes, text)
		}
	}
	switch n.arg(0) {
	case "kicad_pcb":
		d.Format = "kicad_pcb"
		return d.readBoard(n)
	case "footprint", "module":
		d.Format = "kicad_mod"
		c, e := d.footprint(n, nil)
		if e != nil {
			return e
		}
		d.Project.Parts = []Part{c}
		placeMissing(&d.Project)
		return nil
	case "kicad_sch", "kicad_symbol_lib":
		return d.readSch(n)
	default:
		return errors.New("unknown KiCad document")
	}
}

var padCorners = []string{"top_left", "top_right", "bottom_right", "bottom_left"}

func (d *Document) footprint(n *expr, nets map[string]string) (Part, error) {
	id := n.prop("Reference")
	if id == "" || strings.Contains(id, "**") {
		id = d.Project.NextID("X")
	}
	at := n.get("at")
	pt := Point{}
	if at != nil {
		pt = at.point()
	}
	c := imported(id, n.prop("CWKind"), n.prop("Value"), n.arg(1), pt)
	c.Light = n.prop("CWLight")
	c.Name = n.prop("CWName")
	c.Bottom = n.get("layer").arg(1) == "B.Cu"
	c.Angle = at.rot()
	c.Locked = n.has("locked")
	c.DNP = n.get("attr").has("dnp")
	for _, item := range n.all("") {
		if m, ok := item.silkMark(&c); ok {
			c.Silk = append(c.Silk, m)
		}
	}
	for i, pad := range n.all("pad") {
		if pad.arg(1) == "" && pad.get("net") == nil && pad.arg(2) == "smd" && pad.get("layers") != nil {
			copper := false
			for _, v := range pad.get("layers").children[1:] {
				if strings.HasSuffix(v.v, ".Cu") {
					copper = true
				}
			}
			if !copper {
				d.warn("锡膏和阻焊开口未作为电气焊盘导入")
				continue
			}
		}
		pos := pad.get("at").point()
		if c.Bottom {
			pos.X = -pos.X
		}
		num := pad.arg(1)
		if num == "" {
			num = "MH" + strconv.Itoa(i+1)
		}
		net := pad.get("net")
		label := net.arg(2)
		if label == "" {
			label = nets[net.arg(1)]
			if label == "" && net.arg(1) != "0" && net.arg(1) != "" {
				if _, err := strconv.Atoi(net.arg(1)); err == nil {
					return c, errors.New("dangling KiCad net id")
				}
				label = net.arg(1)
			}
		}
		size := pad.get("size").point()
		pin := Pin{Num: num, Net: label, Offset: pos, Angle: (pad.get("at").rot() - c.Angle) % 360, Width: size.X, Height: size.Y, Name: pad.get("pinfunction").arg(1), Shape: pad.arg(3)}
		pin.Castellated = pad.get("property").arg(1) == "pad_prop_castellated"
		if pin.Shape == "custom" && pad.get("options").get("anchor").arg(1) == "rect" {
			if extra, ok := padExtensions(pad.get("primitives")); ok {
				pin.Shape = "rect"
				pin.Extensions = extra
			}
		}
		if pin.Shape == "roundrect" {
			if ratio := pad.get("chamfer_ratio"); ratio != nil {
				pin.ChamferRatio = ratio.num(1)
				for j, corner := range padCorners {
					if pad.get("chamfer").has(corner) {
						pin.Chamfer |= 1 << j
					}
				}
			}
			if rr := pad.get("roundrect_rratio"); rr != nil {
				pin.RadiusRatio = rr.num(1)
			}
		}
		if hole := pad.get("drill"); hole != nil {
			if offset := hole.get("offset"); offset != nil {
				pin.CopperOffset = offset.point()
			}
			pin.Hole = hole.num(1)
			if hole.arg(1) == "oval" {
				pin.Hole = hole.num(2)
				pin.Slot = hole.num(3)
				d.warn("长圆钻孔的显示及间距按包络近似")
			}
		}
		if pad.arg(2) == "np_thru_hole" {
			pin.NC = true
			pin.Mechanical = true
			d.warn("非金属化安装孔不参与导通")
		}
		if strings.Contains(pad.get("pintype").arg(1), "no_connect") && (label == "" || strings.HasPrefix(label, "unconnected-")) {
			pin.Net = ""
			pin.NC = true
		}
		if label == "" && num == "MP" {
			pin.NC = true
		}
		if pin.Shape != "circle" && pin.Shape != "rect" && pin.Shape != "oval" && pin.Shape != "roundrect" {
			d.warn("异形焊盘使用外接尺寸显示")
		}
		if err := c.addPad(pin); err != nil {
			return c, err
		}
	}
	symbolDefaults(&c)
	return c, c.loadPorts(n.prop("CWPorts"))
}
func (d *Document) readBoard(n *expr) error {
	p := &d.Project
	if s := n.get("title_block").get("title").arg(1); s != "" {
		p.Title = s
	}
	layers := []string{}
	for _, l := range n.get("layers").all("") {
		if strings.HasSuffix(l.arg(1), ".Cu") {
			layers = append(layers, l.arg(1))
		}
	}
	if len(layers) == 0 {
		layers = []string{"F.Cu", "B.Cu"}
	}
	if len(layers) < 2 || len(layers) > 32 {
		return errors.New("unsupported copper stack")
	}
	p.Layers = DefaultLayers(len(layers))
	byName := map[string]int{}
	for i, k := range layers {
		p.Layers[i].Name = k
		byName[k] = i
	}
	last := -1
	for _, l := range n.get("setup").get("stackup").all("layer") {
		if i, ok := byName[l.arg(1)]; ok {
			last = i
			if x := l.get("thickness"); x != nil {
				p.Layers[i].Copper = x.num(1)
			}
		} else if last >= 0 && last < len(layers)-1 && strings.HasPrefix(l.arg(1), "dielectric") {
			p.Layers[last].Gap = l.get("thickness").num(1)
		}
	}
	nets := map[string]string{"0": ""}
	for _, t := range n.all("net") {
		nets[t.arg(1)] = t.arg(2)
	}
	layer := func(l string) int {
		if i, ok := byName[l]; ok {
			return i
		}
		return -1
	}
	ref := func(t *expr) string {
		key := t.get("net").arg(1)
		if v, ok := nets[key]; ok {
			return v
		}
		return key
	}
	sourcePoints := 0
	var outlines [][]Point
	var edges []edge
	for _, n := range n.all("") {
		if m, ok := n.silkMark(nil); ok {
			p.Silk = append(p.Silk, m)
			continue
		}
		switch n.arg(0) {
		case "footprint", "module":
			c, e := d.footprint(n, nets)
			if e != nil {
				return e
			}
			for _, item := range n.all("") {
				if item.get("layer").arg(1) != "Edge.Cuts" {
					continue
				}
				path := cutPath(item)
				if len(path) < 2 {
					return errors.New("unsupported footprint edge")
				}
				for i := range path {
					path[i] = c.At.Add(path[i].Rotate(c.Angle))
				}
				for i := 1; i < len(path); i++ {
					edges = append(edges, edge{path[i-1], path[i]})
				}
				c.Locked = true
				d.warn("封装内的板框已转换至全局坐标，相关器件锁定")
			}
			if len(c.Pins) > 0 {
				if p.Part(c.ID) != nil {
					if len(nets) > 1 && !n.get("attr").has("board_only") {
						return fmt.Errorf("duplicate component %s", c.ID)
					}
					c.ID = p.NextID("CW_BOARD_")
					d.warn("仅板面器件或无网络图形重名，已分配临时位号")
				}
				p.Parts = append(p.Parts, c)
			} else {
				d.warn("无焊盘图形封装未参与电路")
			}
		case "segment", "arc":
			pts := []Point{n.get("start").point(), n.get("end").point()}
			if n.arg(0) == "arc" {
				pts = arcPoints(pts[0], n.get("mid").point(), pts[1])
				d.warn("弧线已离散化")
			}
			p.Tracks = append(p.Tracks, Track{"T" + strconv.Itoa(len(p.Tracks)+1), ref(n), layer(n.get("layer").arg(1)), n.get("width").num(1), pts, n.has("locked")})
		case "via":
			ls := n.get("layers")
			a, b := layer(ls.arg(1)), layer(ls.arg(2))
			if b < a {
				a, b = b, a
			}
			p.Vias = append(p.Vias, Via{"VIA" + strconv.Itoa(len(p.Vias)+1), ref(n), n.get("at").point(), a, b, n.get("size").num(1), n.get("drill").num(1), n.has("locked")})
		case "zone":
			refs := []string{n.get("layer").arg(1)}
			if many := n.get("layers"); many != nil {
				refs = nil
				for _, v := range many.children[1:] {
					switch v.v {
					case "*.Cu":
						refs = append(refs, layers...)
					case "F&B.Cu":
						refs = append(refs, layers[0], layers[len(layers)-1])
					default:
						if strings.HasPrefix(v.v, "User.") {
							d.warn("用户绘图层不参与铜区连接")
							continue
						}
						refs = append(refs, v.v)
					}
				}
			}
			if len(refs) == 0 || len(refs) > len(layers) {
				return errors.New("invalid zone layer list")
			}
			if n.get("placement") != nil {
				d.warn("已略过非电气布局分组")
				continue
			}
			for _, name := range refs {
				l := layer(name)
				if l < 0 {
					return fmt.Errorf("区域引用未定义的铜层 %s", name)
				}
				polygons := n.all("polygon")
				for _, poly := range polygons {
					pts := poly.get("pts").pts()
					if len(pts) < 3 {
						return fmt.Errorf("区域 %s 的多边形缺少可用顶点（%d）", n.get("uuid").arg(1), len(pts))
					}
					zone := Zone{ID: "Z" + strconv.Itoa(len(p.Zones)+1), Net: ref(n), Layer: l, Points: pts, Keepout: n.get("keepout") != nil}
					if !zone.Keepout && zone.Net != "" && len(polygons) == 1 {
						for _, fill := range n.all("filled_polygon") {
							if fill.get("layer").arg(1) != name {
								continue
							}
							path := fill.get("pts").pts()
							sourcePoints += len(path)
							if sourcePoints > 200000 || len(path) < 3 {
								zone.Poured = nil
								break
							}
							zone.Poured = append(zone.Poured, encodeContour(path))
						}
					}
					if len(zone.Poured) == 0 && !zone.Keepout {
						d.warn("部分铺铜仅保留轮廓和网络，填充需要复核")
					}
					p.Zones = append(p.Zones, zone)
				}
			}
		case "gr_line", "gr_rect", "gr_poly", "gr_arc", "gr_circle":
			if n.get("layer").arg(1) != "Edge.Cuts" {
				d.warn("部分非电气图形未导入")
				continue
			}
			a, b := n.get("start").point(), n.get("end").point()
			switch n.arg(0) {
			case "gr_line":
				edges = append(edges, edge{a, b})
			case "gr_arc":
				pts := arcPoints(a, n.get("mid").point(), b)
				for j := 1; j < len(pts); j++ {
					edges = append(edges, edge{pts[j-1], pts[j]})
				}
			case "gr_poly":
				outlines = append(outlines, n.get("pts").pts())
			case "gr_rect":
				outlines = append(outlines, Rect(a.X, a.Y, b.X-a.X, b.Y-a.Y))
			case "gr_circle":
				center := n.get("center").point()
				pts := []Point{}
				for deg := 0; deg < 360; deg += 5 {
					pts = append(pts, center.Add(b.Sub(center).Rotate(deg)))
				}
				outlines = append(outlines, pts)
			}
		case "gr_text", "dimension", "group", "image", "teardrop", "target":
			d.warn("非电气标注或分组未导入")
		}
	}
	if len(edges) > 0 {
		if len(edges) > 6000 {
			return errors.New("complex outline")
		}
		polys, e := joinEdges(edges)
		if e != nil {
			return e
		}
		outlines = append(outlines, polys...)
	}
	if len(outlines) > 0 {
		setOutline(p, outlines)
	} else {
		fitOutline(p)
		d.warn("缺少封闭板框，已按元件范围生成参考板框")
	}
	rebuild(p, false)
	d.warn("PCB 导入后已重排原理图，封装映射、外观和制造规则需复核")
	return nil
}
func cutPath(n *expr) []Point {
	a, b := n.get("start").point(), n.get("end").point()
	switch strings.TrimPrefix(strings.TrimPrefix(n.arg(0), "gr_"), "fp_") {
	case "line":
		return []Point{a, b}
	case "arc":
		return arcPoints(a, n.get("mid").point(), b)
	case "rect":
		return []Point{a, {b.X, a.Y}, b, {a.X, b.Y}, a}
	case "poly":
		v := n.get("pts").pts()
		if len(v) > 0 {
			return append(v, v[0])
		}
	case "circle":
		var pts []Point
		center := n.get("center").point()
		for deg := 0; deg <= 360; deg += 5 {
			pts = append(pts, center.Add(b.Sub(center).Rotate(deg)))
		}
		return pts
	}
	return nil
}
func arcPoints(a, m, b Point) []Point {
	u, v := m.Sub(a), b.Sub(a)
	den := 2 * (u.X*v.Y - u.Y*v.X)
	if !finite(den) || math.Abs(den) < 1e-10 {
		return []Point{a, m, b}
	}
	x, y := u.X*u.X+u.Y*u.Y, v.X*v.X+v.Y*v.Y
	c := a.Add(Point{(x*v.Y - y*u.Y) / den, (u.X*y - v.X*x) / den})
	start, end := math.Atan2(a.Y-c.Y, a.X-c.X), math.Atan2(b.Y-c.Y, b.X-c.X)
	if den > 0 && end < start {
		end += 2 * math.Pi
	}
	if den < 0 && end > start {
		end -= 2 * math.Pi
	}
	pts := []Point{a}
	r := a.Distance(c)
	steps := int(math.Ceil(math.Abs(end-start) * 18))
	for i := 1; i < steps; i++ {
		v := start + (end-start)*float64(i)/float64(steps)
		pts = append(pts, c.Add(Point{r * math.Cos(v), r * math.Sin(v)}))
	}
	return append(pts, b)
}
func joinEdges(edges []edge) ([][]Point, error) {
	out := [][]Point{}
	for len(edges) > 0 {
		pts := []Point{edges[0].a, edges[0].b}
		edges = edges[1:]
		for pts[len(pts)-1].Distance(pts[0]) > .005 {
			ok := false
			last := pts[len(pts)-1]
			for i, w := range edges {
				if last.Distance(w.b) <= .005 {
					w.a, w.b = w.b, w.a
				}
				if last.Distance(w.a) <= .005 {
					pts = append(pts, w.b)
					edges = append(edges[:i], edges[i+1:]...)
					ok = true
					break
				}
			}
			if !ok {
				return nil, errors.New("board outline is not closed")
			}
		}
		out = append(out, pts[:len(pts)-1])
	}
	return out, nil
}
func setOutline(p *Project, polys [][]Point) {
	size := func(k int) float64 { lo, hi := Bounds(polys[k]); return (hi.X - lo.X) * (hi.Y - lo.Y) }
	sort.SliceStable(polys, func(i, j int) bool { return size(i) > size(j) })
	p.Outline = polys[0]
	p.Cutouts = polys[1:]
}
func fitOutline(p *Project) {
	pts := []Point{}
	for _, part := range p.Parts {
		for _, pin := range part.Pins {
			pts = append(pts, part.Pad(pin))
		}
	}
	for _, t := range p.Tracks {
		pts = append(pts, t.Points...)
	}
	lo, hi := Bounds(pts)
	p.Outline = Rect(lo.X-5, lo.Y-5, hi.X-lo.X+10, hi.Y-lo.Y+10)
}
func singleName(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, s)
}
func (d *Document) readSch(root *expr) error {
	return d.readSchPage(root, nil)
}
func (d *Document) readSchPage(root *expr, page *sheetPage) error {
	d.Format = "kicad_sch"
	p := &d.Project
	g := graph{page: page}
	units := map[string][]UnitPosition{}
	lib := map[string]*expr{}
	for _, l := range root.get("lib_symbols").all("symbol") {
		lib[l.arg(1)] = l
	}
	if root.arg(0) == "kicad_symbol_lib" {
		d.Format = "kicad_sym"
	}
	if root.get("sheet") != nil && page == nil {
		return errors.New("分层原理图需要将根图页和引用的子图页按原目录打包为 ZIP")
	}
	for _, n := range root.all("") {
		switch n.arg(0) {
		case "symbol":
			id := n.prop("Reference")
			if page != nil {
				ref, err := page.reference(n)
				if err != nil {
					return err
				}
				if ref != "" {
					id = ref
				}
			}
			name := n.get("lib_id").arg(1)
			l := lib[name]
			if override := n.get("lib_name").arg(1); override != "" && lib[override] != nil {
				l = lib[override]
			}
			at := n.get("at")
			pt := at.point()
			if d.Format == "kicad_sym" {
				l = n
				id = p.NextID("U")
				pt = Point{float64(len(p.Parts)%6)*30 + 20, float64(len(p.Parts)/6)*25 + 20}
			}
			if l == nil {
				return fmt.Errorf("missing embedded symbol %s", name)
			}
			if strings.HasPrefix(id, "#FLG") || n.prop("Value") == "PWR_FLAG" {
				continue
			}
			if strings.HasPrefix(id, "#PWR") || l.get("power") != nil {
				g.labels = append(g.labels, labelAt{pt, n.prop("Value")})
				if page != nil && l.get("power").arg(1) != "local" {
					page.global[n.prop("Value")] = true
				}
				continue
			}
			c := imported(id, n.prop("CWKind"), n.prop("Value"), n.prop("Footprint"), pt)
			c.Light = n.prop("CWLight")
			c.Name = n.prop("CWName")
			c.SchAngle = at.rot()
			c.DNP = n.has("dnp")
			pins := l.all("pin")
			shapes := l.all("")
			for _, unit := range l.all("symbol") {
				parts := strings.Split(unit.arg(1), "_")
				if len(parts) >= 2 {
					variant := n.get("convert").arg(1)
					if variant == "" {
						variant = "1"
					}
					if code := parts[len(parts)-1]; code != "0" && code != variant {
						continue
					}
				}
				if len(parts) >= 2 && n.get("unit") != nil {
					u := parts[len(parts)-2]
					if u != "0" && u != n.get("unit").arg(1) {
						continue
					}
				}
				pins = append(pins, unit.all("pin")...)
				shapes = append(shapes, unit.all("")...)
			}
			if len(pins) == 0 {
				if n.get("pin") != nil {
					return fmt.Errorf("%s 引脚与内嵌符号不一致", id)
				}
				d.warn("未导入无电气引脚的图形符号 " + id)
				continue
			}
			ns := make([]string, len(pins))
			for i, v := range pins {
				ns[i] = v.get("name").arg(1)
			}
			c.Pins = DefaultPins(ns)
			art, err := glyphMarks(c, n, shapes, pins)
			if err != nil {
				return fmt.Errorf("%s: %w", c.ID, err)
			}
			c.Glyph = art
			for i, pin := range pins {
				s := symbolPoint(pin.get("at").point(), c.SchAngle, n.get("mirror").arg(1))
				c.Pins[i].Num = pin.get("number").arg(1)
				c.Pins[i].Symbol = s
			}
			if err := c.loadPorts(n.prop("CWPorts")); err != nil {
				return err
			}
			if err := collectUnit(units, c, n.get("unit").arg(1)); err != nil {
				return err
			}
			p.Parts = append(p.Parts, c)
		case "wire":
			pts := n.get("pts").pts()
			if len(pts) < 2 {
				return errors.New("wire without endpoints")
			}
			for i := 1; i < len(pts); i++ {
				g.wires = append(g.wires, edge{pts[i-1], pts[i]})
			}
		case "label", "global_label", "hierarchical_label":
			name := strings.ReplaceAll(n.arg(1), "{slash}", "/")
			g.labels = append(g.labels, labelAt{n.get("at").point(), name})
			if page != nil {
				if n.arg(0) == "global_label" {
					page.global[name] = true
				}
				if n.arg(0) == "hierarchical_label" {
					page.hierarchical[name] = true
				}
			}
		case "junction":
			g.junctions = append(g.junctions, n.get("at").point())
		case "no_connect":
			g.nc = append(g.nc, n.get("at").point())
		case "bus", "bus_entry":
			if page == nil || !page.resolved {
				return errors.New("有总线的图纸需在 ZIP 内放入配套的 KiCad .net 网表")
			}
			d.warn("已按独立网表解析总线成员，图纸显示为各网络端点")
		}
	}
	if e := g.link(p); e != nil {
		return e
	}
	assignUnits(p, units)
	if e := mergeUnits(p); e != nil {
		return e
	}
	placeMissing(p)
	d.warn("原理图导入仅恢复连接，PCB 初始布局和封装为建议值")
	return nil
}
func write(out *bytes.Buffer, format string, args ...any) { fmt.Fprintf(out, format, args...) }
