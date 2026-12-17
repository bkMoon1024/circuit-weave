package weave

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

type Package struct {
	Version int    `json:"version"`
	Source  string `json:"source"`
	License string `json:"license"`
	Part    Part   `json:"part"`
}

func Pack(part Part, source, license string) (Package, error) {
	part = part.Clone()
	part.ID = ""
	part.At = Point{}
	part.Sch = Point{}
	part.Angle = 0
	part.SchAngle = 0
	part.Sheet = ""
	part.Bottom = false
	part.Locked = false
	part.DNP = false
	for i := range part.Pins {
		part.Pins[i].Net = ""
	}
	for i := range part.Silk {
		if part.Silk[i].Role == "reference" {
			part.Silk[i].Text = "REF"
		}
	}
	for i := range part.Glyph {
		if part.Glyph[i].Role == "reference" {
			part.Glyph[i].Text = "REF"
		}
	}
	pkg := Package{Version: 1, Source: strings.TrimSpace(source), License: strings.TrimSpace(license), Part: part}
	_, e := pkg.Instantiate("X1", Point{12, 12})
	return pkg, e
}
func (pkg Package) Instantiate(id string, at Point) (Part, error) {
	if pkg.Version != 1 || strings.TrimSpace(pkg.Source) == "" || strings.TrimSpace(pkg.License) == "" || !textOK(pkg.Source, 400) || !textOK(pkg.License, 160) {
		return Part{}, errors.New("器件包需要版本、来源和许可说明")
	}
	c := pkg.Part.Clone()
	if c.ID != "" || c.At != (Point{}) || c.Sch != (Point{}) || c.Angle != 0 || c.SchAngle != 0 || c.Bottom || c.Locked || c.DNP || c.Sheet != "" {
		return Part{}, errors.New("请先将工程元件保存为不含位号和摆放状态的器件包")
	}
	c.ID = id
	c.At = at
	c.Sch = at
	for _, pin := range c.Pins {
		if pin.Net != "" {
			return Part{}, errors.New("器件包不能包含工程网络")
		}
	}
	p := New("package")
	p.Parts = []Part{c}
	return c, p.Validate()
}
func (c Part) portsValid() bool {
	if len(c.Ports) == 0 {
		return true
	}
	f, ok := FamilyOf(c.Kind)
	if !ok || len(c.Ports) != len(f.Pins) || len(c.Ports) != len(c.Pins) {
		return false
	}
	seen := map[string]bool{}
	for _, num := range c.Ports {
		if seen[num] || c.Pin(num) == nil {
			return false
		}
		seen[num] = true
	}
	return true
}
func (c Part) portString() string {
	if len(c.Ports) == 0 {
		return ""
	}
	b, _ := json.Marshal(c.Ports)
	return base64.RawURLEncoding.EncodeToString(b)
}
func (c *Part) loadPorts(s string) error {
	if s == "" {
		return nil
	}
	b, e := base64.RawURLEncoding.DecodeString(s)
	if e != nil || json.Unmarshal(b, &c.Ports) != nil || !c.portsValid() {
		return errors.New("invalid model pin map")
	}
	return nil
}
func bind(c *Part, cmd Command) error {
	if c == nil || c.Locked {
		return errors.New("请选择未锁定的器件")
	}
	f, ok := FamilyOf(cmd.Label)
	if !ok || len(cmd.Ports) == 0 || len(cmd.Ports) != len(c.Pins) || len(f.Pins) != len(c.Pins) {
		return errors.New("模型与实际引脚数量不一致")
	}
	if !finite(cmd.Value) || cmd.Value < 0 || cmd.Value == 0 && Unit(f.Kind) != "" && f.Kind != "source" {
		return errors.New("请填写模型参数")
	}
	c.Ports = slices.Clone(cmd.Ports)
	c.Kind = f.Kind
	if c.Kind != "led" {
		c.Light = ""
	}
	c.Model = f.Behavior
	c.Value = cmd.Value
	c.Label = ValueLabel(c.Kind, c.Value)
	if !c.portsValid() {
		return errors.New("模型端口需要逐一对应现有引脚")
	}
	return nil
}
