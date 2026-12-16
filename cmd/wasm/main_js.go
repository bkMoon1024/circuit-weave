//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"syscall/js"

	w "github.com/bkMoon1024/circuit-weave"
)

type request struct {
	Package   w.Package   `json:"package"`
	Source    string      `json:"source"`
	License   string      `json:"license"`
	Alternate bool        `json:"alternate"`
	Op        string      `json:"op"`
	Project   w.Project   `json:"project"`
	Other     w.Project   `json:"other"`
	Command   w.Command   `json:"command"`
	Stimulus  w.Stimulus  `json:"stimulus"`
	File      w.File      `json:"file"`
	Format    string      `json:"format"`
	Example   string      `json:"example"`
	BOM       []w.BOMItem `json:"bom"`
}

func run(r request) (any, error) {
	switch r.Op {
	case "instantiate":
		return r.Package.Instantiate(r.Command.ID, r.Command.At)
	case "library":
		return w.Library(), nil
	case "example":
		if r.Example == "blank" {
			return w.New("Untitled"), nil
		}
		p := w.Example(r.Example)
		if len(p.Parts) == 0 {
			return nil, errors.New("unknown example")
		}
		return p, nil
	case "demo":
		return w.Demonstrate(r.Example)
	case "import":
		return w.Import(r.File.Name, r.File.Data)
	}
	if e := r.Project.Validate(); e != nil {
		return nil, e
	}
	switch r.Op {
	case "reconstruct":
		return w.Reconstruct(r.Project, r.BOM)
	case "optimize":
		return w.Optimize(r.Project, r.Alternate)
	case "pack":
		part := r.Project.Part(r.Command.ID)
		if part == nil {
			return nil, errors.New("component missing")
		}
		return w.Pack(*part, r.Source, r.License)
	case "inspect":
		return map[string]any{"nets": r.Project.Nets(), "bom": r.Project.BOM(), "hash": r.Project.Hash()}, nil
	case "apply":
		return w.Apply(r.Project, r.Command)
	case "check":
		return w.Check(r.Project), nil
	case "compare":
		if e := r.Other.Validate(); e != nil {
			return nil, e
		}
		return w.Compare(r.Project, r.Other), nil
	case "export":
		return w.Export(r.Project, r.Format)
	case "simulate":
		return w.Simulate(r.Project, r.Stimulus)
	case "match":
		return w.MatchBOM(r.Project, r.BOM), nil
	}
	return nil, errors.New("unknown call")
}
func call(_ js.Value, args []js.Value) any {
	if len(args) != 1 || args[0].Type() != js.TypeString {
		return `{"error":"expected one JSON request"}`
	}
	data := args[0].String()
	if len(data) > 20<<20 {
		return `{"error":"request too large"}`
	}
	dec := json.NewDecoder(bytes.NewBufferString(data))
	dec.DisallowUnknownFields()
	var r request
	if e := dec.Decode(&r); e != nil {
		b, _ := json.Marshal(map[string]string{"error": e.Error()})
		return string(b)
	}
	if dec.Decode(new(any)) != io.EOF {
		return `{"error":"unexpected trailing data"}`
	}
	value, e := run(r)
	res := map[string]any{"value": value}
	if e != nil {
		res = map[string]any{"error": e.Error()}
	}
	b, e := json.Marshal(res)
	if e != nil {
		return `{"error":"serialization failed"}`
	}
	return string(b)
}
func main() {
	done := make(chan struct{})
	api := js.FuncOf(call)
	stop := js.FuncOf(func(js.Value, []js.Value) any { close(done); return nil })
	js.Global().Set("circuitWeaveInvoke", api)
	js.Global().Set("circuitWeaveStop", stop)
	<-done
	js.Global().Delete("circuitWeaveInvoke")
	js.Global().Delete("circuitWeaveStop")
	api.Release()
	stop.Release()
}
