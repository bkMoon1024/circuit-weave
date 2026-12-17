package weave

import (
	"slices"
	"strings"
	"testing"
)

func TestSourcePourConnectivityAndEdits(t *testing.T) {
	const raw = `(kicad_pcb (version 20240108)
 (layers (0 "F.Cu" signal)(31 "B.Cu" signal))
 (net 1 "GND")(net 2 "A")
 (gr_rect (start 0 0)(end 40 30)(layer "Edge.Cuts"))
 (footprint "A" (layer "F.Cu")(at 5 5)(property "Reference" "J1")
 (pad "1" smd circle (at 0 0)(size .8 .8)(layers "F.Cu")(net 1 "GND")))
 (footprint "B" (layer "F.Cu")(at 30 20)(property "Reference" "J2")
 (pad "1" smd circle (at 0 0)(size .8 .8)(layers "F.Cu")(net 1 "GND")))
 (zone (net 1)(layer "F.Cu")
 (polygon(pts(xy 2 2)(xy 36 2)(xy 36 26)(xy 2 26)))
 (filled_polygon(layer "F.Cu")(pts(xy 3 3)(xy 35 3)(xy 35 25)(xy 3 25)))))`
	load := func(data string) Project {
		d, e := Import("copper.kicad_pcb", []byte(data))
		if e != nil {
			t.Fatal(e)
		}
		return d.Project
	}
	p := load(raw)
	if r := Check(p); r.Unrouted != 0 || r.Errors != 0 || r.Length != 0 {
		t.Error("missing source return plane", r)
	}
	separate := load(strings.Replace(raw, "(xy 35 3)(xy 35 25)(xy 3 25)", "(xy 8 3)(xy 8 8)(xy 3 8)))(filled_polygon(layer \"F.Cu\")(pts(xy 25 18)(xy 35 18)(xy 35 22)(xy 25 22)", 1))
	if Check(separate).Unrouted != 1 {
		t.Fatal("unrelated islands joined")
	}
	other := load(raw)
	other.Parts[1].Pins[0].Net = "A"
	other.Wires = nil
	if !slices.ContainsFunc(Check(other).Issues, func(i Issue) bool { return i.Code == "short" }) {
		t.Error("pad in a foreign pour was not detected")
	}
	moved, e := Apply(p, Command{Op: "move", ID: "J1", At: Point{12, 18}})
	if e != nil || Check(moved).Unrouted != 1 || Check(p).Unrouted != 0 {
		t.Error("copper edits must invalidate only the edited copy", e)
	}
	exported, e := Export(p, "kicad_pcb")
	if e != nil || Check(load(string(exported.Data))).Unrouted != 0 {
		t.Error("lost source pour", e)
	}
}

func TestCustomPadAnchorAndExtension(t *testing.T) {
	const raw = `(kicad_pcb (version 20240108)
 (layers (0 "F.Cu" signal)(31 "B.Cu" signal))
 (net 1 "A")(net 2 "B")
 (gr_rect(start 0 0)(end 40 25)(layer "Edge.Cuts"))
 (footprint "Chip" (layer "F.Cu")(at 8 8)(property "Reference" "U1")
 (pad "1" smd custom (at 0 0)(size .4 1)(layers "F.Cu")(net 1 "A")
 (options (clearance outline)(anchor rect))
 (primitives (gr_circle (center 0 .5)(end .2 .5)(width 0)(fill yes))))
 (pad "2" smd rect (at .7 0)(size .4 1)(layers "F.Cu")(net 2 "B")))
 (segment (start 7.9 8.85)(end 8.1 8.85)(width .35)(layer "F.Cu")(net 2)))`
	d, e := Import("custom.kicad_pcb", []byte(raw))
	if e != nil {
		t.Fatal(e)
	}
	r := Check(d.Project)
	if r.Errors != 1 || !slices.ContainsFunc(r.Issues, func(i Issue) bool { return i.Code == "short" && strings.Contains(i.Message+i.Object, "T1") }) {
		t.Errorf("wrong geometry: %+v", r)
	}
}

func TestCastellationAtOutline(t *testing.T) {
	raw := `(kicad_pcb (version 20240108)(layers (0 "F.Cu" signal)(31 "B.Cu" signal))
 (gr_rect (start 0 0)(end 40 24)(layer "Edge.Cuts"))
 (footprint "Edge" (layer "B.Cu")(at 1 6)(property "Reference" "J1")
 (pad "1" thru_hole rect (at -1 0)(size 1.6 1.6)(drill 1)(property pad_prop_castellated)(layers "*.Cu")(net "IN"))))`
	for _, c := range []struct {
		data   string
		errors int
	}{{raw, 0}, {strings.Replace(raw, "(property pad_prop_castellated)", "", 1), 1}, {strings.Replace(raw, "(at -1 0)", "(at -3 0)", 1), 1}} {
		d, e := Import("edge.kicad_pcb", []byte(c.data))
		if e != nil || Check(d.Project).Errors != c.errors {
			t.Errorf("unexpected half hole: %v %+v", e, Check(d.Project))
		}
	}
}
