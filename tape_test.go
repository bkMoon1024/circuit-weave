package weave

import (
	"encoding/json"
	"math"
	"testing"
)

func TestTape(t *testing.T) {
	base := Example("led")
	s := Start(base)
	if err := s.Record("student", "拒绝", Command{Op: "move", ID: "R1", At: Point{-20, 1}}, nil); err == nil || s.Steps[1].Status != "rejected" || s.Head().Hash() != base.Hash() {
		t.Fatal(err, s.Steps)
	}
	s.Record("student", "移动", Command{Op: "move", ID: "R1", At: Point{51, 15}}, nil)
	if err := s.Record("engine", "检查", Command{Op: "check"}, nil); err != nil || s.Steps[3].Status != "failed" {
		t.Fatal(err, s.Steps[3])
	}
	if err := s.Record("student", "撤销", Command{Op: "undo"}, nil); err != nil || s.Head().Hash() != base.Hash() || s.Steps[4].Revision != 2 {
		t.Fatal(err, s.Steps[4])
	}
	if err := s.Record("student", "重做", Command{Op: "redo"}, nil); err != nil || s.Head().Hash() != s.Steps[2].Hash {
		t.Fatal(err)
	}
	s.Record("student", "撤销", Command{Op: "undo"}, nil)
	s.Record("student", "复测", Command{Op: "simulate"}, &Stimulus{Switches: map[string]bool{"SW1": true}})
	if len(s.Steps) != 8 || len(s.States) != 2 || math.Abs(s.Steps[7].Solution.Current["D1"]-.00909) > .00001 {
		t.Fatal(s.Steps)
	}
	if err := s.Verify(); err != nil {
		t.Fatal(err)
	}
	s.Steps[3].Number = 4
	if s.Verify() == nil {
		t.Fatal("broken history accepted")
	}
}
func TestLessonEvidence(t *testing.T) {
	for _, l := range Lessons() {
		a, err := Demonstrate(l.Key)
		if err != nil {
			t.Fatal(l.Key, err)
		}
		if len(a.States[a.Steps[len(Example(l.Key).Parts)].Hash].Nets()) != 0 {
			t.Fatal("pins connected before wiring step", l.Key)
		}
		data, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		var b Tape
		if e := json.Unmarshal(data, &b); e != nil {
			t.Fatal(e)
		}
		if e := b.Verify(); e != nil {
			t.Fatal(e)
		}
		if Check(b.Head()).Errors != 0 || len(Compare(b.Head(), Example(l.Key))) > 0 || len(b.Steps) < 10 || b.Steps[len(b.Steps)-1].Solution == nil {
			t.Fatal(l.Key)
		}
		for i := len(b.Steps) - 1; i >= 0; i-- {
			q, e := b.At(i)
			if e != nil || q.Hash() != b.Steps[i].Hash {
				t.Fatal(i, e)
			}
		}
		if _, e := b.At(-1); e == nil {
			t.Fatal("bad history index")
		}
	}
}
func TestTaskHistoryInvariant(t *testing.T) {
	tr := Start(Example("led"))
	submitted := Command{Op: "reply", Tasks: []string{"移动 R1", "检查"}}
	if e := tr.Record("agent", "计划", submitted, nil); e != nil {
		t.Fatal(e)
	}
	submitted.Tasks[0] = "external change"
	sub, _ := tr.Prefix(1)
	sub.Steps[1].Command.Tasks[1] = "edited"
	if tr.Steps[1].Command.Tasks[0] != "移动 R1" || tr.Steps[1].Command.Tasks[1] != "检查" {
		t.Fatal("aliased plan")
	}
	if e := tr.Record("student", "check", Command{Op: "check", Tasks: []string{"fake plan"}}, nil); e == nil || tr.Verify() != nil {
		t.Fatal("invalid metadata poisoned the tape")
	}
}
