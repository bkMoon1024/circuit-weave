package weave

import (
	"strings"
	"testing"
)

func TestZoneAndArc(t *testing.T) {
	const src = `{"head":{"docType":"3"},"shape":["TRACK~1~10~~0 0 150 0 150 150 0 150 0 0~gge1~0","COPPERAREA~1~1~GND~M 4 5 L 50 5 L50,45 L 4 45 Z~1~solid~gge3~spoke~none~~0~~1~1~1~1~yes~0","SOLIDREGION~2~A~M55 55 L65 55 L65 75 L55 75 Z~solid~gge4~~~~0","ARC~1~1~N~M 70 70 A 15 15 0 0 1 100 70~~gge5~0"]}`
	d, e := Import("s.json", []byte(src))
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Project.Zones) != 2 || len(d.Project.Tracks) != 1 || len(d.Project.Tracks[0].Points) < 40 {
		t.Fatal("bad expansion")
	}
	if d.Project.Tracks[0].Points[0] != (Point{17.78, 17.78}) || d.Project.Tracks[0].Points[len(d.Project.Tracks[0].Points)-1] != (Point{25.4, 17.78}) {
		t.Fatal(d.Project.Tracks)
	}
	out, e := Export(d.Project, "easyeda_pcb")
	if e != nil {
		t.Fatal(e)
	}
	v, e := Import(out.Name, out.Data)
	if e != nil || len(v.Project.Zones) != 2 || !sameCopper(d.Project, v.Project) {
		t.Fatal(e, "changed path")
	}
	for _, mut := range []string{"M 4 5 L 50 ", "M1 2 L nonsense Z", "M 1 1 L 1 2 Z Z", "M 1 2 Q 1 2 2 3 Z"} {
		if _, err := Import("bad.json", []byte(strings.Replace(src, "M 4 5 L 50 5 L50,45 L 4 45 Z", mut, 1))); err == nil {
			t.Error("malformed polygon silently ignored", mut)
		}
	}
}
func TestZoneBoundary(t *testing.T) {
	p := Example("led")
	q, e := Apply(p, Command{Op: "zone", Layer: 0, Net: "GND", Points: Rect(1, 1, 5, 5)})
	if e != nil {
		t.Fatal(e)
	}
	out, e := Export(q, "easyeda_pcb")
	if e != nil || !strings.Contains(string(out.Data), "COPPERAREA") {
		t.Fatal(e)
	}
	if _, e = Apply(p, Command{Op: "zone", Net: "GND", Points: []Point{{1, 1}, {3, 3}, {3, 1}, {1, 3}}}); e == nil {
		t.Fatal("invalid geometry accepted")
	}
}
