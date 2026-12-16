// Command weave converts and verifies structured teaching designs.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	w "github.com/bkMoon1024/circuit-weave"
	"github.com/bkMoon1024/circuit-weave/web"
	"io"
	"os"
	"path/filepath"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	example := flag.String("example", "", "led, layers, rc, divider, logic, bank, timer or clockdiv")
	input := flag.String("in", "", "KiCad or EasyEDA Standard design")
	export := flag.String("export", "", "kicad_pcb, kicad_sch, easyeda_pcb, easyeda_sch, kicad_mod, kicad_sym")
	target := flag.String("out", "", "new output path, default stdout")
	inspect := flag.Bool("check", false, "run DRC and connectivity checks")
	sim := flag.Bool("simulate", false, "solve using default stimulus")
	cmd := flag.String("apply", "", "JSON command array, or - for stdin")
	gallery := flag.Bool("gallery", false, "write a standalone HTML player with all experiments")
	tape := flag.Bool("steps", false, "write recorded actions for -example")
	flag.Parse()
	if *gallery {
		list, e := web.Examples()
		if e != nil {
			return e
		}
		b, e := web.Gallery(list)
		if e != nil {
			return e
		}
		return save(*target, b)
	}
	if *tape {
		t, e := w.Demonstrate(*example)
		if e != nil {
			return e
		}
		b, e := json.Marshal(t)
		if e != nil {
			return e
		}
		return save(*target, b)
	}
	if (*example == "") == (*input == "") {
		return fmt.Errorf("choose exactly one of -example or -in")
	}
	var p w.Project
	if *input != "" {
		h, e := os.Open(*input)
		if e != nil {
			return e
		}
		defer h.Close()
		b, e := io.ReadAll(io.LimitReader(h, (12<<20)+1))
		if e != nil {
			return e
		}
		d, e := w.Import(filepath.Base(*input), b)
		if e != nil {
			return e
		}
		p = d.Project
		for _, s := range d.Warnings {
			fmt.Fprintln(os.Stderr, s)
		}
	} else {
		p = w.Example(*example)
		if len(p.Parts) == 0 {
			return fmt.Errorf("unknown example")
		}
	}
	if *cmd != "" {
		b := []byte(*cmd)
		var e error
		if *cmd == "-" {
			b, e = io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
			if e != nil {
				return e
			}
		}
		var ops []w.Command
		if e = json.Unmarshal(b, &ops); e != nil {
			return e
		}
		for i, c := range ops {
			p, e = w.Apply(p, c)
			if e != nil {
				return fmt.Errorf("command %d: %w", i+1, e)
			}
		}
	}
	var data []byte
	if *export != "" {
		f, e := w.Export(p, *export)
		if e != nil {
			return e
		}
		data = f.Data
		for _, s := range f.Warnings {
			fmt.Fprintln(os.Stderr, s)
		}
	} else {
		var val any = p
		if *inspect {
			val = w.Check(p)
		} else if *sim {
			s, e := w.Simulate(p, w.DefaultStimulus(p))
			if e != nil {
				return e
			}
			val = s
		}
		b, e := json.MarshalIndent(val, "", "  ")
		if e != nil {
			return e
		}
		data = append(b, '\n')
	}
	return save(*target, data)
}
func save(target string, data []byte) error {
	if target == "" {
		_, e := os.Stdout.Write(data)
		return e
	}
	h, e := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if e != nil {
		return e
	}
	_, e = h.Write(data)
	if ce := h.Close(); e == nil {
		e = ce
	}
	return e
}
