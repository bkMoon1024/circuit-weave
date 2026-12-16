package weave

import (
	"math"
	"testing"
)

func TestRunLED(t *testing.T) {
	p := Example("led")
	o := Stimulus{Switches: map[string]bool{"SW1": true}}
	s, err := Simulate(p, o)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(s.Current["D1"]-3./330) > 1e-6 || math.Abs(s.Volts["LED"]-2) > .0001 || math.Abs(s.Power["R1"]-9./330) > 1e-5 {
		t.Fatal(s)
	}
	s, err = Simulate(p, Stimulus{})
	if err != nil || math.Abs(s.Current["D1"]) > 1e-9 {
		t.Fatal(err, s.Current)
	}
	p.Part("D1").Kind = "mystery"
	if s, e := Simulate(p, o); e == nil || s.Current != nil {
		t.Fatal("invented a missing model")
	}
}
func TestTransient(t *testing.T) {
	s, e := Simulate(Example("rc"), Stimulus{Duration: .005, Samples: 101, Probe: "OUT"})
	if e != nil || len(s.Wave) != 101 || math.Abs(s.Wave[20].V-5*(1-math.Exp(-1))) > .025 || s.Wave[0].V > .01 {
		t.Fatal(e, s.Wave)
	}
	s, e = Simulate(Example("timer"), Stimulus{Duration: 3, Samples: 301, Probe: "OUT"})
	if e != nil {
		t.Fatal(e)
	}
	rises := 0
	for i := 1; i < len(s.Wave); i++ {
		if s.Wave[i].V > 2.5 && s.Wave[i-1].V < 2.5 {
			rises++
		}
	}
	if rises < 3 || rises > 5 {
		t.Fatal(rises)
	}
	for i := 0; i < 4; i++ {
		s, e = Simulate(Example("logic"), Stimulus{Switches: map[string]bool{"SW1": i&1 != 0, "SW2": i&2 != 0}})
		if e != nil || (s.Volts["OUT"] > 2.5) != (i == 1 || i == 2) {
			t.Fatal(i, e, s.Volts)
		}
	}
}
func TestSimulationLimits(t *testing.T) {
	for _, o := range []Stimulus{{Samples: -1}, {Samples: 999999}, {Duration: -1}, {Probe: "NO_NET"}, {Switches: map[string]bool{"R1": true}}} {
		if _, e := Simulate(Example("led"), o); e == nil {
			t.Fatal(o)
		}
	}
	p := Example("layers")
	p.Vias = nil
	if _, e := Simulate(p, Stimulus{Physical: true}); e == nil {
		t.Fatal("ignored broken board")
	}
	if _, e := Simulate(p, Stimulus{}); e != nil {
		t.Fatal(e)
	}
}

func TestMeasurementReadinessMatchesSolver(t *testing.T) {
	p := Example("bank")
	in := DefaultStimulus(p)
	hash := p.Hash()
	for _, test := range []struct {
		input Stimulus
		ready bool
	}{
		{in, true},
		{Stimulus{Duration: .01}, true},
		{Stimulus{Channels: []string{"LED1", "LED2", "LED3", "LED4"}, Probe: "LED5", Duration: .01}, false},
		{Stimulus{Duration: .05, Samples: 1000}, false},
		{Stimulus{Samples: 10}, false},
		{Stimulus{Switches: map[string]bool{"R1": true}}, false},
	} {
		err := ValidateStimulus(p, test.input)
		s, actual := Simulate(p, test.input)
		if (err == nil) != test.ready || (actual == nil) != test.ready || err != nil && err.Error() != actual.Error() {
			t.Errorf("%+v readiness %v solver %v", test, err, actual)
		}
		if test.input.Duration > 0 && test.ready && len(s.Wave) != 121 {
			t.Fatal("wrong default sample count", len(s.Wave))
		}
	}
	if hash != p.Hash() {
		t.Fatal("readiness mutated project")
	}
	p.Part("R1").Model = ""
	if ValidateStimulus(p, in) == nil {
		t.Fatal("missing model")
	}
}
