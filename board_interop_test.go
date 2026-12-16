package weave

import (
	"strings"
	"testing"
)

func TestMixedBoundary(t *testing.T) {
	src := `(kicad_pcb(version 20240108)
 (footprint "Edge" (layer "F.Cu")(at 0 0)
   (property "Reference" "J1")
   (fp_line(start 0 0)(end 50 0)(layer "Edge.Cuts"))
   (pad "MP" smd rect (size 1 1)(at 4 4)(net 1 "unconnected-(J1-MP)") (pintype "passive+no_connect"))
   (pad "MP" smd rect (size 1 1)(at 4 8)(net 2 "unconnected-(J1-MP)_1") (pintype "passive+no_connect")))
 (gr_line(start 50 0)(end 50 30)(layer "Edge.Cuts"))
 (gr_line(start 50 30)(end 0 30)(layer "Edge.Cuts"))
 (gr_line(start 0 30)(end 0 0)(layer "Edge.Cuts"))
 (gr_text "two\nlines"(at 4 7)(layer "F.SilkS"))
 (zone (net 0)(net_name "") (layers "F.Cu" "B.Cu")
   (keepout (tracks not_allowed)(vias not_allowed))
   (polygon(pts(xy 2 2)(xy 6 2)(xy 6 6)(xy 2 6)))))`
	d, e := Import("pcb.kicad_pcb", []byte(src))
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Project.Zones) != 2 || len(d.Project.Outline) != 4 || !d.Project.Pin("J1.MP").NC || d.Project.Silk[0].Text != "two\nlines" {
		t.Fatal(d)
	}
	for _, in := range []string{strings.Replace(src, "(layers \"F.Cu\" \"B.Cu\")", "(layers \"F.Cu\" \"bad.Cu\")", 1), strings.Replace(src, "(end 50 0)", "(end 46 0)", 1)} {
		if _, e := Import("bad.kicad_pcb", []byte(in)); e == nil {
			t.Error("ignored invalid board geometry")
		}
	}
}
