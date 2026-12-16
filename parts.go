package weave

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Family struct {
	Kind     string   `json:"kind"`
	Prefix   string   `json:"prefix"`
	Name     string   `json:"name"`
	Package  string   `json:"package"`
	Value    float64  `json:"value"`
	Pins     []string `json:"pins"`
	Behavior string   `json:"behavior"`
}

func Library() []Family {
	var bus []string
	for i := 1; i <= 16; i++ {
		bus = append(bus, fmt.Sprint("A", i), fmt.Sprint("Y", i))
	}
	bus = append(bus, "VCC", "GND")
	return []Family{
		{"source", "V", "直流电源", "Terminal-2", 5, []string{"+", "−"}, "dc"},
		{"resistor", "R", "电阻", "Axial-7.62", 330, []string{"1", "2"}, "ohmic"},
		{"led", "D", "发光二极管", "LED-5mm", 2, []string{"A", "K"}, "constant-drop"},
		{"switch", "SW", "自锁开关", "SW-6", 0, []string{"1", "2"}, "switch"},
		{"capacitor", "C", "电容", "Radial-5", 1e-6, []string{"+", "−"}, "capacitor"},
		{"inductor", "L", "电感", "Axial-7.62", .001, []string{"1", "2"}, "inductor"},
		{"diode", "D", "二极管", "DO-35", .7, []string{"A", "K"}, "constant-drop"},
		{"pot", "RV", "电位器", "Trim-3", 10000, []string{"A", "W", "B"}, "divider"},
		{"timer", "U", "NE555 时基电路", "DIP-8", 0, []string{"GND", "TRIG", "OUT", "RESET", "CTRL", "THR", "DIS", "VCC"}, "555"},
		{"and", "U", "与门", "DIP-4", 0, []string{"A", "B", "Y", "GND"}, "and"},
		{"or", "U", "或门", "DIP-4", 0, []string{"A", "B", "Y", "GND"}, "or"},
		{"xor", "U", "异或门", "DIP-4", 0, []string{"A", "B", "Y", "GND"}, "xor"},
		{"not", "U", "反相器", "SIP-3", 0, []string{"A", "Y", "GND"}, "not"},
		{"buffer", "U", "同相缓冲器", "SIP-3", 0, []string{"A", "Y", "GND"}, "buffer"},
		{"buffer16", "U", "16 路逻辑缓冲器", "QFP-34", 0, bus, "buffer16"},
		{"nand", "U", "与非门", "DIP-4", 0, []string{"A", "B", "Y", "GND"}, "nand"},
		{"nor", "U", "或非门", "DIP-4", 0, []string{"A", "B", "Y", "GND"}, "nor"},
		{"xnor", "U", "同或门", "DIP-4", 0, []string{"A", "B", "Y", "GND"}, "xnor"},
		{"mux", "U", "二选一数据选择器", "SIP-5", 0, []string{"A", "B", "SEL", "Y", "GND"}, "mux"},
		{"dff", "U", "D 触发器", "SIP-5", 0, []string{"D", "CLK", "RESET", "Q", "GND"}, "dff"},
		{"tff", "U", "T 触发器", "SIP-5", 0, []string{"T", "CLK", "RESET", "Q", "GND"}, "tff"},
		{"pin", "TP", "测试点", "TP-1", 0, []string{"TP"}, "probe"},
		{"header", "J", "排针", "SIP-4", 0, []string{"1", "2", "3", "4"}, "passive"},
		{"clock", "V", "方波源", "Terminal-2", 100, []string{"+", "−"}, "clock"},
		{"sine", "V", "正弦信号源", "Terminal-2", 1000, []string{"+", "−"}, "sine"},
		{"npn", "Q", "NPN 晶体管", "TO-92", 100, []string{"C", "B", "E"}, "npn"},
		{"opamp", "U", "运算放大器", "SIP-5", 1e5, []string{"+", "−", "OUT", "V+", "V−"}, "opamp"},
		{"ground", "GND", "参考地", "TP-1", 0, []string{"0"}, "reference"},
	}
}
func FamilyOf(kind string) (Family, bool) {
	for _, f := range Library() {
		if f.Kind == kind {
			return f, true
		}
	}
	return Family{}, false
}
func Unit(kind string) string {
	switch kind {
	case "resistor", "pot":
		return "Ω"
	case "source", "diode", "led":
		return "V"
	case "capacitor":
		return "F"
	case "inductor":
		return "H"
	case "clock", "sine":
		return "Hz"
	}
	return ""
}
func ValueLabel(kind string, v float64) string {
	unit := Unit(kind)
	if unit == "" {
		if f, ok := FamilyOf(kind); ok {
			return f.Name
		}
		return kind
	}
	if v == 0 {
		return "0" + unit
	}
	for _, u := range []struct {
		s string
		k float64
	}{{"G", 1e9}, {"M", 1e6}, {"k", 1e3}, {"", 1}, {"m", 1e-3}, {"µ", 1e-6}, {"n", 1e-9}, {"p", 1e-12}} {
		if math.Abs(v) >= u.k {
			return strconv.FormatFloat(v/u.k, 'g', 7, 64) + u.s + unit
		}
	}
	return strconv.FormatFloat(v, 'g', 7, 64) + unit
}

var valueRE = regexp.MustCompile(`(?i)^\s*([-+]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[-+]?\d+)?)\s*(meg|[gkmunpµμ]?)(?:Ω|ohms?|F|H|V|Hz|R)?\s*$`)

var embeddedValue = regexp.MustCompile(`^([-+]?[0-9]+)([RrKkMmunpµμ])([0-9]+)(?:Ω|F|H)?$`)

