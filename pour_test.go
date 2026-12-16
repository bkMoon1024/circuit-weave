package weave

import (
	"reflect"
	"strings"
	"testing"
)

func TestCopperPourConnectivity(t *testing.T) {
	p := Example("led")
	q, e := Apply(p, Command{Op: "unroute", Net: "GND"})
	if e != nil {
		t.Fatal(e)
	}
	if Check(q).Unrouted != 1 {
		t.Fatal("expected an open return path")
	}
	q, e = Apply(q, Command{Op: "zone", Layer: 1, Net: "GND", Points: Rect(2, 2, 60, 36)})
	if e != nil {
		t.Fatal(e)
	}
	if Check(q).Unrouted != 1 {
		t.Fatal("unfilled polygon silently treated as copper")
	}
	filled, e := Apply(q, Command{Op: "refill"})
	if e != nil {
		t.Fatal(e)
	}
	if r := Check(filled); r.Errors != 0 || r.Unrouted != 0 {
		t.Fatal(r)
	}
	if _, e = Simulate(filled, Stimulus{Physical: true, Switches: map[string]bool{"SW1": true}}); e != nil {
		t.Fatal(e)
	}
	again, e := Apply(filled, Command{Op: "refill"})
	if e != nil || !reflect.DeepEqual(again, filled) {
		t.Fatal("unstable pour", e)
	}
	for _, net := range []string{"GND", "SW"} {
		if len(filled.Nets()[net]) != 2 {
			t.Fatal("changed topology")
		}
	}
	modified, e := Apply(filled, Command{Op: "move", ID: "D1", At: Point{33, 30}})
	if e != nil {
		t.Fatal(e)
	}
	if len(modified.Fills) > 0 {
		t.Fatal("stale fill")
	}
	if len(filled.Fills) == 0 {
		t.Fatal("lost history")
	}
	if _, e = Export(filled, "kicad_pcb"); e != nil {
		t.Fatal(e)
	}
}
func TestPourKeepoutAndDisconnectedIslands(t *testing.T) {
	p := Example("led")
	p, _ = Apply(p, Command{Op: "unroute", Net: "GND"})
	p, _ = Apply(p, Command{Op: "zone", Net: "GND", Layer: 1, Points: Rect(2, 2, 60, 36)})
	p, _ = Apply(p, Command{Op: "keepout", Layer: 1, Points: Rect(23, 1, 2, 38)})
	q, e := Apply(p, Command{Op: "refill"})
	if e != nil {
		t.Fatal(e)
	}
	if r := Check(q); r.Unrouted != 1 || r.Errors != 1 {
		t.Fatal("bridge over forbidden area", r)
	}
	for _, f := range q.Fills {
		for _, s := range f.Spans {
			if s.X1 < 24 && s.X2 > 24 {
				t.Fatal("keepout crossed")
			}
		}
	}
	p.Layers[1].Locked = true
	if _, e = Apply(p, Command{Op: "refill"}); e == nil || !strings.Contains(e.Error(), "锁定") {
		t.Fatal("locked copper")
	}
}
