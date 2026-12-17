package weave

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Tape retains one immutable snapshot per distinct design. Step 0 is the
// starting state. Viewing any step does not execute a model or a command.
type Tape struct {
	Build   *Construction      `json:"build,omitempty"`
	Version int                `json:"version"`
	States  map[string]Project `json:"states"`
	Steps   []Step             `json:"steps"`
}
type Step struct {
	Stage    string    `json:"stage,omitempty"`
	Analysis *Analysis `json:"analysis,omitempty"`
	Number   int       `json:"number"`
	Revision int       `json:"revision"`
	Hash     string    `json:"hash"`
	Actor    string    `json:"actor"`
	Text     string    `json:"text"`
	Status   string    `json:"status"`
	Detail   string    `json:"detail,omitempty"`
	Command  Command   `json:"command"`
	Stimulus *Stimulus `json:"stimulus,omitempty"`
	Solution *Solution `json:"solution,omitempty"`
	Report   *Report   `json:"report,omitempty"`
	Related  int       `json:"related,omitempty"`
	Task     string    `json:"task,omitempty"`
}

func Start(p Project) Tape {
	h := p.Hash()
	return Tape{Version: Version, States: map[string]Project{h: p.Clone()}, Steps: []Step{{Hash: h, Actor: "system", Text: "初始工程", Status: "ok", Command: Command{Op: "start"}}}}
}
func (t Tape) At(i int) (Project, error) {
	if i < 0 || i >= len(t.Steps) {
		return Project{}, errors.New("step out of range")
	}
	if t.Build != nil {
		p, err := t.assemble(i)
		if err != nil || p.Hash() != t.Steps[i].Hash {
			return Project{}, errors.New("inconsistent construction state")
		}
		return p.Clone(), nil
	}
	p, ok := t.States[t.Steps[i].Hash]
	if !ok {
		return Project{}, errors.New("snapshot missing")
	}
	return p.Clone(), nil
}
func (t Tape) Head() Project { p, _ := t.At(len(t.Steps) - 1); return p }
func (c Command) validTasks() bool {
	return len(c.Tasks) == 0 || c.Op == "reply" && len(c.Tasks) <= 256 && !slices.ContainsFunc(c.Tasks, func(title string) bool { return len(title) > 2048 || title == "" })
}
func (s *Solution) validRecording() bool {
	if s == nil {
		return true
	}
	if _, ok := s.Volts[s.Probe]; !ok || s.Probe == "" || s.Current == nil || s.Power == nil || len(s.Wave) > 1001 {
		return false
	}
	for _, group := range []map[string]float64{s.Volts, s.Current, s.Power} {
		for _, value := range group {
			if !finite(value) {
				return false
			}
		}
	}
	for i, v := range s.Wave {
		if !finite(v.T) || !finite(v.V) || v.T < 0 || i > 0 && v.T <= s.Wave[i-1].T {
			return false
		}
	}
	for _, samples := range s.Traces {
		if len(samples) != len(s.Wave) || slices.ContainsFunc(samples, func(r Reading) bool { return !finite(r.I) || !finite(r.P) || !finite(r.V) }) {
			return false
		}
	}
	for _, values := range s.Channels {
		if len(values) != len(s.Wave) || slices.ContainsFunc(values, func(v float64) bool { return !finite(v) }) {
			return false
		}
	}
	return true
}
func (t Tape) Verify() error {
	if t.Version != Version || len(t.Steps) == 0 || len(t.States) == 0 {
		return errors.New("invalid tape header")
	}
	if t.Build != nil {
		if err := t.verifyBuild(); err != nil {
			return err
		}
	}
	for h, p := range t.States {
		if h == "" || p.Hash() != h || p.Validate() != nil {
			return fmt.Errorf("invalid state %s", h)
		}
	}
	for i, s := range t.Steps {
		if !s.Solution.validRecording() {
			return fmt.Errorf("step %d: invalid measurement", i)
		}
		if !s.Analysis.valid() {
			return fmt.Errorf("step %d: invalid analysis table", i)
		}
		if !s.Command.validTasks() {
			return fmt.Errorf("step %d: invalid plan", i)
		}
		if _, ok := t.States[s.Hash]; (!ok && t.Build == nil) || s.Number != i || s.Revision < 0 || s.Command.Op == "" || s.Actor == "" || !slices.Contains([]string{"ok", "rejected", "failed", "cancelled"}, s.Status) {
			return fmt.Errorf("step %d: broken index", i)
		}
		if i == 0 {
			if s.Revision != 0 || s.Command.Op != "start" {
				return errors.New("invalid initial step")
			}
			continue
		}
		prev := t.Steps[i-1]
		expected := prev.Revision
		if s.Hash != prev.Hash {
			expected++
		}
		if s.Revision != expected || s.Status == "rejected" && s.Hash != prev.Hash || s.Related < 0 || s.Related >= i {
			return fmt.Errorf("step %d: inconsistent revision", i)
		}
	}
	return nil
}
func (s Step) IsRestore() bool {
	c := s.Command
	return s.Status == "ok" && (c.Op == "restore" || (c.Op == "undo" || c.Op == "redo") && (c.Label == "restore" || c.Label == "clear"))
}

