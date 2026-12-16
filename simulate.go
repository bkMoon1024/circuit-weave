package weave

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type Trigger struct {
	Edge  string  `json:"edge"`
	Level float64 `json:"level"`
}
type Stop struct {
	Index int     `json:"index"`
	Time  float64 `json:"time"`
	Edge  string  `json:"edge"`
}
type Reading struct {
	V float64 `json:"v,omitempty"`
	I float64 `json:"i"`
	P float64 `json:"p"`
}
type Stimulus struct {
	Channels []string           `json:"channels,omitempty"`
	Trigger  *Trigger           `json:"trigger,omitempty"`
	Switches map[string]bool    `json:"switches,omitempty"`
	Knobs    map[string]float64 `json:"knobs,omitempty"`
	Probe    string             `json:"probe,omitempty"`
	Duration float64            `json:"duration,omitempty"`
	Samples  int                `json:"samples,omitempty"`
	Physical bool               `json:"physical,omitempty"`
}
type Sample struct {
	T float64 `json:"t"`
	V float64 `json:"v"`
}
type Solution struct {
	Channels  map[string][]float64 `json:"channels,omitempty"`
	Traces    map[string][]Reading `json:"traces,omitempty"`
	Stop      *Stop                `json:"stop,omitempty"`
	Volts     map[string]float64   `json:"volts"`
	Current   map[string]float64   `json:"current"`
	Power     map[string]float64   `json:"power"`
	Wave      []Sample             `json:"wave"`
	Probe     string               `json:"probe"`
	Reference string               `json:"reference"`
	Model     string               `json:"model"`
}
type device struct {
	part          Part
	pins          []int
	memory        float64
	high          bool
	clockHigh     bool
	slope, offset float64
}
type solver struct {
	index    map[string]int
	names    []string
	parts    []device
	mat      [][]float64
	x, guess []float64
	inputs   Stimulus
}

// ValidateStimulus checks device models, channels and sample limits without
// integrating the circuit. It cannot predict numerical convergence.
func ValidateStimulus(p Project, in Stimulus) error {
	_, err := prepare(p, in)
	return err
}

