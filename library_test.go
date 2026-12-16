package weave

import "testing"

func TestCustomPackageAndModelBinding(t *testing.T) {
	p := Example("led")
	d := p.Part("D1")
	d.Kind = "custom"
	d.Model = ""
	d.Pins[0].Num = "P"
	d.Pins[1].Num = "N"
	if _, e := Simulate(p, Stimulus{}); e == nil {
		t.Fatal("missing behavior")
	}
	q, e := Apply(p, Command{Op: "bind", ID: "D1", Label: "led", Value: 1.8, Ports: []string{"P", "N"}})
	if e != nil {
		t.Fatal(e)
	}
	s, e := Simulate(q, Stimulus{Switches: map[string]bool{"SW1": true}})
	if e != nil || s.Current["D1"] < .0096 || s.Current["D1"] > .0098 {
		t.Fatal(e, s.Current)
	}
	if len(Compare(p, q)) != 0 || q.Part("D1").Footprint != p.Part("D1").Footprint {
		t.Fatal("binding changed geometry")
	}
	for _, ports := range [][]string{{}, {"P"}, {"P", "P"}, {"1", "2"}} {
		if _, e = Apply(p, Command{Op: "bind", ID: "D1", Label: "led", Value: 2, Ports: ports}); e == nil {
			t.Fatal(ports)
		}
	}
	f, e := Export(q, "kicad_pcb")
	if e != nil {
		t.Fatal(e)
	}
	v, e := Import(f.Name, f.Data)
	if e != nil {
		t.Fatal(e)
	}
	if len(v.Project.Part("D1").Ports) != 2 || v.Project.Part("D1").Ports[1] != "N" {
		t.Fatal("port mapping lost")
	}
	pkg, e := Pack(*q.Part("D1"), "teaching fixture", "CC0-1.0")
	if e != nil || pkg.Part.Pins[0].Net != "" || pkg.Part.At != (Point{}) || pkg.Part.ID != "" {
		t.Fatal("invalid library item", e)
	}
	placed, e := pkg.Instantiate("D2", Point{20, 20})
	if e != nil || placed.ID != "D2" || placed.Value != 1.8 || placed.At != (Point{20, 20}) {
		t.Fatal(e, placed)
	}
	if _, e = Pack(*q.Part("D1"), "", ""); e == nil {
		t.Fatal("unknown source should be explicit")
	}
}
func TestImportPreservesUnverifiedValues(t *testing.T) {
	d, e := Import("unknown.kicad_pcb", []byte(`(kicad_pcb(version 20240108)(footprint "R" (property "Reference" "R1")(layer "F.Cu")(at 12 12)(pad "1" smd rect(at 0 0)(size 1 2)(layers "F.Cu"))(pad "2" smd rect(at 4 0)(size 1 2)(layers "F.Cu"))))`))
	if e != nil {
		t.Fatal(e)
	}
	p := d.Project
	if p.Part("R1").Model != "" || p.Part("R1").Value != 0 {
		t.Fatal("guessed 330 ohms")
	}
	q, e := Apply(p, Command{Op: "set", ID: "R1", Value: 220})
	if e != nil || q.Part("R1").Model != "ohmic" {
		t.Fatal("correcting unknown value", e)
	}
}
