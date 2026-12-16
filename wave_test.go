package weave

import (
	"math"
	"testing"
)

func TestTracesAndBreakpoints(t *testing.T) {
	p := Example("rc")
	s, e := Simulate(p, Stimulus{Probe: "OUT", Duration: .005, Samples: 101, Trigger: &Trigger{Edge: "rising", Level: 3}})
	if e != nil || s.Stop == nil || s.Stop.Index != 19 || len(s.Wave) != 20 {
		t.Fatal("threshold", e, s.Stop, len(s.Wave))
	}
	if math.Abs(s.Volts["OUT"]-s.Wave[19].V) > .000001 || s.Wave[18].V >= 3 || s.Wave[19].V < 3 {
		t.Fatal(s.Wave)
	}
	if s.Traces["R1"][0].I < .00499 || math.Abs(s.Traces["R1"][19].I-s.Current["R1"]) > .000001 {
		t.Fatal("incorrect current")
	}
	s, e = Simulate(Example("timer"), Stimulus{Probe: "OUT", Duration: 3, Samples: 301, Trigger: &Trigger{Edge: "falling", Level: 2.5}})
	if e != nil || s.Stop == nil || s.Stop.Index < 58 || s.Stop.Index > 70 || s.Traces["D1"][0].I < .008 || s.Traces["D1"][s.Stop.Index].I > .0001 {
		t.Fatal("falling edge failed", s.Stop, e)
	}
	s, e = Simulate(p, Stimulus{Probe: "OUT", Duration: .005, Samples: 101, Trigger: &Trigger{Edge: "rising", Level: 8}})
	if e != nil || s.Stop != nil || len(s.Wave) != 101 {
		t.Fatal("unexpected trigger", e, s.Stop)
	}
	for _, v := range []Stimulus{{Samples: 1, Duration: 10}, {Trigger: &Trigger{Edge: "rising"}}, {Samples: 10, Duration: 2, Trigger: &Trigger{Edge: "bad"}}} {
		if _, e = Simulate(p, v); e == nil {
			t.Fatal("invalid transient input", v)
		}
	}
}
func TestIndependentSources(t *testing.T) {
	p := Example("led")
	p.Part("V1").Pins[0].Net = "GND"
	if _, e := Simulate(p, Stimulus{}); e == nil {
		t.Fatal("shorted supply accepted")
	}
	p = Example("rc")
	p.Zones = []Zone{{ID: "Z1", Net: "GND", Layer: 0, Points: Rect(1, 1, 2, 2)}}
	if _, e := Simulate(p, Stimulus{Physical: true}); e == nil {
		t.Fatal("unverified pour treated as physically checked")
	}
}
