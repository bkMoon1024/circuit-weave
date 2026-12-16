package weave

import (
	"math"
	"strings"
	"testing"
)

func TestKeepSilkscreen(t *testing.T) {
	raw := `(kicad_pcb (version 20240108)
 (layers (0 "F.Cu" signal)(31 "B.Cu" signal))
 (net 1 "OUT")
 (gr_rect (start 0 0)(end 40 30)(layer "Edge.Cuts"))
 (gr_text "LAB A" (at 7 5 0) (layer "F.SilkS")(effects(font(size 1 1)(thickness 0.12))))
 (gr_line (start 3 3)(end 31 3)(stroke(width 0.18)(type default))(layer "B.SilkS"))
 (footprint "Test:SMD" (layer "F.Cu") (at 14 15 90)
 (property "Reference" "R1" (at 1 -2 0)(layer "F.SilkS"))
 (property "Value" "220")
 (fp_line (start -1 -1)(end 1 -1)(stroke(width 0.12)(type default))(layer "F.SilkS"))
 (fp_arc (start 1 -1)(mid 2 0)(end 1 1)(stroke(width 0.12)(type default))(layer "F.SilkS"))
 (fp_circle (center -.5 0)(end -.2 0)(stroke(width 0.15)(type default))(layer "F.SilkS"))
 (pad "1" smd rect (at -1.3 0 90)(size 1 1.3)(layers "F.Cu")(net 1 "OUT"))
 (pad "2" smd rect (at 1.3 0 90)(size 1 1.3)(layers "F.Cu"))
 ))`
	doc, e := Import("sample.kicad_pcb", []byte(raw))
	if e != nil {
		t.Fatal(e)
	}
	p := doc.Project
	if len(p.Silk) != 2 || len(p.Parts[0].Silk) != 4 || p.Silk[0].Text != "LAB A" || !p.Silk[1].Bottom {
		t.Fatal(p)
	}
	if p.Parts[0].Silk[0].Text != "R1" || p.Parts[0].Silk[0].Points[0] != (Point{1, -2}) {
		t.Fatal(p.Parts[0].Silk)
	}
	for _, format := range []string{"kicad_pcb", "easyeda_pcb"} {
		file, e := Export(p, format)
		if e != nil {
			t.Fatal(e)
		}
		round, e := Import(file.Name, file.Data)
		if e != nil {
			t.Fatal(e)
		}
		got := round.Project
		if len(got.Silk) != 2 || got.Silk[0].Text != "LAB A" || len(got.Parts[0].Silk) < 4 {
			t.Fatal(format, got.Silk, got.Parts[0].Silk)
		}
		if math.Abs(got.Parts[0].Silk[1].Width-.12) > .000002 {
			t.Fatal(format, got.Parts[0].Silk)
		}
	}
	if !strings.Contains(string(encodeKicad(t, p)), "fp_line") {
		t.Fatal("discarded footprint outline")
	}
}
func encodeKicad(t *testing.T, p Project) []byte {
	t.Helper()
	f, e := Export(p, "kicad_pcb")
	if e != nil {
		t.Fatal(e)
	}
	return f.Data
}
