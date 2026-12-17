package weave

import (
	"encoding/json"
	"testing"
)

func TestCompactConstruction(t *testing.T) {
	p := Example("layers")
	p.Parts[0].Name = "直流电源"
	b := NewBuilder(p)
	if e := b.Add("Board", "Outline", "Set the outline", Command{Op: "outline"}); e != nil {
		t.Fatal(e)
	}
	if e := b.Add("Board", "Stack", "Set the stack", Command{Op: "layers"}); e != nil {
		t.Fatal(e)
	}
	if e := b.Add("Board", "Rules", "Set the rules", Command{Op: "rules"}); e != nil {
		t.Fatal(e)
	}
	if e := b.Add("Board", "Trace", "Unknown net", Command{Op: "track", ID: p.Tracks[0].ID, Net: p.Tracks[0].Net}, 0); e == nil {
		t.Fatal("early copper accepted")
	}
	for i, c := range p.Parts {
		if e := b.Add("Parts", "Place "+c.ID, c.Label, Command{Op: "place", ID: c.ID}, i); e != nil {
			t.Fatal(e)
		}
	}
	for _, name := range keys(p.Nets()) {
		if e := b.Add("Nets", "Define "+name, "name network", Command{Op: "net", Net: name}); e != nil {
			t.Fatal(e)
		}
	}
	for i, w := range p.Wires {
		if e := b.Add("Nets", "Wire "+w.From, w.To, Command{Op: "wire", From: w.From, To: w.To, Net: p.Pin(w.From).Net}, i); e != nil {
			t.Fatal(e)
		}
	}
	for i, v := range p.Vias {
		if e := b.Add("Routes", "Via "+v.ID, "drill", Command{Op: "via", ID: v.ID, Net: v.Net}, i); e != nil {
			t.Fatal(e)
		}
	}
	for i, r := range p.Tracks {
		if e := b.Add("Routes", "Route "+r.ID, "trace", Command{Op: "track", ID: r.ID, Net: r.Net, Layer: r.Layer}, i); e != nil {
			t.Fatal(e)
		}
	}
	for i := range p.Cutouts {
		if e := b.Add("Board", "Hole", "Mechanical opening", Command{Op: "cutout"}, i); e != nil {
			t.Fatal(e)
		}
	}
	if len(p.Silk) > 0 {
		if e := b.Add("Board", "Silk", "Markings", Command{Op: "silk"}); e != nil {
			t.Fatal(e)
		}
	}
	tape, e := b.Finish()
	if e != nil {
		t.Fatal(e)
	}
	if tape.Head().Hash() != p.Hash() || len(tape.States) != 2 || tape.Verify() != nil {
		t.Fatal("unexpected completed state")
	}
	first, e := tape.At(4)
	if e != nil || len(first.Parts) != 1 || len(first.Nets()) != 0 || first.Parts[0].Name != "直流电源" {
		t.Fatal("bad intermediate placement", e)
	}
	first.Parts[0].Pins[0].Net = "changed"
	again, _ := tape.At(4)
	if len(again.Nets()) != 0 {
		t.Fatal("mutable replay")
	}
	if _, e = tape.At(-1); e == nil {
		t.Fatal("negative index")
	}
	if _, e = tape.At(len(tape.Steps)); e == nil {
		t.Fatal("step past end")
	}
	before := len(tape.Steps)
	if e = tape.Record("student", "write", Command{Op: "check"}, nil); e == nil || len(tape.Steps) != before {
		t.Fatal("construction must stay read-only")
	}
	data, e := json.Marshal(tape)
	if e != nil {
		t.Fatal(e)
	}
	for i, mutate := range []func(*Tape){
		func(t *Tape) { t.Steps[0].Command.Op = "move" },
		func(t *Tape) { t.Steps[4].Command.At.X += 2 },
		func(t *Tape) { t.Steps[1].Command.Points = []Point{{1, 2}} },
		func(t *Tape) { t.Steps[t.Build.Vias[0]].Command.Hole += 1 },
		func(t *Tape) { t.Steps[t.Build.Tracks[0]].Command.Points = []Point{{0, 0}, {500, 500}} },
		func(t *Tape) { t.Steps[t.Build.Tracks[0]].Command.Width = 44 },
		func(t *Tape) { t.Steps[4].Report = &Report{} },
		func(t *Tape) { t.Steps[4].Actor = "student" },
		func(t *Tape) { t.Build.Parts[0] = 999999 },
		func(t *Tape) { t.Build.Tracks = nil },
		func(t *Tape) { t.Build.Vias[0] = 1 },
		func(t *Tape) { t.Steps[4].Hash = t.Steps[5].Hash },
		func(t *Tape) { t.Steps[4].Command.ID = "X" },
		func(t *Tape) { delete(t.Build.Nets, "GND") },
		func(t *Tape) { t.Build.Layers = 0 },
	} {
		var bad Tape
		if e = json.Unmarshal(data, &bad); e != nil {
			t.Fatal(e)
		}
		mutate(&bad)
		if bad.Verify() == nil {
			t.Error("bad schedule accepted", i)
		}
	}
}
