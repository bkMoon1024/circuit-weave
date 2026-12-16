package weave

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func logicFixture(kind string, inputs []string) Project {
	p := New(kind)
	add := func(k, id string, nets ...string) {
		c := Make(k, id, Point{10 + float64(len(p.Parts))*12, 14})
		for i, net := range nets {
			if i < len(c.Pins) {
				c.Pins[i].Net = net
			}
		}
		p.Parts = append(p.Parts, c)
	}
	add("source", "V1", "VCC", "GND")
	add(kind, "U1", inputs...)
	return p
}

func TestGateTruthTables(t *testing.T) {
	for i := 0; i < 4; i++ {
		a, b := i&1 != 0, i&2 != 0
		net := func(v bool) string {
			if v {
				return "VCC"
			}
			return "GND"
		}
		cases := map[string]bool{"and": a && b, "or": a || b, "xor": a != b, "nand": !(a && b), "nor": !(a || b), "xnor": a == b, "buffer": a, "not": !a, "mux": b}
		for kind, want := range cases {
			pins := []string{net(a), net(b), "OUT", "GND"}
			if kind == "buffer" || kind == "not" {
				pins = []string{net(a), "OUT", "GND"}
			}
			if kind == "mux" {
				pins = []string{net(a), net(b), "VCC", "OUT", "GND"}
			}
			s, e := Simulate(logicFixture(kind, pins), Stimulus{Probe: "OUT"})
			if e != nil || math.Abs(s.Volts["OUT"]-map[bool]float64{true: 5, false: 0}[want]) > .001 {
				t.Errorf("%s %d expected %t got %v %v", kind, i, want, s.Volts, e)
			}
		}
	}
}
func TestClockedStorageAndMultipleProbes(t *testing.T) {
	for _, kind := range []string{"tff", "dff"} {
		p := logicFixture(kind, []string{"VCC", "CLK", "RESET", "OUT", "GND"})
		c := Make("clock", "V2", Point{38, 14})
		c.Value = 100
		c.Pins[0].Net = "CLK"
		c.Pins[1].Net = "GND"
		p.Parts = append(p.Parts, c)
		if len(p.Part("U1").Pins) != 5 {
			t.Fatalf("missing %s", kind)
		}
		p.Part("U1").Pins[2].Net = "GND"
		var in Stimulus
		if e := json.Unmarshal([]byte(`{"duration":0.045,"samples":451,"probe":"OUT","channels":["CLK","OUT","VCC"]}`), &in); e != nil {
			t.Fatal(e)
		}
		s, e := Simulate(p, in)
		if e != nil {
			t.Fatal(e)
		}
		tr := Start(p)
		if e = tr.Record("student", "测量", Command{Op: "simulate"}, &in); e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(tr.Steps[1].Solution)
		var capture struct{ Channels map[string][]float64 }
		json.Unmarshal(raw, &capture)
		if len(capture.Channels) != 3 || len(capture.Channels["CLK"]) != 451 || len(capture.Channels["OUT"]) != 451 {
			t.Fatal("missing simultaneous probes")
		}
		for i, v := range s.Wave {
			if capture.Channels["OUT"][i] != v.V || math.Abs(capture.Channels["VCC"][i]-5) > .001 {
				t.Fatal("sample drift")
			}
		}
		if s.Wave[50].V >= .05 || s.Wave[120].V < 4.99 || s.Wave[320].V < 4.99 || (s.Wave[220].V > 2.5) != (kind == "dff") {
			t.Fatal("edge timing", kind, s.Wave[50], s.Wave[120], s.Wave[220], s.Wave[320])
		}
		copyTr, e := tr.Prefix(1)
		if e != nil || !reflect.DeepEqual(copyTr.Steps[1].Solution, &s) {
			t.Fatal("non-reproducible result")
		}
		p.Part("U1").Pins[2].Net = "VCC"
		reset, e := Simulate(p, in)
		if e != nil || reset.Volts["OUT"] > .01 {
			t.Fatal("active high reset", e)
		}
	}
}
func TestChannelBounds(t *testing.T) {
	for _, raw := range []string{`{"channels":["missing"]}`, `{"channels":["VIN","VIN"]}`, `{"channels":["VIN","GND","OUT","X","Y"]}`} {
		var in Stimulus
		json.Unmarshal([]byte(raw), &in)
		if _, e := Simulate(Example("rc"), in); e == nil {
			t.Error("accepted", raw)
		}
	}
}

func TestClockDividerLesson(t *testing.T) {
	tr, e := Demonstrate("clockdiv")
	if e != nil {
		t.Fatal(e)
	}
	p := tr.Head()
	if r := Check(p); r.Errors != 0 {
		t.Fatal(r)
	}
	s := tr.Steps[len(tr.Steps)-1].Solution
	if s == nil || len(s.Channels["CLK"]) != len(s.Wave) || len(s.Wave) < 100 {
		t.Fatal("clock input missing")
	}
	var input, output int
	for i := range s.Wave {
		if i == 0 {
			continue
		}
		if s.Channels["CLK"][i-1] < 2.5 && s.Channels["CLK"][i] > 2.5 {
			input++
		}
		if s.Wave[i-1].V < 2.5 && s.Wave[i].V > 2.5 {
			output++
		}
	}
	if input != 4 || output != 2 {
		t.Fatal("input/output edges", input, output)
	}
	if e = tr.Verify(); e != nil {
		t.Fatal(e)
	}
	p.Part("U1").ID = "IC33"
	for i := range p.Parts {
		for j := range p.Parts[i].Pins {
			pin := &p.Parts[i].Pins[j]
			if pin.Net == "CLK" {
				pin.Net = "SOURCE1"
			}
			if pin.Net == "OUT" {
				pin.Net = "F2"
			}
		}
	}
	in := DefaultStimulus(p)
	if in.Probe != "F2" || len(in.Channels) != 1 || in.Channels[0] != "SOURCE1" || in.Samples != 451 {
		t.Fatal("hard-coded component or network", in)
	}
}
