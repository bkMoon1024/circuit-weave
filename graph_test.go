package weave

import (
	"fmt"
	"testing"
)

func TestImportedPathsAndLabels(t *testing.T) {
	p := New("wiring")
	for i, q := range []Point{{0, 0}, {12, 6}, {5, -3}, {5, 8}, {23, 9}} {
		c := Make("pin", fmt.Sprintf("TP%d", i+1), q)
		c.Pins[0].Symbol = Point{}
		c.Sch = q
		p.Parts = append(p.Parts, c)
	}
	g := graph{wires: []edge{{Point{0, 0}, Point{8, 0}}, {Point{8, 0}, Point{8, 6}}, {Point{8, 6}, Point{12, 6}}, {Point{5, -3}, Point{5, 8}}}, labels: []labelAt{{Point{0, 0}, "SIG"}, {Point{23, 9}, "SIG"}}}
	if err := g.link(&p); err != nil {
		t.Fatal(err)
	}
	if len(p.Wires) != 3 {
		t.Fatalf("expected two drawn paths and one label, got %v", p.Wires)
	}
	seen := map[string]int{}
	for _, w := range p.Wires {
		if p.Pin(w.From).Net != p.Pin(w.To).Net {
			t.Fatal("joined crossing")
		}
		switch {
		case w.Named:
			seen["label"]++
		case len(w.Points) == 2:
			seen["corners"]++
		case len(w.Points) == 0:
			seen["vertical"]++
		}
	}
	if len(seen) != 3 {
		t.Fatal(p.Wires)
	}
	if len(p.Nets()) != 2 || p.Pin("TP3.1").Net == "SIG" {
		t.Fatal("crossing became junction", p.Nets())
	}
	g.junctions = []Point{{5, 0}}
	if err := g.link(&p); err != nil || len(p.Nets()) != 1 {
		t.Fatal("junction missing", err, p.Nets())
	}
}
func TestImportedBranchedPath(t *testing.T) {
	const src = `(kicad_sch (version 20231120)
 (lib_symbols (symbol "T"(symbol "T_1_1"(pin passive line(at 0 0 0)(number "1")))))
 (symbol(lib_id "T")(at 10 10 0)(unit 1)(property "Reference" "TP1"))
 (symbol(lib_id "T")(at 20 10 0)(unit 1)(property "Reference" "TP2"))
 (symbol(lib_id "T")(at 15 20 0)(unit 1)(property "Reference" "TP3"))
 (wire(pts(xy 10 10)(xy 20 10)))(wire(pts(xy 15 10)(xy 15 20)))(junction(at 15 10)))`
	d, e := Import("t.kicad_sch", []byte(src))
	if e != nil || len(d.Project.Wires) != 2 || len(d.Project.Nets()) != 1 {
		t.Fatal(e, d.Project.Wires)
	}
	for _, format := range []string{"easyeda_sch", "kicad_sch"} {
		f, e := Export(d.Project, format)
		if e != nil {
			t.Fatal(e)
		}
		r, e := Import(f.Name, f.Data)
		if e != nil || len(r.Project.Wires) != 2 || len(Compare(r.Project, d.Project)) != 0 {
			t.Fatal(format, e)
		}
	}
}
