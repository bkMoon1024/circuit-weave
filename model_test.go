package weave

import (
	"encoding/json"
	"math"
	"testing"
)

func TestEdit(t *testing.T) {
	p := Example("led")
	if e := p.Validate(); e != nil {
		t.Fatal(e)
	}
	if got := Check(p); got.Errors != 0 || got.Unrouted != 0 {
		t.Fatal(got)
	}
	base := p.Hash()
	part := p.Part("R1")
	p1, e := Apply(p, Command{Op: "move", ID: "R1", At: Point{X: part.At.X + 3, Y: part.At.Y}})
	if e != nil || p1.Hash() == base || p.Hash() != base || p1.Part("R1").At.X != part.At.X+3 {
		t.Fatal(e, p1)
	}
	if Check(p1).Unrouted == 0 {
		t.Fatal("moving a pad should break physical, not logical, connectivity")
	}
	p2, e := Apply(p1, Command{Op: "route"})
	if e != nil || Check(p2).Unrouted != 0 || len(Compare(p, p2)) != 0 {
		t.Fatal(e, Check(p2))
	}
	for _, cmd := range []Command{
		{Op: "move", ID: "R1", At: Point{X: -1, Y: 5}}, {Op: "move", ID: "absent"},
		{Op: "place", Part: *part}, {Op: "connect", From: "R1.1", To: "missing.1"},
		{Op: "set", ID: "R1", Value: math.NaN()}, {Op: "track", Layer: 100, Net: "GND"},
		{Op: "via", At: Point{X: 3, Y: 5}, Start: 3, End: 1, Net: "GND"}, {Op: "unknown"},
	} {
		q, e := Apply(p, cmd)
		if e == nil || q.Hash() != base || p.Hash() != base {
			t.Fatalf("invalid command %+v: %v", cmd, e)
		}
	}
	b, _ := json.Marshal(p)
	var round Project
	if e = json.Unmarshal(b, &round); e != nil || round.Hash() != base {
		t.Fatal(e)
	}
	locked, e := Apply(p, Command{Op: "lock", ID: "R1", On: true})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Apply(locked, Command{Op: "remove", ID: "R1"}); e == nil {
		t.Fatal("removed locked object")
	}
}
func TestTopology(t *testing.T) {
	p := Example("led")
	q, e := Apply(p, Command{Op: "disconnect", From: "D1.1"})
	if e != nil || len(Compare(p, q)) == 0 || Check(q).Errors == 0 {
		t.Fatal(e, Check(q))
	}
	q, e = Apply(q, Command{Op: "connect", From: "D1.1", To: "R1.2"})
	if e != nil || len(Compare(p, q)) != 0 {
		t.Fatal(e, Compare(p, q))
	}
	q, e = Apply(q, Command{Op: "connect", From: "D1.1", To: "R1.2"})
	if e != nil || len(Compare(p, q)) != 0 {
		t.Fatal("idempotence", e)
	}
}
func TestBoard(t *testing.T) {
	for _, k := range []string{"led", "rc", "timer", "layers", "logic", "divider"} {
		p := Example(k)
		if e := p.Validate(); e != nil {
			t.Fatal(k, e)
		}
		if got := Check(p); got.Errors+got.Unrouted != 0 {
			t.Errorf("%s %+v", k, got)
		}
	}
	p := Example("layers")
	if len(p.Layers) != 4 || len(p.Vias) < 2 {
		t.Fatal(p)
	}
	p.Vias = nil
	if Check(p).Unrouted == 0 {
		t.Fatal("disconnected layer")
	}
}
func FuzzPoint(f *testing.F) {
	f.Add(1.23, -2.7, 90)
	f.Fuzz(func(t *testing.T, x, y float64, angle int) {
		if math.Abs(x) > 5000 || math.Abs(y) > 5000 || !finite(x) || !finite(y) {
			t.Skip()
		}
		p := Point{x, y}
		a := angle % 360
		if p.Distance(p.Rotate(a).Rotate(-a)) > 0.000003 {
			t.Fatal(p)
		}
	})
}
