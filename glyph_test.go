package weave

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestRetainSymbolArtwork(t *testing.T) {
	input := `(kicad_sch (version 20231120)
 (lib_symbols (symbol "X"
 (symbol "X_0_1"(polyline(pts(xy -2 0)(xy 0 3)(xy 2 0))(stroke(width 0.3)))(circle(center 0 2)(radius 0.5)))
 (symbol "X_1_1"(pin input line(at -5 0 0)(length 3)(name "A")(number "1"))(pin output line(at 5 0 180)(length 3)(name "Z")(number "2")))))
 (symbol(lib_id "X")(at 20 20 90)(mirror x)(unit 1)
  (property "Reference" "U1"(at 22 20 0))(property "Value" "Demo"(at 18 20 0))))`
	d, err := Import("symbol.kicad_sch", []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	glyph := func(c Part) []Mark {
		b, _ := json.Marshal(c)
		var out struct{ Glyph []Mark }
		json.Unmarshal(b, &out)
		return out.Glyph
	}
	marks := glyph(*d.Project.Part("U1"))
	if len(marks) < 6 {
		t.Fatalf("missing symbol strokes %v", marks)
	}
	if marks[0].Points[1] != (Point{0, -3}) || marks[0].Width != .3 || len(marks[1].Points) < 20 {
		t.Fatal(marks[0])
	}
	for _, format := range []string{"kicad_sym", "kicad_sch"} {
		f, e := Export(d.Project, format)
		if e != nil || !bytes.Contains(f.Data, []byte("(polyline")) {
			t.Fatalf("missing artwork in %s", format)
		}
		r, e := Import(f.Name, f.Data)
		if e != nil || len(glyph(r.Project.Parts[0])) < 4 {
			t.Fatal(format, e)
		}
	}
	if _, e := Import("bad.kicad_sch", []byte(strings.Replace(input, "(radius 0.5)", "(radius -1)", 1))); e == nil {
		t.Fatal("negative radius")
	}
}
