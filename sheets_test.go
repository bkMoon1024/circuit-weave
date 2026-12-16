package weave

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sheetZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, k := range keys(files) {
		w, e := z.Create(k)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(files[k])); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

const parentPage = `(kicad_sch (version 20231120)(uuid "root")
(sheet (uuid "left")(property "Sheetname" "Left")(property "Sheetfile" "sub/cell.kicad_sch")(pin "IN" input(at 10 10 0)))
(sheet (uuid "right")(property "Sheetname" "Right")(property "Sheetfile" "sub/cell.kicad_sch")(pin "IN" input(at 20 10 0)))
(wire (pts (xy 10 10)(xy 20 10)))(label "SOURCE"(at 10 10 0)))`
const childPage = `(kicad_sch (version 20231120)(uuid "cell")
(lib_symbols (symbol "Device:R"(symbol "R_1_1"(pin passive line(at -2.54 0 0)(number "1"))(pin passive line(at 2.54 0 180)(number "2")))))
(symbol (lib_id "Device:R")(unit 1)(at 10 10 0)(property "Reference" "R?")(property "Value" "1k")
(instances (project "demo"(path "/root/left"(reference "R1")(unit 1))(path "/root/right"(reference "R2")(unit 1)))))
(hierarchical_label "IN"(at 7.46 10 0))(label "LOCAL"(at 12.54 10 0)))`

func TestMirroredSymbolAndEscapedLabels(t *testing.T) {
	src := `(kicad_sch (version 20231120)
 (lib_symbols (symbol "R"(symbol "R_1_1"(pin passive line(at 0 2.54 270)(number "1"))(pin passive line(at 0 -2.54 90)(number "2")))))
 (symbol (lib_id "R")(unit 1)(at 10 10 90)(mirror x)(property "Reference" "R1")(property "Value" "1k"))
 (symbol (lib_id "R")(unit 1)(at 20 10 90)(mirror y)(property "Reference" "R2")(property "Value" "1k"))
 (label "VPP{slash}MCLR"(at 12.54 10 0))(label "VPP/MCLR"(at 17.46 10 0))
 (label "A"(at 7.46 10 0))(label "B"(at 22.54 10 0)))`
	d, e := Import("mirror.kicad_sch", []byte(src))
	if e != nil {
		t.Fatal(e)
	}
	if d.Project.Pin("R1.1").Net != "A" || d.Project.Pin("R2.1").Net != "B" || !slices.Equal(d.Project.Nets()["VPP/MCLR"], []string{"R1.2", "R2.2"}) {
		t.Fatal(d.Project.Nets())
	}
}

func TestHierarchicalArchive(t *testing.T) {
	z := func(a, b string) []byte {
		return sheetZip(t, map[string]string{"sch/top.kicad_sch": a, "sch/sub/cell.kicad_sch": b})
	}
	d, e := Import("whole.zip", z(parentPage, childPage))
	if e != nil {
		t.Fatal(e)
	}
	p := d.Project
	if len(p.Parts) != 2 || p.Part("R1") == nil || p.Part("R2") == nil || p.Part("R1").Sheet == p.Part("R2").Sheet || p.Part("R1").Sch == p.Part("R2").Sch {
		t.Fatal("repeated pages conflated")
	}
	if p.Pin("R1.1").Net != "SOURCE" || p.Pin("R2.1").Net != "SOURCE" || p.Pin("R1.2").Net == p.Pin("R2.2").Net || len(p.Nets()) != 3 {
		t.Fatal(p.Nets())
	}
	for _, format := range []string{"kicad_sch", "easyeda_sch"} {
		f, e := Export(p, format)
		if e != nil {
			t.Fatal(e)
		}
		got, e := Import(f.Name, f.Data)
		if e != nil || len(Compare(p, got.Project)) != 0 {
			t.Fatal("flattened export", e)
		}
	}
	shared, e := Import("global.zip", z(parentPage, strings.Replace(childPage, "(label ", "(global_label ", 1)))
	if e != nil || len(shared.Project.Nets()) != 2 || shared.Project.Pin("R1.2").Net != "LOCAL" {
		t.Fatal("global label scope", shared.Project.Nets(), e)
	}
	if _, e = Import("orphan.kicad_sch", []byte(parentPage)); e == nil {
		t.Fatal("placeholder accepted")
	}
	for _, bad := range [][]byte{
		z(strings.ReplaceAll(parentPage, "sub/cell.kicad_sch", "missing.kicad_sch"), childPage),
		z(parentPage, strings.ReplaceAll(childPage, "\"IN\"", "\"OUT\"")),
		z(parentPage, strings.ReplaceAll(childPage, "/root/right", "/root/other")),
		z(parentPage, strings.ReplaceAll(childPage, "20231120", "20990101")),
		z(parentPage, strings.ReplaceAll(parentPage, "sub/cell.kicad_sch", "cell.kicad_sch")),
		z(strings.ReplaceAll(parentPage, "sub/cell.kicad_sch", "../../bad.kicad_sch"), childPage),
	} {
		if _, e := Import("invalid.zip", bad); e == nil {
			t.Fatal("invalid sheet closure accepted")
		}
	}
}
func TestVendorSheetNetlists(t *testing.T) {
	folder := os.Getenv("KICAD_SHEETS")
	if folder == "" {
		t.Skip("provide sample folders and KiCad CLI netlists")
	}
	nets := 0
	e := filepath.WalkDir(folder, func(file string, item os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !strings.HasSuffix(file, ".net") {
			return nil
		}
		nets++
		t.Run(item.Name(), func(t *testing.T) {
			raw, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			root, e := parseS(raw)
			if e != nil {
				t.Fatal(e)
			}
			files := map[string]string{}
			paths, _ := filepath.Glob(filepath.Join(filepath.Dir(file), "*.kicad_sch"))
			for _, path := range paths {
				b, e := os.ReadFile(path)
				if e != nil {
					t.Fatal(e)
				}
				files[filepath.Base(path)] = string(b)
			}
			d, e := Import("project.zip", sheetZip(t, files))
			if e != nil {
				t.Fatal(e)
			}
			want := map[string]bool{}
			var absent []string
			for _, net := range root.get("nets").all("net") {
				var refs []string
				for _, n := range net.all("node") {
					r := n.get("ref").arg(1) + "." + n.get("pin").arg(1)
					refs = append(refs, r)
					if d.Project.Pin(r) == nil {
						absent = append(absent, r)
					}
				}
				slices.Sort(refs)
				if len(refs) > 1 {
					want[strings.Join(refs, " ")] = true
				}
			}
			var extra []string
			for _, refs := range d.Project.Nets() {
				if len(refs) < 2 {
					continue
				}
				k := strings.Join(refs, " ")
				if !want[k] {
					extra = append(extra, k)
				}
				delete(want, k)
			}
			if len(want) > 0 || len(extra) > 0 || len(absent) > 0 {
				missing := keys(want)
				slices.Sort(extra)
				t.Errorf("missing groups=%d %v unexpected groups=%d %v missing pins=%d %v", len(want), missing[:min(2, len(missing))], len(extra), extra[:min(2, len(extra))], len(absent), absent[:min(10, len(absent))])
			}
			t.Logf("%d parts %d nets", len(d.Project.Parts), len(d.Project.Nets()))
		})
		return nil
	})
	if e != nil || nets == 0 {
		t.Fatal(fmt.Sprint("missing reference netlists ", e))
	}
}
