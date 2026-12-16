// Package web serves the browser SDK and makes portable lesson players.
package web

import (
	"embed"
	"encoding/json"
	"fmt"
	w "github.com/bkMoon1024/circuit-weave"
	"html"
	"strings"
)

//go:embed playback.mjs view.mjs mesh.mjs pcb.mjs review.mjs review.css
var Files embed.FS

type Case struct {
	Lesson w.Lesson `json:"lesson"`
	Tape   w.Tape   `json:"tape"`
}

func Examples() ([]Case, error) {
	var out []Case
	for _, lesson := range w.Lessons() {
		t, e := w.Demonstrate(lesson.Key)
		if e != nil {
			return nil, e
		}
		out = append(out, Case{lesson, t})
	}
	return out, nil
}
func Gallery(cases []Case) ([]byte, error) {
	if len(cases) == 0 {
		return nil, fmt.Errorf("at least one case required")
	}
	for _, item := range cases {
		if e := item.Tape.Verify(); e != nil {
			return nil, e
		}
	}
	data, e := json.Marshal(cases)
	if e != nil {
		return nil, e
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + html.EscapeString(cases[0].Lesson.Title) + ` · Circuit Weave</title><style>body{margin:0}`)
	css, e := Files.ReadFile("review.css")
	if e != nil {
		return nil, e
	}
	b.Write(css)
	b.WriteString(`</style><div id="review"></div><script type="module">` + "\n")
	for _, mod := range []string{"playback.mjs", "mesh.mjs", "pcb.mjs", "view.mjs", "review.mjs"} {
		src, e := Files.ReadFile(mod)
		if e != nil {
			return nil, e
		}
		for _, line := range strings.Split(string(src), "\n") {
			if !strings.HasPrefix(line, "import ") {
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}
	}
	b.WriteString(`review(document.getElementById('review'),`)
	b.Write(data)
	b.WriteString(`, {mode:"pcb"});</script></html>`)
	return []byte(b.String()), nil
}