func ParseValue(label string) (float64, bool) {
	if m := embeddedValue.FindStringSubmatch(strings.TrimSpace(label)); m != nil {
		suffix := m[2]
		if suffix == "R" || suffix == "r" {
			suffix = ""
		}
		label = m[1] + "." + m[3] + suffix
	}
	m := valueRE.FindStringSubmatch(label)
	if m == nil {
		return 0, false
	}
	v, e := strconv.ParseFloat(m[1], 64)
	if e != nil {
		return 0, false
	}
	k, ok := map[string]float64{"": 1, "G": 1e9, "g": 1e9, "M": 1e6, "k": 1e3, "K": 1e3, "m": 1e-3, "u": 1e-6, "U": 1e-6, "µ": 1e-6, "μ": 1e-6, "n": 1e-9, "N": 1e-9, "p": 1e-12, "P": 1e-12}[m[2]]
	if strings.EqualFold(m[2], "meg") {
		k = 1e6
		ok = true
	}
	return v * k, ok && finite(v*k)
}
func DefaultPins(names []string) []Pin {
	pins := make([]Pin, len(names))
	n := len(names)
	side := (n + 1) / 2
	for i, name := range names {
		a, b := Point{}, Point{}
		switch n {
		case 1:
			b.Y = 3.81
		case 2:
			a.X = float64(i*2-1) * 3.81
			b.X = float64(i*2-1) * 7.62
		case 3:
			a.X = float64(i-1) * 2.54
			b = Point{float64(i-1) * 7.62, 0}
			if i == 1 {
				b.Y = 6.35
			}
		default:
			row, dir := i, -1.
			if i >= side {
				row = n - i - 1
				dir = 1
			}
			a = Point{dir * 3.81, (float64(row) - float64(side-1)/2) * 2.54}
			b = Point{dir * 10.16, (float64(row) - float64(side-1)/2) * 5.08}
		}
		pins[i] = Pin{Num: strconv.Itoa(i + 1), Name: name, Offset: a.Round(), Symbol: b.Round(), Width: 1.65, Height: 1.65, Hole: .8, Shape: "circle"}
	}
	return pins
}
func Make(kind, id string, at Point) Part {
	f, ok := FamilyOf(kind)
	if !ok {
		f = Family{Kind: kind, Name: kind, Package: "Custom", Pins: []string{"1", "2"}}
	}
	p := Part{ID: id, Kind: kind, At: at.Round(), Sch: at.Round(), Label: ValueLabel(kind, f.Value), Value: f.Value, Footprint: f.Package, Pins: DefaultPins(f.Pins), Model: f.Behavior}
	if kind == "led" || kind == "capacitor" || kind == "source" || kind == "switch" || kind == "clock" || kind == "sine" {
		dist := map[string]float64{"led": 1.27, "capacitor": 2.5, "source": 2.54, "switch": 3, "clock": 2.54, "sine": 2.54}[kind]
		p.Pins[0].Offset.X = -dist
		p.Pins[1].Offset.X = dist
	}
	if kind == "opamp" {
		for i := range p.Pins {
			p.Pins[i].Offset = Point{float64(i-2) * 2.54, 0}
		}
	}
	if kind == "buffer16" {
		for i := range p.Pins {
			pin := &p.Pins[i]
			pin.Hole = 0
			pin.Width = .8
			pin.Height = 1.5
			pin.Shape = "rect"
			if i < 32 {
				pin.Offset = Point{float64((i%8)*2 - 7), 10}.Rotate((i / 8) * 90)
				pin.Angle = ((i / 8) % 2) * 90
				pin.Symbol = Point{float64((i%2)*2-1) * 10.16, float64(i/2)*5.08 - 38.1}.Round()
			} else {
				pin.Offset = Point{8.9, 10}.Rotate((i - 32) * 180)
				pin.Symbol = Point{float64((i%2)*2-1) * 10.16, 43.18}
			}
		}
		p.Label = "BUF16"
	}
	return p
}

type BOMItem struct {
	ID         string `json:"id"`
	Value      string `json:"value"`
	Footprint  string `json:"footprint"`
	Quantity   int    `json:"quantity"`
	PartNumber string `json:"partNumber,omitempty"`
}

func (p Project) BOM() []BOMItem {
	out := []BOMItem{}
	for _, c := range p.Parts {
		if !c.DNP {
			out = append(out, BOMItem{ID: c.ID, Value: c.Label, Footprint: c.Footprint, Quantity: 1})
		}
	}
	return out
}
func MatchBOM(p Project, items []BOMItem) []string {
	issues := []string{}
	seen := map[string]bool{}
	for i, item := range items {
		refs := strings.FieldsFunc(item.ID, func(r rune) bool { return strings.ContainsRune(",，;； 、\t", r) })
		if len(refs) == 0 || item.Quantity != len(refs) {
			issues = append(issues, fmt.Sprintf("row %d: quantity mismatch", i+1))
		}
		for _, id := range refs {
			if seen[id] {
				issues = append(issues, id+": duplicate")
			}
			seen[id] = true
			c := p.Part(id)
			if c == nil {
				issues = append(issues, id+": unknown reference")
				continue
			}
			if item.Footprint != "" && item.Footprint != c.Footprint {
				issues = append(issues, id+": footprint mismatch")
			}
			if item.Value != "" && c.Label != item.Value {
				v, ok := ParseValue(item.Value)
				if !ok || math.Abs(v-c.Value) > math.Abs(c.Value)*1e-9 {
					issues = append(issues, id+": value mismatch")
				}
			}
			if c.DNP {
				issues = append(issues, id+": do not populate")
			}
		}
	}
	for _, part := range p.Parts {
		if !seen[part.ID] && !part.DNP {
			issues = append(issues, part.ID+": missing from BOM")
		}
	}
	return issues
}
