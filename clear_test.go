package weave

import "testing"

func TestClearIsOneReversibleEdit(t *testing.T) {
	p := Example("layers")
	p.Notes = []string{"source attribution"}
	p.Parts[0].Locked = true
	p.Layers[0].Locked = true
	t0 := Start(p)
	if err := t0.Record("student", "清空当前方案", Command{Op: "clear"}, nil); err != nil {
		t.Fatal(err)
	}
	s := t0.Steps[1]
	b := New(p.Title)
	b.Notes = p.Notes
	if len(t0.Steps) != 2 || s.Revision != 1 || s.Status != "ok" || s.Hash != b.Hash() || s.Command.Op != "clear" || t0.Head().Hash() != b.Hash() {
		t.Fatal("not a single blank state")
	}
	if err := t0.Record("student", "撤销", Command{Op: "undo"}, nil); err != nil || t0.Head().Hash() != p.Hash() || t0.Steps[2].Related != 1 {
		t.Fatal("lost source", err)
	}
	if err := t0.Record("student", "重做", Command{Op: "redo"}, nil); err != nil || t0.Head().Hash() != b.Hash() || t0.Verify() != nil {
		t.Fatal("redo diverged", err)
	}
	if again, e := Apply(b, Command{Op: "clear"}); e != nil || again.Hash() != b.Hash() {
		t.Error("empty should be idempotent")
	}
	if v, e := t0.At(0); e != nil || v.Hash() != p.Hash() {
		t.Fatal("prior step lost")
	}
	t1 := Start(p)
	if e := t1.Record("agent", "请求清空", Command{Op: "clear"}, nil); e == nil || t1.Head().Hash() != p.Hash() {
		t.Error("unattended wipe")
	}
}
