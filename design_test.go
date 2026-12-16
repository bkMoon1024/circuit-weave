package weave

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestBoardToSchematicAndBack(t *testing.T) {
	for _, l := range Lessons() {
		if l.Key == "bank" {
			continue
		}
		p := Example(l.Key)
		doc, err := Export(p, "kicad_pcb")
		if err != nil {
			t.Fatal(err)
		}
		imp, err := Import(doc.Name, doc.Data)
		if err != nil {
			t.Fatal(err)
		}
		recovered, err := Reconstruct(imp.Project, p.BOM())
		if err != nil || len(Compare(p, recovered.Project)) != 0 || len(recovered.Groups) == 0 || len(recovered.Unknown) > 0 {
			t.Fatal(l.Key, "rebuild", err, recovered.Unknown)
		}
		k, err := Export(recovered.Project, "kicad_sch")
		if err != nil {
			t.Fatal(err)
		}
		sch, err := Import(k.Name, k.Data)
		if err != nil || len(Compare(p, sch.Project)) > 0 {
			t.Fatal(l.Key, "mismatch", err)
		}
		for _, alt := range []bool{false, true} {
			q := sch.Project
			q.Part("V1").Locked = true
			initial := q.Part("V1").At
			v, e := Optimize(q, alt)
			if e != nil || v.Project.Part("V1").At != initial || v.Report.Errors != 0 || len(Compare(p, v.Project)) != 0 || v.Trials < 1 {
				t.Fatal(l.Key, alt, "optimization", e, v.Report)
			}
			if v.Project.Rules != q.Rules || !slices.Equal(v.Project.Outline, q.Outline) {
				t.Fatal("changed board constraints")
			}
		}
	}
}
func TestDesignEvidence(t *testing.T) {
	p := Example("led")
	q, e := Reconstruct(p, []BOMItem{{ID: "R1", Value: "1k", Quantity: 1}})
	if e != nil || len(q.Unknown) == 0 || q.Ready {
		t.Fatal("missing BOM data")
	}
	p.Part("SW1").Pins[0].Net = ""
	q, e = Reconstruct(p, p.BOM())
	if e != nil || q.Ready || len(q.Unknown) < 1 || q.Project.Pin("SW1.1").Net != "" {
		t.Fatal("invented connection")
	}
	empty := New("empty")
	if _, e := Reconstruct(empty, nil); e == nil {
		t.Fatal("no source")
	}
	if _, e := Optimize(empty, false); e == nil {
		t.Fatal("no source")
	}
	invalid := Example("led")
	invalid.Part("V1").Locked = true
	invalid.Part("V1").At = Point{-100, -100}
	if _, e := Optimize(invalid, true); e == nil || !strings.Contains(e.Error(), "固定") {
		t.Fatal("locked outside", e)
	}
	if math.IsNaN(Check(p).Length) {
		t.Fatal("invalid length")
	}
}
