package weave

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestKiCadCLI(t *testing.T) {
	cli := os.Getenv("KICAD_CLI")
	if cli == "" {
		t.Skip("set KICAD_CLI to run the external compatibility suite")
	}
	for _, l := range Lessons() {
		for _, variant := range []string{"source", "reconstructed"} {
			t.Run(l.Key+"/"+variant, func(t *testing.T) {
				p := Example(l.Key)
				if variant == "reconstructed" {
					f, err := Export(p, "kicad_pcb")
					if err != nil {
						t.Fatal(err)
					}
					board, err := Import(f.Name, f.Data)
					if err != nil {
						t.Fatal(err)
					}
					r, err := Reconstruct(board.Project, p.BOM())
					if err != nil || len(Compare(p, r.Project)) != 0 {
						t.Fatal(err)
					}
					p = r.Project
				}
				dir := t.TempDir()
				for _, format := range []string{"kicad_pcb", "kicad_sch"} {
					f, e := Export(p, format)
					if e != nil {
						t.Fatal(e)
					}
					if e = os.WriteFile(filepath.Join(dir, "case."+format), f.Data, 0600); e != nil {
						t.Fatal(e)
					}
				}
				run := func(args ...string) {
					cmd := exec.Command(cli, args...)
					cmd.Dir = dir
					out, e := cmd.CombinedOutput()
					if e != nil {
						t.Fatalf("%s: %v %s", args, e, out)
					}
				}
				run("pcb", "drc", "--severity-error", "--exit-code-violations", "-o", "board.rpt", "case.kicad_pcb")
				run("sch", "erc", "--severity-error", "--exit-code-violations", "-o", "diagram.rpt", "case.kicad_sch")
				run("sch", "export", "netlist", "-o", "case.net", "case.kicad_sch")
				b, e := os.ReadFile(filepath.Join(dir, "case.net"))
				if e != nil {
					t.Fatal(e)
				}
				n, e := parseS(b)
				if e != nil {
					t.Fatal(e)
				}
				got := map[string][]string{}
				for _, net := range n.get("nets").all("net") {
					name := strings.TrimPrefix(net.get("name").arg(1), "/")
					for _, pin := range net.all("node") {
						got[name] = append(got[name], pin.get("ref").arg(1)+"."+pin.get("pin").arg(1))
					}
					slices.Sort(got[name])
				}
				if !reflect.DeepEqual(got, p.Nets()) {
					t.Fatalf("KiCad %v, expected %v", got, p.Nets())
				}
			})
		}
	}
}
