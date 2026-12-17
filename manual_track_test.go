package weave

import (
	"math"
	"testing"
)

func TestTrackFromPhysicalContacts(t *testing.T) {
	p := New("empty")
	p.Parts = []Part{Make("resistor", "R1", Point{14, 16}), Make("resistor", "R2", Point{40, 22})}
	from := p.Parts[0].Pad(p.Parts[0].Pins[1])
	to := p.Parts[1].Pad(p.Parts[1].Pins[0])
	cmd := Command{Op: "track", View: "pcb", From: "R1.2", To: "R2.1", Points: []Point{from, to}}
	q, e := Apply(p, cmd)
	if e != nil {
		t.Fatal("dragging unassigned pads must connect and route atomically:", e)
	}
	track := q.Tracks[0]
	if track.Net == "" || track.Net != q.Pin(cmd.From).Net || track.Net != q.Pin(cmd.To).Net || len(q.Wires) != 1 || track.Points[0] != from || track.Points[len(track.Points)-1] != to {
		t.Fatalf("wrong endpoints %+v", track)
	}
	if p.Pin(cmd.From).Net != "" || len(p.Tracks) != 0 || len(p.Wires) != 0 {
		t.Fatal("source mutation")
	}
	for i, v := range track.Points[1:] {
		d := v.Sub(track.Points[i])
		if d.X != 0 && d.Y != 0 && math.Abs(math.Abs(d.X)-math.Abs(d.Y)) > 1e-6 {
			t.Fatal("nonstandard bend")
		}
	}
	q2, e := Apply(q, cmd)
	if e != nil || q2.Hash() != q.Hash() {
		t.Fatal("duplicate drag", e)
	}
	reverse := Command{Op: "track", View: "pcb", From: cmd.To, To: cmd.From, Points: []Point{to, from}}
	if same, e := Apply(q, reverse); e != nil || len(same.Tracks) != 1 {
		t.Fatal("duplicate reversed copper", e)
	}
	for _, bad := range []Command{
		{Op: "track", Net: track.Net, From: "R1.2", To: "R1.2", Points: []Point{from, to}},
		{Op: "track", Net: track.Net, From: "R1.2", To: "R2.1", Points: []Point{{4, 4}, to}},
		{Op: "track", Net: track.Net, From: "R1.2", To: "R2.1", Layer: 9, Points: []Point{from, to}},
		{Op: "track", Net: track.Net, From: "R1.2", To: "R2.1", Points: []Point{from}},
		{Op: "track", From: "invalid", To: "R2.1", Points: []Point{from, to}},
	} {
		if v, e := Apply(q, bad); e == nil || v.Hash() != q.Hash() {
			t.Error("bad route accepted", bad.From, bad.To, bad.Layer, len(bad.Points))
		}
	}
	for _, setup := range []func(*Project){
		func(p *Project) { p.Pin("R1.2").Net = "VCC"; p.Pin("R2.1").Net = "GND" },
		func(p *Project) { p.Pin("R1.2").NC = true },
		func(p *Project) { p.Layers[0].Locked = true },
		func(p *Project) { p.Part("R2").Bottom = true; p.Pin("R2.1").Hole = 0 },
		func(p *Project) { p.Part("R2").Locked = true },
	} {
		start := p.Clone()
		setup(&start)
		if end, e := Apply(start, cmd); e == nil || end.Hash() != start.Hash() {
			t.Error("bad endpoint accepted")
		}
	}
	tape := Start(p)
	if err := tape.Record("student", "route", cmd, nil); err != nil {
		t.Fatal(err)
	}
	if tape.Steps[1].Command.Net != track.Net || len(tape.Steps[1].Command.Points) != len(track.Points) {
		t.Fatal("replay lost real path")
	}
	if e = tape.Record("student", "undo", Command{Op: "undo"}, nil); e != nil || tape.Head().Hash() != p.Hash() {
		t.Fatal("undo left generated net")
	}
	if e = tape.Record("student", "redo", Command{Op: "redo"}, nil); e != nil || tape.Head().Hash() != q.Hash() {
		t.Fatal("redo")
	}
}
