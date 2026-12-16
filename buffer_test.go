package weave

import (
	"fmt"
	"math"
	"testing"
)

func TestBusDriver(t *testing.T) {
	p := New("logic")
	bus := Make("buffer16", "U1", Point{26, 18})
	if len(bus.Pins) != 34 {
		t.Fatalf("expected 16 independent channels, power and ground; got %d pins", len(bus.Pins))
	}
	src := Make("source", "V1", Point{8, 12})
	src.Pins[0].Net = "VCC"
	src.Pins[1].Net = "GND"
	for i := range 16 {
		bus.Pins[2*i].Net = []string{"GND", "VCC"}[i%2]
		bus.Pins[2*i+1].Net = fmt.Sprintf("OUT%d", i+1)
	}
	bus.Pins[32].Net = "VCC"
	bus.Pins[33].Net = "GND"
	p.Parts = []Part{src, bus}
	for _, v := range []float64{3.3, 5, 0} {
		p.Parts[0].Value = v
		s, e := Simulate(p, Stimulus{})
		if e != nil {
			t.Fatal(e)
		}
		for i := range 16 {
			if math.Abs(s.Volts[fmt.Sprintf("OUT%d", i+1)]-v*float64(i%2)) > 1e-4 {
				t.Fatal("cross-channel leakage", i, s.Volts)
			}
		}
	}
}
