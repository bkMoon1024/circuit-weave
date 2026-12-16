package weave

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRecordingOwnsInputs(t *testing.T) {
	p := Example("led")
	tape := Start(p)
	in := Stimulus{Switches: map[string]bool{"SW1": true}}
	if e := tape.Record("student", "measure", Command{Op: "simulate"}, &in); e != nil {
		t.Fatal(e)
	}
	in.Switches["SW1"] = false
	if !tape.Steps[1].Stimulus.Switches["SW1"] {
		t.Fatal("external mutation rewrote saved measurement")
	}
	before := tape.Steps[1].Solution.Current["D1"]
	fork, _ := tape.Prefix(1)
	fork.Steps[1].Solution.Current["D1"] = 0
	if tape.Steps[1].Solution.Current["D1"] != before {
		t.Fatal("fork rewrote evidence")
	}
	fork.States[tape.Steps[0].Hash].Parts[0].ID = "bad"
	if e := tape.Verify(); e != nil {
		t.Fatal("fork shares mutable graph", e)
	}
}
func TestBoardRobustness(t *testing.T) {
	p := Example("led")
	for _, pts := range [][]Point{{{0, 0}, {30, 30}, {0, 30}, {30, 0}}, {{0, 0}, {1, 1}, {12, 12}}, {{0, 0}, {1, 2}, {1, 2}}} {
		if _, e := Apply(p, Command{Op: "outline", Points: pts}); e == nil {
			t.Fatal("invalid polygon", pts)
		}
	}
	if _, e := Apply(p, Command{Op: "cutout", Points: Rect(60, 38, 10, 10)}); e == nil {
		t.Fatal("cutout outside board")
	}
	p.Layers[0].Locked = true
	if _, e := Apply(p, Command{Op: "move", ID: "R1", At: Point{34, 23}}); e == nil {
		t.Fatal("moved on locked layer")
	}
	if _, e := Apply(p, Command{Op: "move", ID: "R1", View: "sch", At: Point{34, 23}}); e != nil {
		t.Fatal("locked board blocked independent sheet", e)
	}
}
func TestStateEncoding(t *testing.T) {
	p := Example("led")
	p.Part("R1").Angle = -90
	for _, s := range []string{"0.0000001", "1e-7", "-0.0"} {
		var scalar float64
		if e := json.Unmarshal([]byte(s), &scalar); e != nil {
			t.Fatal(e)
		}
		p.Part("V1").Value = scalar
		if scalar == 0 {
			clone := p.Clone()
			clone.Part("V1").Value = 0
			if clone.Hash() != p.Hash() {
				t.Fatal("negative zero cannot survive jsonb")
			}
		}
	}
}
func TestImportedBehavior(t *testing.T) {
	p := Example("led")
	p.Part("R1").Label = "unknown"
	p.Part("R1").Model = ""
	p.Part("R1").Value = 0
	if _, e := Simulate(p, Stimulus{}); e == nil {
		t.Fatal("unknown value approximated")
	}
	p = Example("led")
	p.Part("D1").Pins[0], p.Part("D1").Pins[1] = p.Part("D1").Pins[1], p.Part("D1").Pins[0]
	sol, e := Simulate(p, Stimulus{Switches: map[string]bool{"SW1": true}})
	if e != nil || sol.Current["D1"] < .009 {
		t.Fatal("pin ordering changed physics", sol.Current, e)
	}
	p.Part("D1").Pins[0].Num = "X"
	if _, e = Simulate(p, Stimulus{}); e == nil {
		t.Fatal("unknown pin map")
	}
}
func TestBOMConflict(t *testing.T) {
	p := Example("led")
	items := p.BOM()
	if len(MatchBOM(p, items)) > 0 {
		t.Fatal("generated BOM differs")
	}
	if len(MatchBOM(p, nil)) != len(p.Parts) {
		t.Fatal("missing references")
	}
	items[0].Quantity = 0
	items[1].Footprint = "wrong"
	items = append(items, items[0])
	if len(MatchBOM(p, items)) < 3 {
		t.Fatal("incomplete discrepancy report")
	}
	for _, s := range []string{"330 Ω", "4.7kΩ", "10 μF", "2.2uF", "1e-6F"} {
		if _, ok := ParseValue(s); !ok {
			t.Error(s)
		}
	}
	for _, s := range []string{"", "-", "10kV/high", "0Ω" + strings.Repeat("x", 100)} {
		if _, ok := ParseValue(s); ok {
			t.Error(s)
		}
	}
}
