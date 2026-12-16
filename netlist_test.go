package weave

import (
	"os"
	"strings"
	"testing"
)

func TestZoneAndUserLayer(t *testing.T) {
	raw := `(kicad_pcb (version 20241229)(layers(0 "F.Cu" signal)(2 "B.Cu" signal)(37 "User.3" user))
 (gr_rect(start 0 0)(end 20 20)(layer "Edge.Cuts"))
 (zone(net 0)(layers "F.Cu" "B.Cu" "User.3")(keepout(tracks not_allowed))(polygon(pts(xy 2 2)(xy 6 2)(xy 3 5)))))`
	d, e := Import("test.kicad_pcb", []byte(raw))
	if e != nil || len(d.Project.Zones) != 2 || !d.Project.Zones[0].Keepout || d.Project.Zones[1].Layer != 1 {
		t.Fatal(e, d.Project.Zones)
	}
	if _, e = Import("test.kicad_pcb", []byte(strings.Replace(raw, "\"B.Cu\" \"User.3\"", "\"In7.Cu\" \"User.3\"", 1))); e == nil {
		t.Fatal("missing copper layer dropped silently")
	}
}

func TestNetlistIgnoresOnlyNonElectricalFeatures(t *testing.T) {
	const src = `(kicad_pcb (version 20241229)(layers(0 "F.Cu" signal)(2 "B.Cu" signal))
 (gr_rect(start 0 0)(end 50 30)(layer "Edge.Cuts"))
 (footprint "JST" (at 8 12) (layer "F.Cu")(property "Reference" "J1")
  (pad "1" smd rect(at 0 0)(size 1 1)(layers "F.Cu"))
  (pad "" smd rect(at 0 0)(size 1 1)(layers "F.Paste"))
  (pad "" np_thru_hole circle(at 0 4)(size 1 1)(drill 1)(layers "*.Cu" "*.Mask"))))`
	d, e := Import("pcb.kicad_pcb", []byte(src))
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Project.Parts[0].Pins) != 2 {
		t.Fatal("paste aperture treated as pin")
	}
	q := d.Project.Clone()
	q.Parts[0].Pins = q.Parts[0].Pins[:1]
	merged, e := Merge(d, Document{Project: q, Format: "kicad_sch"})
	if e != nil || len(merged.Project.Parts[0].Pins) != 2 || !merged.Project.Parts[0].Pins[1].Mechanical {
		t.Fatal("mounting hole lost", e)
	}
	d.Project.Parts[0].Pins[1].Mechanical = false
	if _, e = Merge(d, Document{Project: q, Format: "kicad_sch"}); e == nil {
		t.Fatal("lost unmatched electrical terminal")
	}
}
func TestKiCadVerifiedPair(t *testing.T) {
	path := os.Getenv("KICAD_PAIR_ZIP")
	if path == "" {
		t.Skip("provide KiCad ZIP with companion netlist")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	d, e := Import("kit.zip", raw)
	if e != nil {
		t.Fatal(e)
	}
	p := d.Project
	names := map[string]int{}
	for _, c := range p.Parts {
		names[c.Sheet]++
	}
	t.Logf("parts=%d nets=%d tracks=%d vias=%d copper=%d zones=%d pages=%v bytes=%d", len(p.Parts), len(p.Nets()), len(p.Tracks), len(p.Vias), len(p.Layers), len(p.Zones), names, len(raw))
	if len(names) < 2 || len(p.Wires) == 0 || len(p.Layers) != 8 {
		t.Fatal("incomplete hierarchy")
	}
}

func TestNetlistRequiresExactSourceAndEndpoints(t *testing.T) {
	doc := Document{Project: Example("led")}
	root := "board.kicad_sch"
	bad := []string{
		`(export (design(source "different.kicad_sch"))(nets(net(name "GND")(node(ref "D1")(pin "2")))))`,
		`(export (design(source "board.kicad_sch"))(nets(net(name "GND")(node(ref "Unknown")(pin "1")))))`,
		`(export (design(source "board.kicad_sch"))(nets(net(name "GND")(node(ref "D1")(pin "2")))))`,
		`(export (design(source "board.kicad_sch"))(nets(net(name "X")(node(ref "D1")(pin "2")))(net(name "Y")(node(ref "D1")(pin "2")))))`,
	}
	for _, v := range bad {
		net, err := parseS([]byte(v))
		if err != nil {
			t.Fatal(err)
		}
		copyDoc := Document{Project: doc.Project.Clone()}
		if err := copyDoc.applyNetlist(root, net); err == nil {
			t.Fatal("accepted mismatched netlist")
		}
	}
}
