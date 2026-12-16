package weave

import (
	"archive/zip"
	"bytes"
	"fmt"
	"maps"
	"math"
	"strings"
	"testing"
)

func sameCopper(a, b Project) bool {
	segments := func(p Project) map[string]int {
		m := map[string]int{}
		for _, t := range p.Tracks {
			for i, pt := range t.Points[1:] {
				m[fmt.Sprintf("%s %d %.5f %.5f %.5f %.5f %.5f", t.Net, t.Layer, t.Width, t.Points[i].X, t.Points[i].Y, pt.X, pt.Y)]++
			}
		}
		return m
	}
	return maps.Equal(segments(a), segments(b))
}

func TestRoundTrip(t *testing.T) {
	for _, key := range []string{"led", "layers", "rc", "logic", "timer", "divider"} {
		want := Example(key)
		for _, format := range []string{"kicad_pcb", "kicad_sch", "easyeda_pcb", "easyeda_sch"} {
			t.Run(key+"/"+format, func(t *testing.T) {
				out, e := Export(want, format)
				if e != nil {
					t.Fatal(e)
				}
				b, e := Import(out.Name, out.Data)
				if e != nil {
					t.Fatal(e)
				}
				got := b.Project
				if diff := Compare(want, got); len(diff) > 0 {
					t.Fatal(diff, got.Nets(), want.Nets())
				}
				if len(got.Parts) != len(want.Parts) {
					t.Fatal(len(got.Parts))
				}
				for _, p := range want.Parts {
					c := got.Part(p.ID)
					if c == nil || p.Kind != c.Kind || math.Abs(c.Value-p.Value) > 1e-10 || p.Label != c.Label || p.Footprint != c.Footprint {
						t.Fatal(p, c)
					}
					for _, pin := range p.Pins {
						q := c.Pin(pin.Num)
						if q == nil {
							t.Fatal("pin", pin)
						}
						if strings.HasSuffix(format, "pcb") && c.Pad(*q).Distance(p.Pad(pin)) > .0001 {
							t.Fatal(p.ID, p.Pad(pin), c.Pad(*q))
						}
						if strings.HasSuffix(format, "sch") && c.Terminal(*q).Distance(p.Terminal(pin)) > .0001 {
							t.Fatal(p.ID, p.Terminal(pin), c.Terminal(*q))
						}
					}
				}
				if strings.HasSuffix(format, "pcb") {
					if !sameCopper(got, want) || len(got.Vias) != len(want.Vias) || len(got.Layers) != len(want.Layers) {
						t.Fatal("board mismatch", len(got.Tracks), len(want.Tracks), len(got.Vias), len(got.Layers))
					}
					if r := Check(got); r.Errors != 0 {
						t.Fatal(r)
					}
				}
			})
		}
	}
}
func TestInvalidDesign(t *testing.T) {
	cases := []string{"", "()", ")(", "(kicad_pcb (version 20991231))", "(kicad_pcb (version 20240108) (via (at abc 1)))", `{"head":{"docType":"9"},"shape":[]}`, `{"head":{"docType":"3"},"shape":["PAD~~2"]}`, strings.Repeat("(", 400)}
	for _, s := range cases {
		if _, e := Import("bad.json", []byte(s)); e == nil {
			t.Errorf("accepted invalid %q", s)
		}
	}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, _ := w.Create("../part.json")
	f.Write([]byte(cases[5]))
	w.Close()
	if _, e := Import("case.zip", b.Bytes()); e == nil {
		t.Fatal("non-local zip member accepted")
	}
	p := Example("led")
	p.Vias = []Via{{"VI", "SW", Point{1, 1}, 0, 1, .6, .3, false}}
	p.Layers = DefaultLayers(4)
	if _, e := Export(p, "easyeda_pcb"); e == nil {
		t.Fatal("blind via silently exported as through")
	}
}
func FuzzImport(f *testing.F) {
	for _, k := range []string{"kicad_pcb", "easyeda_pcb", "kicad_sch", "easyeda_sch"} {
		o, _ := Export(Example("led"), k)
		f.Add(o.Data)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 50000 {
			t.Skip()
		}
		v, e := Import("sample", b)
		if e == nil && v.Project.Validate() != nil {
			t.Fatal("unvalidated result")
		}
	})
}
