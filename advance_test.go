package weave

import (
	"reflect"
	"testing"
)

func TestAdvanceEqualsReplay(t *testing.T) {
	for _, l := range Lessons() {
		record, e := Demonstrate(l.Key)
		if e != nil {
			t.Fatal(e)
		}
		for n, s := range record.Steps {
			if n == 0 || s.Command.Op == "undo" {
				continue
			}
			prev := record.Steps[n-1]
			q, step, e := Advance(record.States[prev.Hash], prev, s.Actor, s.Text, s.Command, s.Stimulus)
			if e != nil || q.Hash() != s.Hash || !reflect.DeepEqual(step, s) {
				t.Fatalf("%s step %d differs: %v", l.Key, n, e)
			}
		}
	}
}
