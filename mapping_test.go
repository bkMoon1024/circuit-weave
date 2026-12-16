package weave

import (
	"strings"
	"testing"
)

func TestMultipleLands(t *testing.T) {
	const raw = `(kicad_pcb (version 20240108)
 (layers (0 "F.Cu" signal)(31 "B.Cu" signal))
 (net 1 "GND")(net 2 "A")
 (gr_rect (start 0 0)(end 50 35)(layer "Edge.Cuts"))
 (footprint "Shield" (layer "F.Cu") (at 10 12)
 (property "Reference" "J1")
 (pad "MP" smd rect (at 0 -4 90)(size 1.5 2.5)(layers "F.Cu")(net 1 "GND"))
 (pad "MP" smd rect (at 0 4)(size 2 2)(layers "F.Cu")(net 1 "GND"))
 (pad "1" thru_hole circle (at 6 0)(size 2 2)(drill 1)(layers "*.Cu")(net 2 "A")))
 (footprint "Ground" (layer "F.Cu")(at 23 8)(property "Reference" "J2")
 (pad "1" smd circle (at 0 0)(size 2 2)(layers "F.Cu")(net 1 "GND")))
 (segment (start 10 8)(end 23 8)(width 0.5)(layer "F.Cu")(net 1)))`
	doc, e := Import("group.kicad_pcb", []byte(raw))
	if e != nil {
		t.Fatal(e)
	}
	p := doc.Project
	if len(p.Nets()["GND"]) != 2 || len(p.Part("J1").Pins) != 2 {
		t.Fatal("duplicate logical endpoint")
	}
	if r := Check(p); r.Unrouted != 1 {
		t.Fatal("missed unconnected land", r)
	}
	if _, e = Import("x.kicad_pcb", []byte(strings.Replace(raw, "(layers \"F.Cu\")(net 1 \"GND\")", "(layers \"F.Cu\")(net 2 \"A\")", 1))); e == nil {
		t.Fatal("shorted duplicate should be diagnosed")
	}
	for _, format := range []string{"kicad_pcb", "easyeda_pcb"} {
		f, e := Export(p, format)
		if e != nil {
			t.Fatal(e)
		}
		d, e := Import(f.Name, f.Data)
		if e != nil {
			t.Fatal(e)
		}
		if len(Compare(p, d.Project)) > 0 || Check(d.Project).Unrouted != 1 {
			t.Fatal("lost pad", format)
		}
	}
	q, e := Apply(p, Command{Op: "route"})
	if e != nil || Check(q).Unrouted != 0 {
		t.Fatal(e, Check(q))
	}
}
func TestUnitMerge(t *testing.T) {
	const sch = `(kicad_sch (version 20231120)
 (lib_symbols(symbol "Dual"
 (symbol "Dual_1_1"(pin passive line (at 0 0 0)(name "A")(number "1")))
 (symbol "Dual_2_1"(pin passive line (at 0 0 0)(name "B")(number "2")))))
 (symbol(lib_id "Dual")(at 10 10 0)(unit 1)(property "Reference" "U1")(property "Value" "Dual"))
 (symbol(lib_id "Dual")(at 30 10 90)(unit 2)(property "Reference" "U1")(property "Value" "Dual"))
 (label "A"(at 10 10 0))(label "B"(at 30 10 0)))`
	d, e := Import("dual.kicad_sch", []byte(sch))
	if e != nil {
		t.Fatal(e)
	}
	p := d.Project
	if len(p.Parts) != 1 || len(p.Parts[0].Pins) != 2 || p.Pin("U1.2").Net != "B" || p.Pin("U1.1").Net != "A" {
		t.Fatal(p)
	}
	if _, e = Import("dual.kicad_sch", []byte(strings.Replace(sch, "(unit 2)", "(unit 1)", 1))); e == nil {
		t.Fatal("duplicate symbol unit")
	}
}
