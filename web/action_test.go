package web

import (
	"bytes"
	w "github.com/bkMoon1024/circuit-weave"
	"testing"
)

func TestOfflineIncludesOnlyEscapedData(t *testing.T) {
	l := w.Lesson{Title: "</script><b>test</b>", Key: "id"}
	tape := w.Start(w.Example("led"))
	html, e := Gallery([]Case{{l, tape}})
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(html, []byte(l.Title)) || bytes.Count(html, []byte("</script>")) != 1 {
		t.Fatal("unescaped data")
	}
	if bytes.Contains(html, []byte("import ")) || bytes.Contains(html, []byte("fetch(")) {
		t.Fatal("player is not standalone")
	}
}
