package weave

import (
	"bytes"
	"math"
	"reflect"
	"testing"
)

func TestDiagramExportBothFormats(t *testing.T) {
	for _, l := range Lessons() {
		p := Example(l.Key)
		r, err := Reconstruct(p, p.BOM())
		if err != nil {
			t.Fatal(err)
		}
		for _, pair := range [][2]string{{"kicad_sch", "(wire (pts"}, {"easyeda_sch", "W~"}} {
			file, e := Export(r.Project, pair[0])
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Contains(file.Data, []byte(pair[1])) {
				t.Fatalf("%s %s missing drawn wires", l.Key, pair[0])
			}
			got, e := Import(file.Name, file.Data)
			if e != nil || len(Compare(p, got.Project)) != 0 {
				t.Errorf("%s %s: connectivity changed: %v", l.Key, pair[0], e)
			}
		}
	}
}

func TestDiagramAvoidsSymbols(t *testing.T) {
	for _, key := range []string{"led", "layers", "timer", "logic", "bank", "rc", "divider"} {
		p := Example(key)
		r, err := Reconstruct(p, p.BOM())
		if err != nil {
			t.Fatal(err)
		}
		q := r.Project
		if len(Compare(p, q)) > 0 || len(q.Wires) == 0 {
			t.Fatal("connections missing", key)
		}
		if repeat, e := Reconstruct(q, p.BOM()); e != nil || q.Hash() != repeat.Project.Hash() {
			t.Fatal("layout drift", key)
		}
		named := 0
		for _, wire := range q.Wires {
			if wire.Named {
				named++
				if len(wire.Points) != 0 || q.Pin(wire.From).Net != q.Pin(wire.To).Net {
					t.Fatal("unconnected labels")
				}
				continue
			}
			terminal := func(ref string) Point {
				for _, c := range q.Parts {
					for _, pin := range c.Pins {
						if ref == c.ID+"."+pin.Num {
							return c.Terminal(pin)
						}
					}
				}
				t.Fatal(ref)
				return Point{}
			}
			pts := append([]Point{terminal(wire.From)}, wire.Points...)
			pts = append(pts, terminal(wire.To))
			for i := 1; i < len(pts); i++ {
				a, b := pts[i-1], pts[i]
				if a == b || (math.Abs(a.X-b.X) > 1e-5 && math.Abs(a.Y-b.Y) > 1e-5) {
					t.Fatalf("%s invalid segment %v %v", key, a, b)
				}
				for _, c := range q.Parts {
					if pointDistance(c.Sch, a, b) < 2.5 {
						t.Fatalf("%s wire %s to %s crosses %s between %v and %v", key, wire.From, wire.To, c.ID, a, b)
					}
				}
			}
		}
		t.Logf("%s: %d routed, %d connected by label", key, len(q.Wires)-named, named)
		if (key == "led" || key == "layers") && named != 0 || named*2 > len(q.Wires) {
			t.Error("too many label-only connections", key)
		}
	}
}

func TestGraphicalWireCannotChangeConnectivity(t *testing.T) {
	p := Example("led")
	cmd := Command{Op: "wire", View: "sch", From: "D1.1", To: "R1.2", On: true, Points: []Point{{32, 25}, {46, 25}}}
	q, e := Apply(p, cmd)
	if e != nil || len(Compare(p, q)) != 0 || !reflect.DeepEqual(p.Tracks, q.Tracks) || len(q.Wires) == 0 {
		t.Fatal("wire", e)
	}
	a, e := Apply(q, cmd)
	if e != nil || a.Hash() != q.Hash() {
		t.Fatal("duplicate graphical wire", e)
	}
	for _, bad := range []string{"V1.1", "U9.9", "D1.1", ""} {
		cmd.To = bad
		if a, e = Apply(q, cmd); e == nil || a.Hash() != q.Hash() {
			t.Fatal("bad endpoint accepted", bad)
		}
	}
}
