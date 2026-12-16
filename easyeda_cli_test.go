package weave

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEasyEDAIndependentReader(t *testing.T) {
	cli := os.Getenv("KICAD_CLI")
	if cli == "" {
		t.Skip("set KICAD_CLI to KiCad 10+ for independent EasyEDA PCB verification")
	}
	for _, l := range Lessons() {
		t.Run(l.Key, func(t *testing.T) {
			dir := t.TempDir()
			p := Example(l.Key)
			file, err := Export(p, "easyeda_pcb")
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, "case.json"), file.Data, 0600); err != nil {
				t.Fatal(err)
			}
			run := func(args ...string) {
				cmd := exec.Command(cli, args...)
				cmd.Dir = dir
				out, e := cmd.CombinedOutput()
				if e != nil {
					t.Fatalf("%v %s", e, out)
				}
			}
			run("pcb", "import", "--format", "auto", "-o", "imported.kicad_pcb", "case.json")
			run("pcb", "drc", "--severity-error", "--exit-code-violations", "-o", "check.rpt", "imported.kicad_pcb")
			data, e := os.ReadFile(filepath.Join(dir, "imported.kicad_pcb"))
			if e != nil {
				t.Fatal(e)
			}
			result, e := Import("imported.kicad_pcb", data)
			if e != nil {
				t.Fatal(e)
			}
			q := result.Project
			if diff := Compare(p, q); len(diff) > 0 {
				t.Fatal(diff)
			}
			if len(p.Layers) != len(q.Layers) || len(p.Vias) != len(q.Vias) || len(p.Cutouts) != len(q.Cutouts) {
				t.Fatalf("layers %d/%d vias %d/%d cutouts %d/%d", len(p.Layers), len(q.Layers), len(p.Vias), len(q.Vias), len(p.Cutouts), len(q.Cutouts))
			}
			offset := q.Part(p.Parts[0].ID).At.Sub(p.Parts[0].At)
			for _, part := range p.Parts {
				b := q.Part(part.ID)
				for _, pin := range part.Pins {
					pad := b.Pin(pin.Num)
					if b.Pad(*pad).Distance(part.Pad(pin).Add(offset)) > .001 || math.Abs(pad.Hole-pin.Hole) > .001 {
						t.Fatal("pad differs", part.ID, pin.Num, pad.Hole, pin.Hole)
					}
				}
			}
		})
	}
}
