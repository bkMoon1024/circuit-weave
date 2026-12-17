package weave

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestKiCadPadClearances(t *testing.T) {
	source := `(kicad_pcb (version 20240108)
 (layers (0 "F.Cu" signal)(31 "B.Cu" signal))
 (net 1 "A")(net 2 "B")
 (gr_rect (start 0 0)(end 48 28)(layer "Edge.Cuts"))
 (footprint "SOIC" (layer "F.Cu") (at 10 12)
 (property "Reference" "J1")
 (pad "1" smd roundrect (at 0 0)(size 2 .4)(layers "F.Cu")(roundrect_rratio 0.25)(net 1 "A"))
 (pad "2" smd rect (at 0 .8)(size 2 .4)(layers "F.Cu")(net 2 "B"))
 (pad "3" smd oval (at 0 1.6)(size 2 .4)(layers "F.Cu")(net 1 "A")))
 (footprint "Edge" (layer "F.Cu")(at .3 21)(property "Reference" "J2")
 (pad "1" thru_hole circle (at 0 0)(size 1.4 1.4)(drill 1)(property pad_prop_castellated)(layers "*.Cu")(net 2 "B"))))`
	d, err := Import("fine.kicad_pcb", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	p := d.Project
	for _, angle := range []int{0, 30, 60, 90, 180, 270} {
		p.Part("J1").Angle = angle
		r := Check(p)
		if r.Errors != 2 || r.Unrouted != 2 {
			t.Errorf("fine pitch or edge errors at %d: %+v", angle, r)
		}
		if r.Length != 0 {
			t.Fatal("pad length was counted as routing")
		}
	}
	p.Part("J1").Angle = 0
	for _, dY := range []float64{.59, .4, .3} {
		q := p.Clone()
		q.Part("J1").Pins[1].Offset.Y = dY
		want := "short"
		if dY > .4 {
			want = "clearance"
		}
		if !slices.ContainsFunc(Check(q).Issues, func(e Issue) bool { return e.Code == want }) {
			t.Error(want, dY)
		}
	}
	q := p.Clone()
	q.Part("J2").At.X = -2
	if !slices.ContainsFunc(Check(q).Issues, func(e Issue) bool { return e.Code == "edge" }) {
		t.Fatal("decorated pad allowed off board")
	}
	exported, err := Export(p, "kicad_pcb")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"pad_prop_castellated", "roundrect_rratio 0.25"} {
		if !strings.Contains(string(exported.Data), word) {
			t.Error("lost", word)
		}
	}
	d, err = Import(exported.Name, exported.Data)
	if err != nil || Check(d.Project).Errors != 2 {
		t.Fatal("round trip", err)
	}
}
func TestDiagnosticCapKeepsErrors(t *testing.T) {
	p := Example("led")
	for i := 0; i < 300; i++ {
		p.Zones = append(p.Zones, Zone{ID: fmt.Sprint("Z", i), Net: "GND", Points: Rect(0, 0, 5, 5)})
	}
	p.Tracks[0].Points[0].X = -5
	r := Check(p)
	if len(r.Issues) > 256 || r.Errors == 0 || !slices.ContainsFunc(r.Issues, func(i Issue) bool { return i.Code == "edge" }) {
		t.Fatal("errors hidden behind zone warnings")
	}
}
func TestPadAgainstTrack(t *testing.T) {
	p := New("Geometry")
	part := Make("resistor", "R1", Point{12, 12})
	pin := &part.Pins[0]
	pin.Offset = Point{}
	pin.Shape = "rect"
	pin.Width = 4
	pin.Height = 1
	pin.Hole = 0
	pin.Net = "signal"
	part.Pins[1].NC = true
	p.Parts = []Part{part}
	p.Tracks = []Track{{ID: "T", Layer: 0, Net: "sense", Width: .35, Points: []Point{{9, 13}, {15, 13}}}}
	if r := Check(p); r.Errors != 0 || math.Abs(r.Length-6) > 1e-8 {
		t.Error("spurious collision", r)
	}
	p.Parts[0].Pins[0].Angle = 90
	if r := Check(p); !slices.ContainsFunc(r.Issues, func(i Issue) bool { return i.Code == "short" }) {
		t.Error("rotated pad did not touch", r)
	}
}
