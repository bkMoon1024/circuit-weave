package weave

import "testing"

func TestRewindMeasurementOnly(t *testing.T) {
	t0 := Start(Example("led"))
	if err := t0.Record("student", "off", Command{Op: "simulate"}, &Stimulus{Switches: map[string]bool{"SW1": false}}); err != nil {
		t.Fatal(err)
	}
	if err := t0.Record("student", "on", Command{Op: "simulate"}, &Stimulus{Switches: map[string]bool{"SW1": true}}); err != nil {
		t.Fatal(err)
	}
	pre := t0.Steps[2]
	restored := t0.Steps[1]
	restored.Command = Command{Op: "restore", Label: "work", ID: "1"}
	restored.Number = 3
	t0.Steps = append(t0.Steps, restored)
	for i, op := range []string{"undo", "redo", "undo", "redo"} {
		if err := t0.Record("student", op, Command{Op: op}, nil); err != nil {
			t.Fatal(err)
		}
		now := t0.Steps[len(t0.Steps)-1]
		if !now.IsRestore() || now.Revision != pre.Revision || now.Hash != pre.Hash || now.Related != 3 || now.Stimulus == nil || now.Solution == nil || now.Stimulus.Switches["SW1"] != (i%2 == 0) || t0.Verify() != nil {
			t.Fatalf("inconsistent %s at %d", op, i)
		}
	}
}

func TestClearUndoRestoresSavedReadings(t *testing.T) {
	tape := Start(Example("led"))
	in := &Stimulus{Switches: map[string]bool{"SW1": true}}
	for _, op := range []string{"check", "simulate", "ask", "clear", "undo", "redo", "undo"} {
		if err := tape.Record("student", op, Command{Op: op}, in); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []int{5, 7} {
		s := tape.Steps[n]
		if !s.IsRestore() || s.Command.Label != "clear" || s.Hash != tape.Steps[0].Hash || s.Stimulus == nil || !s.Stimulus.Switches["SW1"] || s.Report == nil || s.Report.Errors != 0 || s.Solution == nil || s.Solution.Current["D1"] != tape.Steps[2].Solution.Current["D1"] {
			t.Fatalf("undo clear lost the reading or report at step %d", n)
		}
	}
	if redo := tape.Steps[6]; redo.Solution != nil || redo.Stimulus != nil || redo.Report != nil || redo.Hash != tape.Steps[4].Hash || tape.Verify() != nil {
		t.Fatal("redo leaked the previous board")
	}
}
