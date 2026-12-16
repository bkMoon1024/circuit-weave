package weave

import (
	"fmt"
	"slices"
	"strings"
)

// Pads expands multiple physical landings of a logical component terminal.
// Extra pads inherit the current net and cannot own a second net assignment.
func (c Part) Pads() []Pin {
	if len(c.Lands) == 0 {
		return c.Pins
	}
	out := slices.Clone(c.Pins)
	for _, pad := range c.Lands {
		if p := c.Pin(pad.Num); p != nil {
			pad.Net = p.Net
			pad.NC = p.NC
			pad.Name = p.Name
			out = append(out, pad)
		}
	}
	return out
}
func (c *Part) addPad(pad Pin) error {
	prev := c.Pin(pad.Num)
	if prev == nil {
		c.Pins = append(c.Pins, pad)
		return nil
	}
	if prev.Net != pad.Net || prev.NC != pad.NC {
		return fmt.Errorf("同一引脚 %s.%s 的焊盘网络不一致", c.ID, pad.Num)
	}
	pad.Net = ""
	pad.NC = false
	pad.Name = ""
	c.Lands = append(c.Lands, pad)
	return nil
}
func mergeUnits(p *Project) error {
	byID := make(map[string]int)
	var out []Part
	for _, c := range p.Parts {
		ix, exists := byID[c.ID]
		if !exists {
			byID[c.ID] = len(out)
			out = append(out, c)
			continue
		}
		head := &out[ix]
		if c.Label != head.Label || c.Footprint != head.Footprint {
			return fmt.Errorf("同位号器件 %s 属性不一致", c.ID)
		}
		for _, m := range cloneMarks(c.Glyph) {
			for i, pt := range m.Points {
				m.Points[i] = c.Sch.Add(pt.Rotate(c.SchAngle)).Sub(head.Sch).Rotate(-head.SchAngle)
			}
			head.Glyph = append(head.Glyph, m)
		}
		for _, pin := range c.Pins {
			if existing := head.Pin(pin.Num); existing != nil {
				if existing.Net != pin.Net || existing.NC != pin.NC {
					return fmt.Errorf("多单元引脚 %s.%s 网络冲突", c.ID, pin.Num)
				}
				continue
			}
			pin.Symbol = c.Terminal(pin).Sub(head.Sch).Rotate(-head.SchAngle)
			head.Pins = append(head.Pins, pin)
		}
	}
	p.Parts = out
	for i, c := range p.Parts {
		if len(c.Units) < 2 {
			continue
		}
		names := make([]string, len(c.Pins))
		for i, pin := range c.Pins {
			names[i] = pin.Name
		}
		pads := DefaultPins(names)
		for j := range c.Pins {
			c.Pins[j].Offset = pads[j].Offset
		}
		p.Parts[i] = c
	}
	return nil
}

type UnitPosition struct {
	Unit   string   `json:"unit"`
	Offset Point    `json:"offset"`
	Pins   []string `json:"pins"`
}

func collectUnit(m map[string][]UnitPosition, c Part, unit string) error {
	if unit == "" {
		unit = "1"
	}
	if len(m[c.ID]) > 0 && slices.ContainsFunc(m[c.ID], func(u UnitPosition) bool { return u.Unit == unit }) {
		return fmt.Errorf("重复的符号 %s 单元 %s", c.ID, unit)
	}
	v := UnitPosition{Unit: unit, Offset: c.Sch}
	for _, pin := range c.Pins {
		v.Pins = append(v.Pins, pin.Num)
	}
	m[c.ID] = append(m[c.ID], v)
	return nil
}
func assignUnits(p *Project, units map[string][]UnitPosition) {
	for i := range p.Parts {
		c := &p.Parts[i]
		if list := units[c.ID]; len(list) > 1 {
			c.Units = slices.Clone(list)
			for j := range c.Units {
				c.Units[j].Offset = list[j].Offset.Sub(c.Sch).Rotate(-c.SchAngle)
			}
		}
	}
}
func (p Project) physicalTerms(ref string) []terminal {
	id, num, _ := strings.Cut(ref, ".")
	part := p.Part(id)
	list := []terminal{p.term(ref)}
	for _, v := range part.Lands {
		if v.Num == num {
			list = append(list, terminal{part.Pad(v), part.Side(len(p.Layers)), v.Hole > 0})
		}
	}
	return list
}
