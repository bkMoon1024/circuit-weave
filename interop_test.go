package weave

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVendorSamples(t *testing.T) {
	dir := os.Getenv("KICAD_DEMOS")
	if dir == "" {
		t.Skip("set KICAD_DEMOS to an installed KiCad demo directory")
	}
	count, passed := 0, 0
	err := filepath.WalkDir(dir, func(path string, item os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if item.IsDir() || !strings.HasSuffix(path, ".kicad_pcb") {
			return nil
		}
		info, e := item.Info()
		if e != nil {
			return e
		}
		if info.Size() > maxInput {
			return nil
		}
		count++
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		d := Document{Project: New(item.Name())}
		if e = d.kicad(data); e == nil {
			e = d.Project.Validate()
		}
		if e != nil {
			for i, m := range d.Project.Silk {
				if !validMarks([]Mark{m}) {
					t.Logf("mark %d: points=%d width=%v size=%v textBytes=%d", i, len(m.Points), m.Width, m.Size, len(m.Text))
					break
				}
			}
			for _, z := range d.Project.Zones {
				if !validatePoints(z.Points, 3) {
					t.Logf("%s: %d vertices", z.ID, len(z.Points))
					break
				}
			}
			t.Errorf("%s: %v", item.Name(), e)
			return nil
		}
		p := d.Project
		if len(p.Parts)+len(p.Tracks) == 0 {
			return fmt.Errorf("%s: empty project", item.Name())
		}
		for _, k := range []string{"kicad_pcb"} {
			f, err := Export(p, k)
			if err != nil {
				t.Errorf("%s export: %v", item.Name(), err)
				continue
			}
			round, err := Import(f.Name, f.Data)
			if err != nil {
				t.Errorf("%s readback: %v", item.Name(), err)
				continue
			}
			if d := Compare(p, round.Project); len(d) != 0 {
				t.Errorf("%s: endpoint difference %d", item.Name(), len(d))
			}
		}
		passed++
		t.Logf("%s: parts=%d nets=%d layers=%d", item.Name(), len(p.Parts), len(p.Nets()), len(p.Layers))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("no board samples")
	}
	t.Logf("parsed %d/%d boards", passed, count)
}
