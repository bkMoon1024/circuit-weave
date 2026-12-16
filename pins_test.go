package weave

import (
	"math"
	"strings"
	"testing"
)

func TestPinMapFollowsNames(t *testing.T) {
	p := Example("led")
	led := p.Part("D1")
	led.Pins[0].Num = "2"
	led.Pins[1].Num = "1"
	s, e := Simulate(p, Stimulus{Switches: map[string]bool{"SW1": true}})
	if e != nil || math.Abs(s.Current["D1"]-3./330) > .00001 {
		t.Fatal("anode mapping", s.Current, e)
	}
	led.Pins[1].Name = "A"
	if _, e := Simulate(p, Stimulus{}); e == nil {
		t.Fatal("ambiguous polarity")
	}
}
func TestNetAndPartIdentity(t *testing.T) {
	p := Example("layers")
	part := p.Part("D1")
	part.Lands = []Pin{{Num: "1", Offset: Point{1, 2}, Width: 1.2, Height: 1.6}}
	q, e := Apply(p, Command{Op: "rename-part", ID: "D1", Label: "D9"})
	if e != nil || q.Pin("D9.1") == nil || q.Pin("D9.1").Net != "LED" || q.Pin("D1.1") != nil {
		t.Fatal("rename", e)
	}
	before := q.Hash()
	if _, e := Apply(q, Command{Op: "rename-part", ID: "D9", Label: "R1"}); e == nil || q.Hash() != before {
		t.Fatal("duplicate reference")
	}
	if _, e := Apply(q, Command{Op: "rename", From: "LED", Net: "GND"}); e == nil {
		t.Fatal("renaming silently merged nets")
	}
	if _, e := Apply(q, Command{Op: "rename", From: "INVALID_NET", Net: "TEST"}); e == nil {
		t.Fatal("unknown network")
	}
}
func TestModelGuards(t *testing.T) {
	p := Example("led")
	p.Part("R1").Model = "missing"
	if _, e := Simulate(p, Stimulus{}); e == nil {
		t.Fatal("unknown model")
	}
	p = Example("led")
	p.Part("R1").Model = ""
	if _, e := Simulate(p, Stimulus{}); e == nil {
		t.Fatal("missing model")
	}
	q := Example("bank")
	q.Part("R1").Lands = []Pin{{Num: "2", Offset: Point{10, 10}, Width: 1, Height: 1}}
	c := Command{Op: "place", Part: *q.Part("R1")}
	t1 := Start(New("board"))
	if e := t1.Record("student", "placed", c, nil); e != nil {
		t.Fatal(e)
	}
	c.Part.Lands[0].Width = 5
	if t1.Verify() != nil || t1.Steps[1].Command.Part.Lands[0].Width != 1 {
		t.Fatal("command aliased")
	}
	if o, e := Export(q, "kicad_pcb"); e != nil || strings.Count(string(o.Data), `(pad "2"`) < 26 {
		t.Fatal("missing physical pads", e)
	}
}
