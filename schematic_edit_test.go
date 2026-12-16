package weave

import (
	"encoding/json"
	"testing"
)

func TestSchematicPlacementHasDistinctBoardPosition(t *testing.T) {
	p := Example("led")
	c := Command{}
	if err := json.Unmarshal([]byte(`{"op":"place","view":"sch","sheet":"/CH2","part":{"kind":"resistor","id":"R8"},"id":"R8","at":{"x":225.5,"y":132.5}}`), &c); err != nil {
		t.Fatal(err)
	}
	q, err := Apply(p, c)
	if err != nil {
		t.Fatal(err)
	}
	placed := q.Part("R8")
	if placed == nil || placed.Sch != c.At || placed.Sheet != "/CH2" || !placementOK(q, *placed, p.Parts) {
		t.Fatal("incorrect position or sheet", placed)
	}
	if r, e := Apply(p, c); e != nil || r.Hash() != q.Hash() {
		t.Fatal("nondeterministic placement")
	}
	c.View = "pcb"
	if _, e := Apply(p, c); e == nil {
		t.Fatal("PCB accepted off-board component")
	}
	c.View = "sch"
	p.Layers[0].Locked = true
	if r, e := Apply(p, c); e == nil || r.Hash() != p.Hash() {
		t.Fatal("locked layer")
	}
}
func TestSchematicEditsKeepElbowsOrthogonal(t *testing.T) {
	p := Example("led")
	r, err := Reconstruct(p, p.BOM())
	if err != nil {
		t.Fatal(err)
	}
	tr := Start(r.Project)
	for _, cmd := range []Command{{Op: "move", ID: "V1", View: "sch", At: Point{50, 37}}, {Op: "rotate", ID: "D1", View: "sch", Angle: 90}} {
		if err := tr.Record("student", "修改", cmd, nil); err != nil {
			t.Fatal(err)
		}
		q := tr.Head()
		if len(Compare(q, p)) > 0 || q.Part("V1").At != p.Part("V1").At {
			t.Fatal("changed physical design")
		}
		for _, w := range q.Wires {
			if w.Named || len(w.Points) == 0 {
				continue
			}
			point := func(ref string) Point {
				for _, c := range q.Parts {
					for _, pin := range c.Pins {
						if c.ID+"."+pin.Num == ref {
							return c.Terminal(pin)
						}
					}
				}
				t.Fatal(ref)
				return Point{}
			}
			a, b := point(w.From), point(w.To)
			u, v := w.Points[0], w.Points[len(w.Points)-1]
			if a.X != u.X && a.Y != u.Y || b.X != v.X && b.Y != v.Y {
				t.Fatal("stale wire end", cmd.Op, w)
			}
		}
	}
	for range 2 {
		if e := tr.Record("student", "撤销", Command{Op: "undo"}, nil); e != nil {
			t.Fatal(e)
		}
	}
	if tr.Head().Hash() != r.Project.Hash() {
		t.Fatal("undo changed earlier schematic")
	}
}
