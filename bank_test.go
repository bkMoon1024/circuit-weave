package weave

import (
	"math"
	"testing"
)

func TestIndicatorBank(t *testing.T) {
	p := Example("bank")
	if len(p.Parts) < 25 || len(p.Cutouts) != 4 || len(p.Layers) != 2 {
		t.Fatal("no multichannel board")
	}
	if rep := Check(p); rep.Errors != 0 {
		t.Fatal(rep)
	}
	colors := map[int]bool{}
	for _, tr := range p.Tracks {
		colors[tr.Layer] = true
	}
	if !colors[0] || !colors[1] {
		t.Fatal("one-sided route")
	}
	s, e := Simulate(p, Stimulus{Switches: map[string]bool{"SW3": true, "SW8": true}})
	if e != nil || s.Current["D1"] != 0 || math.Abs(s.Current["D3"]-3./330) > .00002 || s.Current["D8"] < .009 {
		t.Fatal(e, s.Current)
	}
	for _, f := range []string{"kicad_pcb", "easyeda_pcb"} {
		file, e := Export(p, f)
		if e != nil {
			t.Fatal(e)
		}
		back, e := Import(file.Name, file.Data)
		if e != nil || len(back.Project.Cutouts) != 4 || !sameCopper(p, back.Project) {
			t.Fatal(f, e)
		}
	}
}