func prepare(p Project, in Stimulus) (*solver, error) {
	if in.Duration > 0 && in.Samples == 0 {
		in.Samples = 121
	}
	if e := p.Validate(); e != nil {
		return nil, e
	}
	if len(p.Parts) > 256 || in.Samples < 0 || in.Samples > 1001 || !finite(in.Duration) || in.Duration < 0 || in.Duration > 3600 || in.Duration > 0 && in.Duration < 1e-10 {
		return nil, errors.New("仿真参数超出范围")
	}
	if in.Duration > 0 && in.Samples == 1 || in.Trigger != nil && (in.Duration == 0 || !finite(in.Trigger.Level) || !slices.Contains([]string{"rising", "falling"}, in.Trigger.Edge)) {
		return nil, errors.New("触发条件需要瞬态采样和有效的边沿")
	}
	if in.Physical && slices.ContainsFunc(p.Zones, func(z Zone) bool { return !z.Keepout && !p.filled(z.ID) }) {
		return nil, errors.New("未复核的铺铜不能用于实际连通性仿真")
	}
	if in.Physical && Check(p).Errors != 0 {
		return nil, errors.New("PCB 存在断路或设计违规，请先检查实际连接")
	}
	for id := range in.Switches {
		if c := p.Part(id); c == nil || c.Kind != "switch" {
			return nil, fmt.Errorf("%s 不是开关", id)
		}
	}
	for id, v := range in.Knobs {
		if c := p.Part(id); c == nil || c.Kind != "pot" || !(v >= 0 && v <= 1) {
			return nil, fmt.Errorf("%s 调节量无效", id)
		}
	}
	ground := ""
	for _, c := range p.Parts {
		if c.Kind == "ground" && !c.DNP {
			ground = c.Pins[0].Net
			break
		}
	}
	nets := p.Nets()
	for _, k := range []string{"0", "GND", "VSS", "地"} {
		if ground == "" && nets[k] != nil {
			ground = k
		}
	}
	if ground == "" {
		for _, c := range p.Parts {
			if (c.Kind == "source" || c.Kind == "clock" || c.Kind == "sine") && len(c.Pins) == 2 {
				if neg := c.Pin("2"); neg != nil {
					ground = neg.Net
				}
				break
			}
		}
	}
	if ground == "" || len(nets) < 2 || len(nets) > 96 {
		return nil, errors.New("需要参考地和 2 至 96 个网络")
	}
	if in.Probe != "" && nets[in.Probe] == nil {
		return nil, errors.New("找不到测量网络")
	}
	if len(in.Channels) > 4 {
		return nil, errors.New("最多同时记录四个网络")
	}
	for i, net := range in.Channels {
		if nets[net] == nil || slices.Contains(in.Channels[:i], net) {
			return nil, errors.New("测量通道不存在或重复")
		}
	}
	s := &solver{inputs: in, index: map[string]int{ground: 0}, names: []string{ground}}
	for _, k := range keys(nets) {
		if k != ground {
			s.index[k] = len(s.names)
			s.names = append(s.names, k)
		}
	}
	if len(s.names)*len(s.names)*len(s.names)*max(1, in.Samples) > 40000000 {
		return nil, errors.New("计算量过大，请减少采样数")
	}
	for _, c := range p.Parts {
		if c.DNP {
			continue
		}
		f, ok := FamilyOf(c.Kind)
		if !ok || c.Model == "" || c.Model != f.Behavior || len(c.Pins) != len(f.Pins) {
			return nil, fmt.Errorf("%s 缺少行为模型或引脚映射", c.ID)
		}
		if slices.Contains([]string{"resistor", "inductor", "capacitor", "pot", "sine", "clock", "led", "diode", "npn", "opamp"}, c.Kind) && c.Value <= 0 {
			return nil, fmt.Errorf("%s 需要正值参数", c.ID)
		}
		d := device{part: c}
		order, e := modelPins(c, f)
		if e != nil {
			return nil, e
		}
		for k, pin := range order {
			if pin == nil {
				return nil, fmt.Errorf("%s 缺少引脚 %d 的模型映射", c.ID, k+1)
			}
			if pin.Net == "" && c.Kind != "header" {
				return nil, fmt.Errorf("%s.%s 未连接", c.ID, pin.Num)
			}
			d.pins = append(d.pins, s.index[pin.Net])
		}
		if slices.Contains([]string{"source", "clock", "sine"}, c.Kind) && d.pins[0] == d.pins[1] {
			return nil, fmt.Errorf("%s 电源两端短接", c.ID)
		}
		if c.Kind == "ground" && d.pins[0] != 0 {
			return nil, errors.New("存在未连接的参考地")
		}
		s.parts = append(s.parts, d)
	}
	if s.inputs.Probe == "" {
		s.inputs.Probe = s.names[1]
		for _, key := range []string{"OUT", "LED"} {
			if _, ok := s.index[key]; ok {
				s.inputs.Probe = key
				break
			}
		}
	}
	if in.Samples*len(s.parts) > 24000 {
		return nil, errors.New("波形通道过多，请减少采样点")
	}
	if in.Samples > 0 && len(in.Channels) == 4 && !slices.Contains(in.Channels, s.inputs.Probe) {
		return nil, errors.New("含主探针最多共四个测量通道")
	}
	if in.Samples > 1 && in.Duration <= 0 {
		return nil, errors.New("波形需要正的仿真时长")
	}
	// A capacitor wired across a constant source starts at the imposed DC voltage.
	for i := range s.parts {
		cap := &s.parts[i]
		if cap.part.Kind != "capacitor" {
			continue
		}
		for _, src := range s.parts {
			if src.part.Kind != "source" {
				continue
			}
			if cap.pins[0] == src.pins[0] && cap.pins[1] == src.pins[1] {
				cap.memory = src.part.Value
			}
			if cap.pins[0] == src.pins[1] && cap.pins[1] == src.pins[0] {
				cap.memory = -src.part.Value
			}
		}
	}
	n := len(s.names)
	s.x = make([]float64, n)
	s.guess = make([]float64, n)
	s.mat = make([][]float64, n)
	for i := range s.mat {
		s.mat[i] = make([]float64, n+1)
	}
	return s, nil
}
func modelPins(c Part, f Family) ([]*Pin, error) {
	if len(c.Ports) > 0 {
		if !c.portsValid() {
			return nil, fmt.Errorf("%s 引脚分配不完整", c.ID)
		}
		pins := make([]*Pin, len(c.Ports))
		for i, v := range c.Ports {
			pins[i] = c.Pin(v)
		}
		return pins, nil
	}
	pins := make([]*Pin, len(f.Pins))
	byName := map[string]*Pin{}
	paired := c.Kind == "led" || c.Kind == "diode" || c.Kind == "source" || c.Kind == "clock" || c.Kind == "sine"
	for i := range c.Pins {
		num := strconv.Itoa(i + 1)
		pins[i] = c.Pin(num)
		if pins[i] == nil {
			return nil, fmt.Errorf("%s 缺少引脚 %s 的模型映射", c.ID, num)
		}
		if !paired {
			continue
		}
		name := strings.ToUpper(strings.TrimSpace(c.Pins[i].Name))
		switch name {
		case "ANODE":
			name = "A"
		case "CATHODE":
			name = "K"
		case "-":
			name = "−"
		}
		if slices.Contains(f.Pins, name) {
			if byName[name] != nil {
				return nil, fmt.Errorf("%s 的引脚极性重复", c.ID)
			}
			byName[name] = &c.Pins[i]
		}
	}
	if len(byName) > 0 {
		if len(byName) != len(pins) {
			return nil, fmt.Errorf("%s 的极性标识不完整", c.ID)
		}
		for i, name := range f.Pins {
			pins[i] = byName[name]
		}
	}
	return pins, nil
}
func (s *solver) branch(a, b int, g, offset float64) {
	n := len(s.names)
	s.mat[a][a] += g
	s.mat[b][b] += g
	s.mat[a][b] -= g
	s.mat[b][a] -= g
	s.mat[a][n] -= offset
	s.mat[b][n] += offset
}
func (s *solver) drive(a, b int, v, r float64) { s.branch(a, b, 1/r, -v/r) }
func (s *solver) solve() error {
	a := s.mat
	n := len(a)
	for i := 1; i < n; i++ {
		best := i
		for j := i + 1; j < n; j++ {
			if math.Abs(a[j][i]) > math.Abs(a[best][i]) {
				best = j
			}
		}
		if math.Abs(a[best][i]) < 1e-16 {
			return errors.New("电路奇异，请检查悬空节点")
		}
		a[i], a[best] = a[best], a[i]
		for j := i + 1; j < n; j++ {
			if a[j][i] == 0 {
				continue
			}
			k := a[j][i] / a[i][i]
			for col := i; col <= n; col++ {
				a[j][col] -= k * a[i][col]
			}
		}
	}
	for i := n - 1; i >= 1; i-- {
		v := a[i][n]
		for j := i + 1; j < n; j++ {
			v -= a[i][j] * s.x[j]
		}
		s.x[i] = v / a[i][i]
		if !finite(s.x[i]) || math.Abs(s.x[i]) > 1e9 {
			return errors.New("节点电压超出求解范围")
		}
	}
	return nil
}
func (s *solver) stamp(d *device, t, dt float64) {
	p := d.pins
	v := d.part.Value
	x := s.guess
	g, j := 0., 0.
	switch d.part.Kind {
	case "source", "sine", "clock":
		if d.part.Kind == "sine" {
			v = 5 * math.Sin(2*math.Pi*v*t)
		} else if d.part.Kind == "clock" {
			if math.Mod(t*v, 1) < .5 {
				v = 5
			} else {
				v = 0
			}
		}
		g = 1e5
		j = -g * v
	case "resistor":
		g = 1 / v
	case "switch":
		if s.inputs.Switches[d.part.ID] {
			g = 1e5
		}
	case "capacitor":
		if dt > 0 {
			g = v / dt
			j = -g * d.memory
		}
	case "inductor":
		if dt > 0 {
			g = dt / v
			j = d.memory
		} else {
			g = 1e5
		}
	case "diode", "led":
		if x[p[0]]-x[p[1]] > v {
			g = 1e4
			j = -g * v
		}
	case "pot":
		k, ok := s.inputs.Knobs[d.part.ID]
		if !ok {
			k = .5
		}
		s.branch(p[0], p[1], 1/math.Max(v*k, 1e-5), 0)
		s.branch(p[1], p[2], 1/math.Max(v*(1-k), 1e-5), 0)
		return
	case "timer":
		lo, hi := p[0], p[7]
		s.branch(hi, p[4], 1./5000, 0)
		s.branch(p[4], lo, 1./10000, 0)
		out := 0.
		if d.high {
			out = x[hi] - x[lo]
		} else {
			s.branch(p[6], lo, 1, 0)
		}
		s.drive(p[2], lo, out, 5)
		return
	case "buffer16":
		ref := p[33]
		supply := max(0., x[p[32]]-x[ref])
		for i := range 16 {
			rail := ref
			if x[p[2*i]]-x[ref] > supply*.5 {
				rail = p[32]
			}
			s.branch(p[2*i+1], rail, 1/.05, 0)
		}
		return
	case "and", "or", "xor", "not", "buffer", "nand", "nor", "xnor", "mux", "tff", "dff":
		ref := p[len(p)-1]
		a := x[p[0]]-x[ref] > 2.5
		b := x[p[1]]-x[ref] > 2.5
		high := d.high
		switch d.part.Kind {
		case "and":
			high = a && b
		case "or":
			high = a || b
		case "xor":
			high = a != b
		case "not":
			high = !a
		case "buffer":
			high = a
		case "nand":
			high = !(a && b)
		case "nor":
			high = !(a || b)
		case "xnor":
			high = a == b
		case "mux":
			high = a
			if x[p[2]]-x[ref] > 2.5 {
				high = b
			}
		}
		val := 0.
		if high {
			val = 5
		}
		s.drive(p[len(p)-2], ref, val, .05)
		return
	case "npn":
		if x[p[1]]-x[p[2]] > .65 {
			s.drive(p[1], p[2], .65, 100)
			if x[p[0]]-x[p[2]] < .2 {
				s.drive(p[0], p[2], .2, 5)
			} else {
				s.branch(p[0], p[2], 0, v*(x[p[1]]-x[p[2]]-.65)/100)
			}
		}
		return
	case "opamp":
		y := max(x[p[4]], min(x[p[3]], (x[p[0]]-x[p[1]])*v))
		s.drive(p[2], 0, y, 1)
		return
	default:
		return
	}
	d.slope = g
	d.offset = j
	s.branch(p[0], p[1], g, j)
}
func (s *solver) tick(t, dt float64) error {
	for i := range s.parts {
		d := &s.parts[i]
		if d.part.Kind != "timer" {
			continue
		}
		p := d.pins
		x := s.x
		v := x[p[7]] - x[p[0]]
		if t == 0 {
			d.high = true
		} else if x[p[3]]-x[p[0]] < .7 {
			d.high = false
		} else if x[p[1]]-x[p[0]] < v/3 {
			d.high = true
		} else if x[p[5]]-x[p[0]] > 2*v/3 {
			d.high = false
		}
	}
	for iter := 0; iter < 40; iter++ {
		copy(s.guess, s.x)
		for i, row := range s.mat {
			clear(row)
			row[i] = 1e-12
		}
		for i := range s.parts {
			s.stamp(&s.parts[i], t, dt)
		}
		if e := s.solve(); e != nil {
			return e
		}
		diff := 0.
		for i, v := range s.x {
			diff = max(diff, math.Abs(v-s.guess[i]))
		}
		if diff < 1e-7 {
			// All edge-triggered devices sample the same settled node vector.
			changed := false
			for j := range s.parts {
				d := &s.parts[j]
				if d.part.Kind != "dff" && d.part.Kind != "tff" {
					continue
				}
				high := func(port int) bool { return s.x[d.pins[port]]-s.x[d.pins[4]] > 2.5 }
				clock, next := high(1), d.high
				if high(2) {
					next = false
				} else if t > 0 && clock && !d.clockHigh {
					if d.part.Kind == "dff" {
						next = high(0)
					} else if high(0) {
						next = !next
					}
				}
				d.clockHigh = clock
				if next != d.high {
					changed = true
					d.high = next
				}
			}
			if changed {
				continue
			}
			for i := range s.parts {
				d := &s.parts[i]
				if len(d.pins) < 2 {
					continue
				}
				v := s.x[d.pins[0]] - s.x[d.pins[1]]
				switch d.part.Kind {
				case "capacitor":
					d.memory = v
				case "inductor":
					d.memory = d.slope*v + d.offset
				}
			}
			return nil
		}
	}
	return errors.New("仿真未收敛，请检查非线性元件与初始条件")
}

