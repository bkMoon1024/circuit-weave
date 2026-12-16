package weave

import "errors"

// Advance appends a single action to a persisted head without reading older
// snapshots. Undo and redo require the history and are handled by Tape.Record.
func Advance(p Project, previous Step, actor, text string, c Command, in *Stimulus) (Project, Step, error) {
	if c.Op == "undo" || c.Op == "redo" {
		return p, Step{}, errors.New("history required")
	}
	if previous.Hash == "" || previous.Hash != p.Hash() || previous.Number < 0 || previous.Revision < 0 {
		return p, Step{}, errors.New("invalid head")
	}
	t := Tape{Version: Version, States: map[string]Project{previous.Hash: p}, Steps: []Step{previous}}
	e := t.Record(actor, text, c, in)
	if len(t.Steps) != 2 {
		return p, Step{}, e
	}
	next := t.Steps[1]
	next.Number = previous.Number + 1
	return t.States[next.Hash], next, e
}
