package weave

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"strings"
)

func uid(s string) string {
	h := sha256.Sum256([]byte("circuit-weave/" + s))
	h[6] = (h[6] & 15) | 0x50
	h[8] = (h[8] & 63) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[:4], h[4:6], h[6:8], h[8:10], h[10:16])
}
func titleBlock(p Project) string {
	var title strings.Builder
	fmt.Fprintf(&title, "(title_block (title %q)", p.Title)
	for i, note := range p.Notes[:min(9, len(p.Notes))] {
		fmt.Fprintf(&title, " (comment %d %q)", i+1, note)
	}
	title.WriteByte(')')
	return title.String()
}
func xy(pt Point) string { return fnum(pt.X) + " " + fnum(pt.Y) }
func footprint(out *bytes.Buffer, c Part, net map[string]int, standalone bool) {
	layer := "F"
	if c.Bottom {
		layer = "B"
	}
	write(out, "(footprint %q ", c.Footprint)
	if standalone {
		write(out, "(version 20240108) (generator \"circuit_weave\") ")
	}
	if c.Locked {
		write(out, "(locked yes) ")
	}
	write(out, "(layer %q)\n", layer+".Cu")
	if !standalone {
		write(out, " (uuid %q) (at %s %d)\n", uid("fp/"+c.ID), xy(c.At), -c.Angle)
	}
	for i, f := range [][2]string{{"Reference", c.ID}, {"Value", c.Label}, {"CWKind", c.Kind}, {"CWPorts", c.portString()}, {"CWLight", c.Light}, {"CWName", c.Name}} {
		if i > 3 && f[1] == "" {
			continue
		}
		l, hide := layer+".SilkS", ""
		if i > 0 {
			l = layer + ".Fab"
			hide = "(hide yes)"
		}
		at := Point{0, float64(i*2 - 3)}
		angle := -c.Angle
		size := 1.
		width := .15
		for _, m := range c.Silk {
			if strings.EqualFold(m.Role, f[0]) {
				at = m.Points[0]
				if c.Bottom {
					at.X = -at.X
				}
				angle = -m.Angle - c.Angle
				hide = ""
				l = silkLayer(m.Bottom != c.Bottom)
				size = m.Size
				width = m.Width
			}
		}
		write(out, " (property %q %q (at %s %d) (layer %q) %s (effects (font (size %s %s) (thickness %s))))\n", f[0], f[1], xy(at), angle, l, hide, fnum(size), fnum(size), fnum(width))
	}
	writeMarks(out, c.Silk, &c)
	if c.DNP {
		write(out, " (attr dnp)\n")
	}
	for index, pin := range c.Pads() {
		typ, layers, drill := "smd", fmt.Sprintf("%q %q %q", layer+".Cu", layer+".Paste", layer+".Mask"), ""
		if pin.Hole > 0 {
			typ = "thru_hole"
			layers = `"*.Cu" "*.Mask"`
			drill = "(drill " + fnum(pin.Hole) + ")"
			if pin.Mechanical {
				typ = "np_thru_hole"
			}
			if pin.Slot > 0 {
				drill = "(drill oval " + fnum(pin.Hole) + " " + fnum(pin.Slot) + ")"
			}
		}
		if pin.CopperOffset != (Point{}) {
			drill = strings.TrimSuffix(drill, ")") + " (offset " + xy(pin.CopperOffset) + "))"
		}
		shape := pin.Shape
		if shape != "rect" && shape != "oval" && shape != "roundrect" {
			shape = "circle"
			if pin.Width != pin.Height {
				shape = "oval"
			}
		}
		if len(pin.Extensions) > 0 {
			shape = "custom"
		}
		pos := pin.Offset
		if c.Bottom {
			pos.X = -pos.X
		}
		write(out, " (pad %q %s %s (at %s %d) (size %s %s) %s (layers %s)", pin.Num, typ, shape, xy(pos), -c.Angle-pin.Angle, fnum(pin.Width), fnum(pin.Height), drill, layers)
		if len(pin.Extensions) > 0 {
			write(out, " (options (clearance outline) (anchor rect)) (primitives")
			for _, v := range pin.Extensions {
				if v.Radius > 0 {
					write(out, " (gr_circle (center %s) (end %s) (width 0) (fill yes))", xy(v.Center), xy(v.Center.Add(Point{X: v.Radius})))
					continue
				}
				write(out, " (gr_poly (pts")
				for _, q := range Rect(v.Center.X-v.Width/2, v.Center.Y-v.Height/2, v.Width, v.Height) {
					write(out, " (xy %s)", xy(q))
				}
				write(out, ") (width 0) (fill yes))")
			}
			write(out, ")")
		}
		if shape == "roundrect" {
			write(out, " (roundrect_rratio %s)", fnum(pin.RadiusRatio))
			if pin.Chamfer != 0 {
				write(out, " (chamfer_ratio %s) (chamfer", fnum(pin.ChamferRatio))
				for j, name := range padCorners {
					if pin.Chamfer&(1<<j) != 0 {
						write(out, " %s", name)
					}
				}
				write(out, ")")
			}
		}
		if pin.Castellated {
			write(out, " (property pad_prop_castellated)")
		}
		if !standalone && pin.Net != "" {
			write(out, " (net %d %q)", net[pin.Net], pin.Net)
		}
		if pin.NC && !pin.Mechanical {
			write(out, " (pintype %q)", "passive+no_connect")
		}
		if pin.Name != "" {
			write(out, " (pinfunction %q)", pin.Name)
		}
		write(out, " (uuid %q))\n", uid(fmt.Sprintf("pad/%s/%s/%d", c.ID, pin.Num, index)))
	}
	write(out, ")\n")
}
func writeBoard(p Project) ([]byte, error) {
	var out bytes.Buffer
	w := func(f string, a ...any) { write(&out, f, a...) }
	thick := 0.
	layers := make([]string, len(p.Layers))
	for i, l := range p.Layers {
		thick += l.Copper + l.Gap
		layers[i] = fmt.Sprintf("In%d.Cu", i)
	}
	layers[0] = "F.Cu"
	layers[len(layers)-1] = "B.Cu"
	w("(kicad_pcb (version 20240108) (generator \"circuit_weave\")\n (general (thickness %s)) (paper \"A4\") %s\n (layers\n", fnum(thick), titleBlock(p))
	for i, l := range layers {
		n := i
		if i == len(layers)-1 {
			n = 31
		}
		w("  (%d %q signal)\n", n, l)
	}
	for i, l := range []string{"B.Adhes", "F.Adhes", "B.Paste", "F.Paste", "B.SilkS", "F.SilkS", "B.Mask", "F.Mask", "Dwgs.User", "Cmts.User", "Eco1.User", "Eco2.User", "Edge.Cuts", "Margin", "B.CrtYd", "F.CrtYd", "B.Fab", "F.Fab"} {
		w("  (%d %q user)\n", i+32, l)
	}
	w(" )\n (setup (stackup\n")
	for i, l := range p.Layers {
		w("  (layer %q (type \"copper\") (thickness %s))\n", layers[i], fnum(l.Copper))
		if i < len(layers)-1 {
			w("  (layer \"dielectric %d\" (type \"core\") (thickness %s) (material \"FR4\"))\n", i+1, fnum(l.Gap))
		}
	}
	w(" ))\n (net 0 \"\")\n")
	nets := p.Nets()
	for _, t := range p.Tracks {
		if _, ok := nets[t.Net]; !ok {
			nets[t.Net] = nil
		}
	}
	for _, v := range p.Vias {
		if _, ok := nets[v.Net]; !ok {
			nets[v.Net] = nil
		}
	}
	for _, z := range p.Zones {
		if z.Net != "" {
			nets[z.Net] = nil
		}
	}
	ids := map[string]int{}
	for i, k := range keys(nets) {
		ids[k] = i + 1
		w(" (net %d %q)\n", i+1, k)
	}
	writeMarks(&out, p.Silk, nil)
	for _, part := range p.Parts {
		footprint(&out, part, ids, false)
	}
	for k, poly := range append([][]Point{p.Outline}, p.Cutouts...) {
		for i, a := range poly {
			b := poly[(i+1)%len(poly)]
			if a == b {
				continue
			}
			w(" (gr_line (start %s) (end %s) (stroke (width 0.05) (type default)) (layer \"Edge.Cuts\") (uuid %q))\n", xy(a), xy(b), uid(fmt.Sprintf("edge/%d/%d", k, i)))
		}
	}
	for _, t := range p.Tracks {
		for i := 1; i < len(t.Points); i++ {
			lock := ""
			if t.Locked {
				lock = "(locked yes)"
			}
			w(" (segment (start %s) (end %s) (width %s) (layer %q) (net %d) %s (uuid %q))\n", xy(t.Points[i-1]), xy(t.Points[i]), fnum(t.Width), layers[t.Layer], ids[t.Net], lock, uid(fmt.Sprintf("seg/%s/%d", t.ID, i)))
		}
	}
	for _, v := range p.Vias {
		typ, lock := "", ""
		if v.Start > 0 || v.End < len(layers)-1 {
			typ = "blind"
		}
		if v.Locked {
			lock = "(locked yes)"
		}
		w(" (via %s (at %s) (size %s) (drill %s) (layers %q %q) (net %d) %s (uuid %q))\n", typ, xy(v.At), fnum(v.Width), fnum(v.Hole), layers[v.Start], layers[v.End], ids[v.Net], lock, uid("via/"+v.ID))
	}
	for _, z := range p.Zones {
		w(" (zone (net %d) (net_name %q) (layer %q) (uuid %q) (hatch edge 0.5) (connect_pads (clearance %s)) (min_thickness 0.2) ", ids[z.Net], z.Net, layers[z.Layer], uid("zone/"+z.ID), fnum(p.Rules.Clearance))
		if z.Keepout {
			w("(keepout (tracks not_allowed) (vias not_allowed) (pads not_allowed) (copperpour not_allowed) (footprints not_allowed)) ")
		}
		w("(polygon (pts")
		for _, pt := range z.Points {
			w(" (xy %s)", xy(pt))
		}
		w("))")
		for _, values := range z.Poured {
			w(" (filled_polygon (layer %q) (pts", layers[z.Layer])
			for _, pt := range decodeContour(values) {
				w(" (xy %s)", xy(pt))
			}
			w("))")
		}
		w(")\n")
	}
	w(")\n")
	return out.Bytes(), nil
}
func libSymbol(out *bytes.Buffer, c Part, standalone bool) {
	name := "CW_" + singleName(c.ID)
	lib := "CW:" + name
	if standalone {
		lib = name
	}
	w := func(f string, a ...any) { write(out, f, a...) }
	w(" (symbol %q (pin_names (offset 0.5)) (in_bom yes) (on_board yes)\n", lib)
	for i, k := range [][2]string{{"Reference", c.ID}, {"Value", c.Label}, {"Footprint", c.Footprint}, {"CWKind", c.Kind}, {"CWPorts", c.portString()}, {"CWLight", c.Light}, {"CWName", c.Name}} {
		if i > 4 && k[1] == "" {
			continue
		}
		hide := ""
		if i > 0 {
			hide = "(hide yes)"
		}
		w(" (property %q %q (at 0 %d 0) (effects (font (size 1.27 1.27)) %s))\n", k[0], k[1], 5+i*2, hide)
	}
	halfY := 2.54
	for _, pin := range c.Pins {
		if pin.Symbol.X != 0 {
			halfY = max(halfY, math.Abs(pin.Symbol.Y)+1.27)
		}
	}
	halfX := 5.08
	if len(c.Pins) > 3 {
		halfX = 7.62
	}
	if len(c.Glyph) > 0 {
		writeGlyph(out, c, name)
	} else {
		w(" (symbol %q (rectangle (start -%s %s) (end %s -%s) (stroke (width 0.254) (type default)) (fill (type background))))\n", name+"_0_1", fnum(halfX), fnum(halfY), fnum(halfX), fnum(halfY))
	}
	w(" (symbol %q\n", name+"_1_1")
	for _, pin := range c.Pins {
		angle := 0
		length := math.Abs(pin.Symbol.X) - halfX
		if pin.Symbol.X > 0 {
			angle = 180
		}
		if pin.Symbol.X == 0 {
			angle = 90
			length = math.Abs(pin.Symbol.Y) - halfY
			if pin.Symbol.Y < 0 {
				angle = 270
			}
		}
		if len(c.Glyph) > 0 {
			angle, length = lead(c, pin)
		}
		w("  (pin passive line (at %s %s %d) (length %s) (name %q (effects (font (size 1 1)))) (number %q (effects (font (size 1 1)))))\n", fnum(pin.Symbol.X), fnum(-pin.Symbol.Y), angle, fnum(max(.1, length)), pin.Name, pin.Num)
	}
	w(" ))\n")
}
func writeLibrary(p Project, kind string) []byte {
	var out bytes.Buffer
	if kind == "kicad_mod" {
		footprint(&out, p.Parts[0], nil, true)
	} else {
		write(&out, "(kicad_symbol_lib (version 20231120) (generator \"circuit_weave\")\n")
		for _, c := range p.Parts {
			libSymbol(&out, c, true)
		}
		write(&out, ")\n")
	}
	return out.Bytes()
}
func writeSch(p Project, lines []diagramLine) ([]byte, error) {
	var out bytes.Buffer
	w := func(f string, a ...any) { write(&out, f, a...) }
	root := uid("root/" + p.Title)
	w("(kicad_sch (version 20231120) (generator \"circuit_weave\") (uuid %q) (paper \"A4\") %s\n (lib_symbols\n", root, titleBlock(p))
	for _, c := range p.Parts {
		libSymbol(&out, c, false)
	}
	w(" )\n")
	for _, c := range p.Parts {
		if c.SchAngle%90 != 0 {
			return nil, fmt.Errorf("%s: schematic angles must be multiples of 90°", c.ID)
		}
		w(" (symbol (lib_id %q) (at %s %d) (unit 1) (in_bom yes) (on_board yes) (dnp %s) (uuid %q)\n", "CW:CW_"+singleName(c.ID), xy(c.Sch), (360-c.SchAngle%360)%360, map[bool]string{true: "yes", false: "no"}[c.DNP], uid("sym/"+c.ID))
		for i, k := range [][2]string{{"Reference", c.ID}, {"Value", c.Label}, {"Footprint", c.Footprint}, {"CWKind", c.Kind}, {"CWPorts", c.portString()}, {"CWLight", c.Light}, {"CWName", c.Name}} {
			if i > 4 && k[1] == "" {
				continue
			}
			hide := ""
			if i >= 2 {
				hide = "(hide yes)"
			}
			w(" (property %q %q (at %s %s 0) (effects (font (size 1.27 1.27)) %s))\n", k[0], k[1], fnum(c.Sch.X), fnum(c.Sch.Y-float64(5+2*i)), hide)
		}
		for _, pin := range c.Pins {
			w(" (pin %q (uuid %q))\n", pin.Num, uid("pin/"+c.ID+"/"+pin.Num))
		}
		w(" (instances (project \"schematic\" (path %q (reference %q) (unit 1)))))\n", "/"+root, c.ID)
		for _, pin := range c.Pins {
			pos := xy(c.Terminal(pin))
			id := uid("label/" + c.ID + "/" + pin.Num)
			if pin.NC {
				w(" (no_connect (at %s) (uuid %q))\n", pos, id)
			} else if pin.Net != "" {
				if strings.ContainsAny(pin.Net, "\n\r") {
					return nil, fmt.Errorf("invalid label")
				}
				w(" (label %q (at %s 0) (effects (font (size 1.27 1.27)) (justify left bottom)) (uuid %q))\n", pin.Net, pos, id)
			}
		}
	}
	for i, l := range lines {
		w(" (wire (pts (xy %s) (xy %s)) (stroke (width 0) (type default)) (uuid %q))\n", xy(l.a), xy(l.b), uid(fmt.Sprintf("wire/%s/%d", l.net, i)))
	}
	w(" (sheet_instances (path \"/\" (page \"1\"))))\n")
	return out.Bytes(), nil
}
