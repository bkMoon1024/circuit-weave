package weave

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Document struct {
	Project  Project  `json:"project"`
	Format   string   `json:"format"`
	Warnings []string `json:"warnings"`
}
type File struct {
	Name     string   `json:"name"`
	Data     []byte   `json:"data"`
	Warnings []string `json:"warnings"`
}

const maxInput = 12 << 20

func Import(name string, data []byte) (Document, error) {
	if len(data) == 0 || len(data) > maxInput {
		return Document{}, errors.New("empty or oversized design")
	}
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		if strings.HasSuffix(strings.ToLower(name), ".epro") || strings.HasSuffix(strings.ToLower(name), ".epro2") {
			return Document{}, errors.New("professional edition unsupported")
		}
		return readZip(data)
	}
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(data) == 0 || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return Document{}, errors.New("expected UTF-8 source")
	}
	title := path.Base(strings.ReplaceAll(name, "\\", "/"))
	title = strings.TrimSuffix(title, path.Ext(title))
	if title == "" || title == "." {
		title = "Imported"
	}
	d := Document{Project: New(title), Warnings: []string{}}
	var err error
	switch data[0] {
	case '(':
		err = d.kicad(data)
	case '{':
		err = d.easy(data)
	default:
		err = errors.New("expected KiCad or EasyEDA Standard source")
	}
	if err != nil {
		return Document{}, err
	}
	if len(d.Project.Parts)+len(d.Project.Tracks)+len(d.Project.Vias)+len(d.Project.Zones) == 0 {
		return Document{}, errors.New("no supported objects")
	}
	if err = d.Project.Validate(); err != nil {
		return Document{}, err
	}
	return d, nil
}
func (d *Document) warn(s string) {
	if len(d.Warnings) < 100 && !slices.Contains(d.Warnings, s) {
		d.Warnings = append(d.Warnings, s)
	}
}
func readZip(b []byte) (Document, error) {
	r, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil || len(r.File) > 128 {
		return Document{}, errors.New("invalid or oversized design archive")
	}
	var files []Document
	sheets := map[string]*expr{}
	var companion *expr
	seen := map[string]bool{}
	size := 0
	var ignored []string
	for _, f := range r.File {
		name := f.Name
		if strings.ContainsAny(name, "\\:") || strings.HasPrefix(name, "/") || strings.Contains("/"+name+"/", "/../") || strings.ContainsRune(name, 0) {
			return Document{}, errors.New("invalid archive path")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		name = path.Clean(name)
		if seen[name] {
			return Document{}, errors.New("duplicate archive member")
		}
		seen[name] = true
		if f.UncompressedSize64 > uint64(maxInput-size) {
			return Document{}, errors.New("archive exceeds limit")
		}
		size += int(f.UncompressedSize64)
		switch strings.ToLower(path.Ext(name)) {
		case ".json", ".kicad_pcb", ".kicad_sch", ".net":
		default:
			ignored = append(ignored, name)
			continue
		}
		h, e := f.Open()
		if e != nil {
			return Document{}, e
		}
		data, e := io.ReadAll(io.LimitReader(h, maxInput+1))
		h.Close()
		if e != nil || bytes.HasPrefix(data, []byte("PK")) || len(data) > maxInput {
			return Document{}, errors.New("invalid or nested design file")
		}
		if strings.EqualFold(path.Ext(name), ".net") {
			if companion != nil {
				return Document{}, errors.New("请仅保留与根图纸配套的一份网表")
			}
			companion, e = parseS(data)
			if e != nil || companion.arg(0) != "export" || companion.get("nets") == nil {
				return Document{}, errors.New("KiCad 网表无效")
			}
			continue
		}
		if strings.EqualFold(path.Ext(name), ".kicad_sch") {
			root, e := parseKiCad(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
			if e != nil {
				return Document{}, fmt.Errorf("%s: %w", name, e)
			}
			if root.arg(0) != "kicad_sch" {
				return Document{}, errors.New("invalid KiCad sheet")
			}
			sheets[name] = root
			continue
		}
		d, e := Import(name, data)
		if e != nil {
			return Document{}, fmt.Errorf("%s: %w", name, e)
		}
		files = append(files, d)
	}
	if companion != nil && len(sheets) == 0 {
		return Document{}, errors.New("网表需要配套原理图")
	}
	if len(sheets) > 0 {
		d, err := readSheets(sheets, companion)
		if err != nil {
			return Document{}, err
		}
		files = append(files, d)
	}
	if len(files) == 0 {
		return Document{}, errors.New("no design in archive")
	}
	d := files[0]
	for _, other := range files[1:] {
		var err error
		d, err = Merge(d, other)
		if err != nil {
			return Document{}, err
		}
	}
	for _, name := range ignored {
		d.warn("未导入附件 " + name)
	}
	return d, nil
}
func Merge(a, b Document) (Document, error) {
	if strings.HasSuffix(b.Format, "pcb") {
		a, b = b, a
	}
	if !strings.HasSuffix(a.Format, "pcb") || !strings.HasSuffix(b.Format, "sch") {
		return Document{}, errors.New("select one board and one schematic")
	}
	if diff := Compare(a.Project, b.Project); len(diff) != 0 {
		return Document{}, fmt.Errorf("原理图和 PCB 端点不一致 %s", strings.Join(diff[:min(12, len(diff))], ", "))
	}
	p := a.Project.Clone()
	for i := range p.Parts {
		c := &p.Parts[i]
		sc := b.Project.Part(c.ID)
		if sc == nil {
			if !slices.ContainsFunc(c.Pins, func(p Pin) bool { return !p.Mechanical || p.Net != "" }) {
				c.Sheet = "PCB"
				continue
			}
			return Document{}, errors.New("missing symbol")
		}
		c.Sch = sc.Sch
		c.SchAngle = sc.SchAngle
		c.Glyph = cloneMarks(sc.Glyph)
		c.Units = sc.Clone().Units
		c.Sheet = sc.Sheet
		for j := range c.Pins {
			if c.Pins[j].Mechanical {
				continue
			}
			q := sc.Pin(c.Pins[j].Num)
			if q == nil {
				return Document{}, errors.New("missing pin map")
			}
			c.Pins[j].Symbol = q.Symbol
			c.Pins[j].Name = q.Name
		}
		if sc.Label != c.Label {
			a.warn(c.ID + " 元件值不一致，请复核")
		}
	}
	p.Wires = b.Project.Wires
	a.Project = p
	for _, w := range b.Warnings {
		a.warn(w)
	}
	return a, p.Validate()
}
func Export(p Project, format string) (File, error) {
	if e := p.Validate(); e != nil {
		return File{}, e
	}
	out := File{Warnings: []string{}}
	var lines []diagramLine
	if format == "kicad_sch" || format == "easyeda_sch" {
		var named int
		lines, named = p.exportWires()
		if named > 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%d 处连接使用同名网络标签，避免图上连线歧义。", named))
		}
	}
	var err error
	switch format {
	case "kicad_pcb":
		out.Name = "board.kicad_pcb"
		out.Data, err = writeBoard(p)
	case "kicad_sch":
		out.Name = "schematic.kicad_sch"
		out.Data, err = writeSch(p, lines)
	case "easyeda_pcb", "easyeda_sch":
		out.Name = format + ".json"
		out.Data, err = writeEasy(p, format == "easyeda_pcb", lines)
	case "kicad_mod", "kicad_sym":
		if len(p.Parts) == 0 || format == "kicad_mod" && len(p.Parts) != 1 {
			return File{}, errors.New("select one part for footprint export")
		}
		out.Name = "library." + format
		out.Data = writeLibrary(p, format)
	default:
		return File{}, errors.New("unsupported export format")
	}
	if err != nil {
		return File{}, err
	}
	if strings.HasSuffix(format, "sch") {
		out.Warnings = append(out.Warnings, "输出单页原理图，以导线和网络标签表达连接，不包含 PCB 和仿真状态。")
	}
	if strings.HasSuffix(format, "pcb") {
		out.Warnings = append(out.Warnings, "输出板级设计。制造规则、铺铜和封装需在目标软件复核。")
	}
	out.Warnings = append(out.Warnings, p.Notes...)
	return out, nil
}
func fnum(n float64) string { return strconv.FormatFloat(round(n), 'f', -1, 64) }
func number(s string) (float64, error) {
	v, e := strconv.ParseFloat(s, 64)
	if e != nil || !finite(v) || math.Abs(v) > 1e9 {
		return 0, errors.New("invalid number")
	}
	return v, nil
}
func inferKind(id, label, fp string) string {
	s := strings.ToLower(label + " " + fp)
	id = strings.ToUpper(id)
	switch {
	case strings.Contains(s, "555"):
		return "timer"
	case strings.Contains(s, "led") || strings.HasPrefix(id, "LED"):
		return "led"
	case strings.HasPrefix(id, "SW"):
		return "switch"
	case strings.HasPrefix(id, "RV"):
		return "pot"
	case strings.HasPrefix(id, "TP"):
		return "pin"
	case strings.HasPrefix(id, "GND"):
		return "ground"
	}
	if len(id) > 0 {
		if k := map[byte]string{'R': "resistor", 'C': "capacitor", 'L': "inductor", 'D': "diode", 'V': "source", 'J': "header", 'S': "switch"}[id[0]]; k != "" {
			return k
		}
	}
	return "custom"
}
func imported(id, kind, label, footprint string, at Point) Part {
	if kind == "" {
		kind = inferKind(id, label, footprint)
	}
	c := Make(kind, id, at)
	if label == "" && Unit(c.Kind) != "" {
		c.Value = 0
		c.Label = "未标值"
		c.Model = ""
	}
	if label != "" {
		c.Label = label
		if v, ok := ParseValue(label); ok {
			c.Value = v
		} else if Unit(c.Kind) != "" && c.Kind != "led" && c.Kind != "diode" {
			c.Value = 0
			c.Model = ""
		}
	}
	if footprint != "" {
		c.Footprint = footprint
	}
	c.Pins = nil
	return c
}
func symbolDefaults(c *Part) {
	names := []string{}
	for _, p := range c.Pins {
		names = append(names, p.Num)
	}
	defaults := DefaultPins(names)
	for i := range c.Pins {
		c.Pins[i].Symbol = defaults[i].Symbol
	}
}
func placeMissing(p *Project) {
	n := len(p.Parts)
	cols := max(2, int(math.Ceil(math.Sqrt(float64(n)*1.3))))
	rows := (n + cols - 1) / cols
	p.Outline = Rect(0, 0, max(64, float64(cols)*20), max(40, float64(rows)*16))
	for i := range p.Parts {
		p.Parts[i].At = Point{float64(i%cols)*20 + 10, float64(i/cols)*16 + 8}
	}
}

type labelAt struct {
	at   Point
	name string
}
type edge struct{ a, b Point }
type graph struct {
	page      *sheetPage
	labels    []labelAt
	junctions []Point
	wires     []edge
	nc        []Point
}

func (g graph) link(p *Project) error {
	ids := map[Point]int{}
	var pts []Point
	index := func(pt Point) int {
		pt = pt.Round()
		if i, ok := ids[pt]; ok {
			return i
		}
		i := len(ids)
		ids[pt] = i
		pts = append(pts, pt)
		return i
	}
	for _, c := range p.Parts {
		for _, pin := range c.Pins {
			index(c.Terminal(pin))
		}
	}
	for _, pt := range g.junctions {
		index(pt)
	}
	for _, w := range g.wires {
		index(w.a)
		index(w.b)
	}
	for _, l := range g.labels {
		index(l.at)
	}
	for _, pt := range g.nc {
		index(pt)
	}
	if g.page != nil {
		for _, tap := range g.page.ports {
			index(tap.at)
		}
	}
	for _, v := range pts {
		if !v.valid() {
			return errors.New("invalid schematic coordinate")
		}
	}
	for _, l := range g.labels {
		if !textOK(l.name, 256) || l.name == "" {
			return errors.New("invalid network label")
		}
	}
	if int64(len(pts))*int64(len(g.wires)) > 20000000 {
		return errors.New("schematic topology limit")
	}
	u := make(groups, len(ids))
	for i := range u {
		u[i] = i
	}
	adj, err := g.paths(pts, u)
	if err != nil {
		return err
	}
	names := map[int]string{}
	counts := map[int]int{}
	if g.page != nil {
		labels := map[string]int{}
		for _, l := range g.labels {
			at := index(l.at)
			if k, ok := labels[l.name]; ok {
				u.join(k, at)
			}
			labels[l.name] = at
		}
		for _, tap := range g.page.ports {
			counts[u.find(index(tap.at))]++
		}
	}
	for _, l := range g.labels {
		k := u.find(index(l.at))
		if names[k] != "" && names[k] != l.name {
			if g.page != nil {
				continue
			}
			return fmt.Errorf("conflicting labels %s / %s", names[k], l.name)
		}
		names[k] = l.name
	}
	for _, c := range p.Parts {
		for _, pin := range c.Pins {
			counts[u.find(index(c.Terminal(pin)))]++
		}
	}
	if g.page != nil {
		for _, l := range g.labels {
			g.page.alias[l.name] = names[u.find(index(l.at))]
		}
		for _, tap := range g.page.ports {
			n := u.find(index(tap.at))
			if names[n] == "" && counts[n] > 1 {
				names[n] = "N$" + strconv.Itoa(n+1)
			}
			tap.net = names[n]
		}
	}
	for i := range p.Parts {
		c := &p.Parts[i]
		for j := range c.Pins {
			pin := &c.Pins[j]
			pt := c.Terminal(*pin)
			n := u.find(index(pt))
			if slices.Contains(g.nc, pt) {
				pin.NC = true
				continue
			}
			if names[n] == "" && counts[n] > 1 {
				names[n] = "N$" + strconv.Itoa(n+1)
			}
			pin.Net = names[n]
		}
	}
	return traceWires(p, ids, pts, adj)
}
