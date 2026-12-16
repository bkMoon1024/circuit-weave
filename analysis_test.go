package weave

import (
	"strings"
	"testing"
)

func TestStepReportShape(t *testing.T) {
	tape := Start(Example("led"))
	if err := tape.Record("agent", "review", Command{Op: "reply"}, nil); err != nil {
		t.Fatal(err)
	}
	a := &Analysis{Kind: "bom", Title: "BOM", Summary: "checked", Columns: []string{"Ref", "Mark"}, Rows: []Finding{{Ref: "R1", Status: "changed", Cells: []string{"330"}}}}
	tape.Steps[1].Analysis = a
	if err := tape.Verify(); err != nil {
		t.Fatal(err)
	}
	copyTape, e := tape.Prefix(1)
	if e != nil {
		t.Fatal(e)
	}
	copyTape.Steps[1].Analysis.Rows[0].Cells[0] = "470"
	if a.Rows[0].Cells[0] != "330" {
		t.Fatal("report mutated by fork")
	}
	for _, change := range []func(*Analysis){
		func(x *Analysis) { x.Rows = nil }, func(x *Analysis) { x.Columns = nil },
		func(x *Analysis) { x.Rows[0].Cells = append(x.Rows[0].Cells, "extra") },
		func(x *Analysis) { x.Rows[0].Cells = []string{} },
		func(x *Analysis) { x.Title = "" }, func(x *Analysis) { x.Kind = "" },
		func(x *Analysis) { x.Columns = make([]string, 130) },
	} {
		v := a.Clone()
		change(v)
		tape.Steps[1].Analysis = v
		if err := tape.Verify(); err == nil || !strings.Contains(err.Error(), "analysis") {
			t.Fatal("broken report accepted", err)
		}
	}
	a.Rows = []Finding{}
	tape.Steps[1].Analysis = a
	if err := tape.Verify(); err != nil {
		t.Fatal("empty result is valid", err)
	}
}

func TestIncompleteReadingsCannotOpen(t *testing.T) {
	tape := Start(Example("rc"))
	if err := tape.Record("student", "sample", Command{Op: "simulate"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tape.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(s *Solution){
		func(s *Solution) { s.Current = nil },
		func(s *Solution) { s.Power = nil },
		func(s *Solution) { delete(s.Volts, s.Probe) },
		func(s *Solution) { s.Wave[4].T = -1 },
		func(s *Solution) { s.Traces["R1"] = s.Traces["R1"][:1] },
		func(s *Solution) { s.Channels = map[string][]float64{"OUT": {2}} },
	} {
		copyTape, e := tape.Prefix(1)
		if e != nil {
			t.Fatal(e)
		}
		change(copyTape.Steps[1].Solution)
		if e = copyTape.Verify(); e == nil || !strings.Contains(e.Error(), "measurement") {
			t.Errorf("incorrect reading accepted %v", e)
		}
	}
	if err := tape.Verify(); err != nil {
		t.Fatal("original readings modified", err)
	}
}