func (t Tape) history() ([]int, []int) {
	var undo, redo []int
	for i, s := range t.Steps {
		if i == 0 || s.Revision == t.Steps[i-1].Revision && !s.IsRestore() {
			continue
		}
		switch s.Command.Op {
		case "undo":
			if len(undo) > 0 {
				redo = append(redo, undo[len(undo)-1])
				undo = undo[:len(undo)-1]
			}
		case "redo":
			if len(redo) > 0 {
				undo = append(undo, redo[len(redo)-1])
				redo = redo[:len(redo)-1]
			}
		default:
			undo = append(undo, i)
			redo = nil
		}
	}
	return undo, redo
}
func (t Tape) CanUndo(actor string) bool {
	a, _ := t.history()
	return len(a) > 0 && t.Steps[a[len(a)-1]].Actor == actor
}
func (t *Tape) Record(actor, text string, c Command, in *Stimulus) error {
	if t.Build != nil {
		return errors.New("read-only construction: start a new tape from the selected state")
	}
	if !c.validTasks() {
		return errors.New("invalid task list")
	}
	n := len(t.Steps)
	if n == 0 {
		return errors.New("no baseline")
	}
	prev := t.Steps[n-1]
	p, ok := t.States[prev.Hash]
	if !ok {
		return errors.New("missing head")
	}
	c.Part = c.Part.Clone()
	c.Tasks = slices.Clone(c.Tasks)
	c.Ports = slices.Clone(c.Ports)
	c.Points = slices.Clone(c.Points)
	c.Layers = slices.Clone(c.Layers)
	if c.Rules != nil {
		rules := *c.Rules
		c.Rules = &rules
	}
	step := Step{Number: n, Revision: prev.Revision, Hash: prev.Hash, Actor: actor, Text: text, Command: c, Status: "ok"}
	next := p
	var err error
	switch c.Op {
	case "note", "ask", "reply", "takeover", "handoff", "pause", "resume", "cancel", "submit", "plan", "feedback", "finish", "select":
	case "clear":
		if actor != "student" && actor != "teacher" {
			err = errors.New("清空需由本人确认")
			break
		}
		next = p.Blank()
		step.Detail = fmt.Sprintf("已清空 %d 个器件、%d 个网络、%d 条走线、%d 个过孔和 %d 个铜区。板框与层叠已恢复默认。", len(p.Parts), len(p.Nets()), len(p.Tracks), len(p.Vias), len(p.Zones))
	case "check":
		r := Check(p)
		step.Report = &r
		if r.Errors > 0 {
			step.Status = "failed"
		}
		step.Detail = fmt.Sprintf("%d 个错误 · %d 处未布通 · 走线 %.2f mm", r.Errors, r.Unrouted, r.Length)
	case "simulate":
		if in == nil {
			v := DefaultStimulus(p)
			in = &v
		}
		input := *in
		input.Channels = slices.Clone(in.Channels)
		if in.Trigger != nil {
			x := *in.Trigger
			input.Trigger = &x
		}
		input.Switches = maps.Clone(in.Switches)
		input.Knobs = maps.Clone(in.Knobs)
		step.Stimulus = &input
		var sol Solution
		sol, err = Simulate(p, *in)
		if err == nil {
			step.Solution = &sol
			step.Detail = fmt.Sprintf("%s 对 %s %.4g V", sol.Probe, sol.Reference, sol.Volts[sol.Probe])
		}
	case "undo", "redo":
		undo, redo := t.history()
		ix := undo
		if c.Op == "redo" {
			ix = redo
		}
		if len(ix) == 0 {
			err = errors.New("没有可撤销或重做的变更")
			break
		}
		pos := ix[len(ix)-1]
		step.Related = pos
		if actor == "agent" && t.Steps[pos].Actor != "agent" {
			err = errors.New("Agent 不能撤销他人的修改")
			break
		}
		if c.Op == "undo" {
			pos--
		}
		next, err = t.At(pos)
		action := t.Steps[step.Related].Command.Op
		if err == nil && (action == "restore" || action == "clear") {
			step.Command.Label = action
			for i := pos; i >= 0 && t.Steps[i].Revision == t.Steps[pos].Revision; i-- {
				previous := t.Steps[i]
				if step.Stimulus == nil && previous.Stimulus != nil && previous.Status == "ok" {
					step.Stimulus = previous.Stimulus
					step.Solution = previous.Solution
				}
				if step.Report == nil {
					step.Report = previous.Report
				}
				if previous.IsRestore() || previous.Command.Op == "clear" {
					break
				}
			}
		}
	default:
		next, err = Apply(p, c)
		if err == nil && c.Op == "track" && c.From != "" && len(next.Tracks) > len(p.Tracks) {
			tr := next.Tracks[len(next.Tracks)-1]
			step.Command.ID = tr.ID
			step.Command.Net = tr.Net
			step.Command.Width = tr.Width
			step.Command.Points = slices.Clone(tr.Points)
		}
	}
	if err != nil {
		step.Status = "rejected"
		step.Detail = err.Error()
	} else if h := next.Hash(); h != step.Hash {
		step.Revision++
		step.Hash = h
		t.States[h] = next
	}
	t.Steps = append(t.Steps, step)
	return err
}
func (t Tape) Prefix(i int) (Tape, error) {
	if t.Build != nil {
		return Tape{}, errors.New("use At to copy a construction step")
	}
	if _, err := t.At(i); err != nil {
		return Tape{}, err
	}
	o := Tape{Version: t.Version, States: map[string]Project{}, Steps: slices.Clone(t.Steps[:i+1])}
	for n := range o.Steps {
		s := &o.Steps[n]
		s.Analysis = s.Analysis.Clone()
		if _, ok := o.States[s.Hash]; !ok {
			o.States[s.Hash] = t.States[s.Hash].Clone()
		}
		s.Command.Part = s.Command.Part.Clone()
		s.Command.Tasks = slices.Clone(s.Command.Tasks)
		s.Command.Ports = slices.Clone(s.Command.Ports)
		s.Command.Points = slices.Clone(s.Command.Points)
		s.Command.Layers = slices.Clone(s.Command.Layers)
		if s.Command.Rules != nil {
			r := *s.Command.Rules
			s.Command.Rules = &r
		}
		if s.Stimulus != nil {
			v := *s.Stimulus
			v.Channels = slices.Clone(v.Channels)
			if v.Trigger != nil {
				x := *v.Trigger
				v.Trigger = &x
			}
			v.Switches = maps.Clone(v.Switches)
			v.Knobs = maps.Clone(v.Knobs)
			s.Stimulus = &v
		}
		if s.Solution != nil {
			v := *s.Solution
			v.Current = maps.Clone(v.Current)
			v.Power = maps.Clone(v.Power)
			v.Volts = maps.Clone(v.Volts)
			v.Wave = slices.Clone(v.Wave)
			if v.Stop != nil {
				x := *v.Stop
				v.Stop = &x
			}
			v.Traces = maps.Clone(v.Traces)
			v.Channels = maps.Clone(v.Channels)
			for name, samples := range v.Channels {
				v.Channels[name] = slices.Clone(samples)
			}
			for id, readings := range v.Traces {
				v.Traces[id] = slices.Clone(readings)
			}
			s.Solution = &v
		}
		if s.Report != nil {
			r := *s.Report
			r.Issues = slices.Clone(r.Issues)
			s.Report = &r
		}
	}
	return o, nil
}
func Demonstrate(key string) (Tape, error) {
	p := Example(key)
	if len(p.Parts) == 0 {
		return Tape{}, errors.New("unknown example")
	}
	start := p.Clone()
	start.Parts = []Part{}
	start.Tracks = []Track{}
	start.Vias = []Via{}
	start.Wires = []Wire{}
	t := Start(start)
	rec := func(text string, c Command) error { return t.Record("example", text, c, nil) }
	for _, part := range p.Clone().Parts {
		for i := range part.Pins {
			part.Pins[i].Net = ""
		}
		if e := rec("放置 "+part.ID+" · "+part.Label, Command{Op: "place", ID: part.ID, Part: part, At: part.At}); e != nil {
			return t, e
		}
	}
	nets := p.Nets()
	for _, name := range keys(nets) {
		refs := nets[name]
		if len(refs) == 1 {
			if e := rec("标记网络 "+name, Command{Op: "label", From: refs[0], Net: name}); e != nil {
				return t, e
			}
		}
		for i := 1; i < len(refs); i++ {
			if e := rec("连接 "+refs[i-1]+" 与 "+refs[i], Command{Op: "connect", From: refs[i-1], To: refs[i], Net: name}); e != nil {
				return t, e
			}
		}
	}
	for _, v := range p.Vias {
		if e := rec("放置过孔 "+v.ID, Command{Op: "via", ID: v.ID, Net: v.Net, At: v.At, Start: v.Start, End: v.End, Width: v.Width, Hole: v.Hole}); e != nil {
			return t, e
		}
	}
	for _, tr := range p.Tracks {
		if e := rec("布线 "+tr.Net+" · "+p.Layers[tr.Layer].Name, Command{Op: "track", ID: tr.ID, Net: tr.Net, Layer: tr.Layer, Width: tr.Width, Points: tr.Points}); e != nil {
			return t, e
		}
	}
	if key == "led" || key == "layers" {
		id := p.Tracks[0].ID
		if key == "layers" {
			id = p.Vias[0].ID
		}
		if e := rec("故障实验 · 移除 "+id, Command{Op: "remove", ID: id}); e != nil {
			return t, e
		}
		if e := rec("检查断点并定位未连网络", Command{Op: "check"}); e != nil {
			return t, e
		}
		if e := rec("撤销移除，恢复导电路径", Command{Op: "undo"}); e != nil {
			return t, e
		}
	}
	if e := rec("核对连接与设计规则", Command{Op: "check"}); e != nil {
		return t, e
	}
	o := DefaultStimulus(p)
	simulate := func(title string) error {
		v := o
		v.Switches = map[string]bool{}
		for k, b := range o.Switches {
			v.Switches[k] = b
		}
		return t.Record("example", title, Command{Op: "simulate"}, &v)
	}
	if len(o.Switches) > 0 {
		if e := simulate("开关断开时测量"); e != nil {
			return t, e
		}
		o.Switches["SW1"] = true
		if key == "bank" {
			o.Probe = "LED3"
			o.Switches["SW3"] = true
			o.Switches["SW6"] = true
			o.Switches["SW8"] = true
		}
		if key == "logic" {
			if e := simulate("只闭合 SW1"); e != nil {
				return t, e
			}
			o.Switches["SW2"] = true
			if e := simulate("两个输入均为高电平"); e != nil {
				return t, e
			}
			o.Switches["SW1"] = false
		}
	}
	if e := simulate(strings.TrimSpace("测量 " + o.Probe + " 网络并记录结果")); e != nil {
		return t, e
	}
	return t, t.Verify()
}
