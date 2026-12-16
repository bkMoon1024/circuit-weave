package weave

import (
	"math"
	"testing"
)

func TestDriverEnergyBalance(t *testing.T) {
	p := Make("buffer16", "U1", Point{25, 18})
	if len(p.Pins) != 34 {
		t.Fatal("missing buffer")
	}
	for i := range 16 {
		p.Pins[i*2].Net = "VCC"
		p.Pins[i*2+1].Net = "OUT"
	}
	p.Pins[32].Net = "VCC"
	p.Pins[33].Net = "GND"
	v := Make("source", "V1", Point{4, 10})
	v.Pins[0].Net = "VCC"
	v.Pins[1].Net = "GND"
	r := Make("resistor", "R1", Point{39, 10})
	r.Pins[0].Net = "OUT"
	r.Pins[1].Net = "GND"
	board := New("driver")
	board.Parts = []Part{v, p, r}
	result, e := Simulate(board, Stimulus{})
	if e != nil {
		t.Fatal(e)
	}
	if math.Abs(result.Current["V1"]+result.Current["R1"]) > 2e-8 || result.Power["U1"] <= 0 || math.Abs(result.Power["V1"]+result.Power["U1"]+result.Power["R1"]) > 1e-7 {
		t.Fatal("power originates outside of the supply", result.Current, result.Power)
	}
}
func TestResistorThermalScreen(t *testing.T) {
	p := Example("led")
	input := Stimulus{Switches: map[string]bool{"SW1": true}}
	report, e := Thermal(p, input, Conditions{Ambient: 95, Limits: map[string]Rating{"R1": {Watts: .05, Volts: 2, Theta: 120, DerateStart: 70, DerateEnd: 120, MaxTemp: 97}}})
	if e != nil {
		t.Fatal(e)
	}
	first := report.Parts["R1"]
	if math.Abs(first.MeanWatts-9./330) > 1e-5 || first.AllowedWatts == nil || math.Abs(*first.AllowedWatts-.025) > 1e-8 || first.Temperature == nil || math.Abs(*first.Temperature-(95+120.*9/330)) > .002 || len(first.Issues) != 3 {
		t.Fatal(first)
	}
	if report.Parts["D1"].Temperature != nil || report.Parts["V1"].MeanWatts != 0 {
		t.Fatal("invented heat source")
	}
	off, e := Thermal(p, Stimulus{}, Conditions{Ambient: 0, Limits: map[string]Rating{"R1": {Theta: 100}}})
	if e != nil || off.Parts["R1"].Temperature == nil || *off.Parts["R1"].Temperature != 0 {
		t.Fatal(off, e)
	}
	for _, bad := range []Conditions{{Ambient: math.NaN()}, {Ambient: 3000}, {Limits: map[string]Rating{"X9": {Watts: .1}}}, {Limits: map[string]Rating{"R1": {Theta: -1}}}, {Limits: map[string]Rating{"R1": {Watts: .1, DerateStart: 100, DerateEnd: 80}}}} {
		if _, e := Thermal(p, input, bad); e == nil {
			t.Fatal("invalid input", bad)
		}
	}
}
func TestThermalWaveformUsesWholeInterval(t *testing.T) {
	p := Example("timer")
	report, e := Thermal(p, DefaultStimulus(p), Conditions{Ambient: 25})
	if e != nil {
		t.Fatal(e)
	}
	r := report.Parts["R3"]
	if r.MeanWatts <= .01 || r.MeanWatts >= r.PeakWatts || r.PeakVolts < 2.8 || r.Temperature != nil {
		t.Fatal(r)
	}
	if report.Parts["C1"].MeanWatts != 0 {
		t.Fatal("stored charge counted as dissipation")
	}
}