// Simulate solves a teaching model with backward Euler integration. Models use
// fixed diode drops, finite on-resistance and thresholded logic.
func Simulate(p Project, in Stimulus) (Solution, error) {
	s, e := prepare(p, in)
	if e != nil {
		return Solution{}, e
	}
	in = s.inputs
	probe := in.Probe
	out := Solution{Volts: map[string]float64{}, Current: map[string]float64{}, Power: map[string]float64{}, Reference: s.names[0], Probe: probe, Model: "teaching-v1", Wave: []Sample{}}
	samples := in.Samples
	if samples > 0 {
		out.Traces = map[string][]Reading{}
		if len(in.Channels) > 0 {
			out.Channels = map[string][]float64{}
			for _, name := range in.Channels {
				out.Channels[name] = make([]float64, 0, samples)
			}
		}
	}
	dt := 0.
	sub := 1
	if samples > 1 {
		dt = in.Duration / float64(samples-1)
		sub = 8
	}
	for i := 0; i < max(1, samples); i++ {
		if i == 0 {
			step := 0.
			if dt > 0 {
				step = min(1e-12, dt/1000)
			}
			e = s.tick(0, step)
		} else {
			for k := 1; k <= sub; k++ {
				e = s.tick((float64(i-1)+float64(k)/float64(sub))*dt, dt/float64(sub))
				if e != nil {
					break
				}
			}
		}
		if e != nil {
			return Solution{}, e
		}
		if samples > 0 {
			out.Wave = append(out.Wave, Sample{float64(i) * dt, s.x[s.index[probe]]})
			for _, name := range in.Channels {
				out.Channels[name] = append(out.Channels[name], s.x[s.index[name]])
			}
			for _, d := range s.parts {
				if len(d.pins) != 2 && d.part.Kind != "buffer16" {
					continue
				}
				v, e := s.measure(d)
				if e != nil {
					return Solution{}, e
				}
				out.Traces[d.part.ID] = append(out.Traces[d.part.ID], v)
			}
			if i > 0 && in.Trigger != nil {
				a, b := out.Wave[i-1].V, out.Wave[i].V
				trigger := in.Trigger
				if trigger.Edge == "rising" && a < trigger.Level && b >= trigger.Level || trigger.Edge == "falling" && a > trigger.Level && b <= trigger.Level {
					out.Stop = &Stop{Index: i, Time: out.Wave[i].T, Edge: trigger.Edge}
					break
				}
			}
		}
	}
	for i, k := range s.names {
		out.Volts[k] = s.x[i]
	}
	for _, d := range s.parts {
		if len(d.pins) != 2 && d.part.Kind != "buffer16" {
			continue
		}
		reading, e := s.measure(d)
		if e != nil {
			return Solution{}, e
		}
		out.Current[d.part.ID] = reading.I
		out.Power[d.part.ID] = reading.P
	}
	return out, nil
}
func (s *solver) measure(d device) (Reading, error) {
	if d.part.Kind == "buffer16" {
		p := d.pins
		v := s.x[p[32]] - s.x[p[33]]
		amps, watts := 0., 0.
		for i := range 16 {
			rail := p[33]
			if s.x[p[2*i]]-s.x[rail] > max(v, 0.)*.5 {
				rail = p[32]
			}
			drop := s.x[rail] - s.x[p[2*i+1]]
			if rail == p[32] {
				amps += drop / .05
			}
			watts += drop * drop / .05
		}
		if !finite(amps) || !finite(watts) || math.Abs(amps) > 1e3 {
			return Reading{}, errors.New("缓冲器输出超过仿真范围")
		}
		return Reading{I: amps, P: watts, V: v}, nil
	}
	dv := s.x[d.pins[0]] - s.x[d.pins[1]]
	amp := dv*d.slope + d.offset
	if !finite(amp) || !finite(amp*dv) || math.Abs(amp) > 1e3 {
		return Reading{}, fmt.Errorf("%s 电流超出教学模型范围，请检查短路", d.part.ID)
	}
	if math.Abs(amp) < 1e-10 {
		amp = 0
	}
	return Reading{I: amp, P: amp * dv, V: dv}, nil
}
func DefaultStimulus(p Project) Stimulus {
	o := Stimulus{Switches: map[string]bool{}, Knobs: map[string]float64{}}
	for _, part := range p.Parts {
		switch part.Kind {
		case "timer":
			o.Duration = 3
			o.Samples = 301
		case "capacitor":
			if o.Duration == 0 {
				o.Duration = .005
				o.Samples = 121
			}
		case "clock", "sine":
			if part.Value > 0 {
				o.Duration = 3 / part.Value
				o.Samples = 121
			}
		case "switch":
			o.Switches[part.ID] = false
		case "pot":
			o.Knobs[part.ID] = .5
		}
	}
	for _, net := range keys(p.Nets()) {
		if strings.EqualFold(net, "OUT") || strings.EqualFold(net, "LED") {
			o.Probe = net
			if net == "OUT" {
				break
			}
		}
	}
	for _, c := range p.Parts {
		if c.DNP || (c.Kind != "dff" && c.Kind != "tff") || len(c.Pins) != 5 {
			continue
		}
		family, _ := FamilyOf(c.Kind)
		pins, err := modelPins(c, family)
		if err != nil || pins[1].Net == "" || pins[3].Net == "" {
			continue
		}
		for _, source := range p.Parts {
			if source.Kind != "clock" || source.Value <= 0 || source.DNP || len(source.Pins) != 2 {
				continue
			}
			f, _ := FamilyOf("clock")
			mapped, err := modelPins(source, f)
			if err != nil || mapped[0].Net != pins[1].Net {
				continue
			}
			o.Probe = pins[3].Net
			o.Duration = 4.5 / source.Value
			o.Samples = 451
			o.Channels = []string{pins[1].Net}
			return o
		}
	}
	return o
}
