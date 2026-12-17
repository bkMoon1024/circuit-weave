package weave

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Command struct {
	Tasks  []string `json:"tasks,omitempty"`
	Sheet  string   `json:"sheet,omitempty"`
	Named  bool     `json:"named,omitempty"`
	Ports  []string `json:"ports,omitempty"`
	Op     string   `json:"op"`
	ID     string   `json:"id,omitempty"`
	Part   Part     `json:"part,omitempty"`
	At     Point    `json:"at"`
	View   string   `json:"view,omitempty"`
	Angle  int      `json:"angle,omitempty"`
	Value  float64  `json:"value,omitempty"`
	Label  string   `json:"label,omitempty"`
	On     bool     `json:"on,omitempty"`
	From   string   `json:"from,omitempty"`
	To     string   `json:"to,omitempty"`
	Net    string   `json:"net,omitempty"`
	Points []Point  `json:"points,omitempty"`
	Layer  int      `json:"layer,omitempty"`
	Width  float64  `json:"width,omitempty"`
	Hole   float64  `json:"hole,omitempty"`
	Start  int      `json:"start,omitempty"`
	End    int      `json:"end,omitempty"`
	Layers []Layer  `json:"layers,omitempty"`
	Rules  *Rules   `json:"rules,omitempty"`
}

func (p Project) NextID(prefix string) string {
	ids := map[string]bool{}
	for _, a := range p.Parts {
		ids[a.ID] = true
	}
	for _, a := range p.Tracks {
		ids[a.ID] = true
	}
	for _, a := range p.Vias {
		ids[a.ID] = true
	}
	for _, a := range p.Zones {
		ids[a.ID] = true
	}
	for i := 1; ; i++ {
		id := prefix + strconv.Itoa(i)
		if !ids[id] {
			return id
		}
	}
}
func (p Project) layerLocked(a, b int) bool {
	if a < 0 || b >= len(p.Layers) || b < a {
		return true
	}
	for i := a; i <= b; i++ {
		if p.Layers[i].Locked {
			return true
		}
	}
	return false
}
func (p Project) protected(ref string) bool {
	id, _, _ := strings.Cut(ref, ".")
	part := p.Part(id)
	return part == nil || part.Locked
}
func (p *Project) unlink(ref string) {
	p.Wires = slices.DeleteFunc(p.Wires, func(w Wire) bool { return w.From == ref || w.To == ref })
}
func (p *Project) rename(old, new string) error {
	if old == new {
		return nil
	}
	if old == "" || strings.TrimSpace(new) == "" || !textOK(new, 256) {
		return errors.New("invalid net name")
	}
	for i := range p.Parts {
		for j := range p.Parts[i].Pins {
			pin := &p.Parts[i].Pins[j]
			if pin.Net == old {
				if p.Parts[i].Locked {
					return errors.New("net contains locked part")
				}
				pin.Net = new
			}
		}
	}
	for i, t := range p.Tracks {
		if t.Net == old {
			if t.Locked || p.Layers[t.Layer].Locked {
				return errors.New("locked trace")
			}
			p.Tracks[i].Net = new
		}
	}
	for i, v := range p.Vias {
		if v.Net == old {
			if v.Locked || p.layerLocked(v.Start, v.End) {
				return errors.New("locked via")
			}
			p.Vias[i].Net = new
		}
	}
	for i, z := range p.Zones {
		if z.Net == old {
			if p.Layers[z.Layer].Locked {
				return errors.New("locked zone")
			}
			p.Zones[i].Net = new
		}
	}
	return nil
}
func (p Project) Blank() Project {
	blank := New(p.Title)
	blank.Notes = slices.Clone(p.Notes)
	return blank
}
func (p *Project) edit(c Command) error {
	if c.Op == "clear" {
		*p = p.Blank()
		return nil
	}
	obj := p.Part(c.ID)
	if c.Op == "track" && (c.From != "" || c.To != "") {
		return p.contactTrack(c)
	}
	if !slices.Contains([]string{"set", "bind", "lock", "rename-part", "schematic", "wire", "refill"}, c.Op) && !(c.View == "sch" && (c.Op == "move" || c.Op == "rotate")) {
		p.clearFills()
	}
	switch c.Op {
	case "place":
		part := c.Part.Clone()
		if part.ID == "" {
			f, ok := FamilyOf(part.Kind)
			if !ok {
				return errors.New("part id required")
			}
			part.ID = p.NextID(f.Prefix)
		}
		if len(part.Pins) == 0 {
			part = Make(part.Kind, part.ID, c.At)
		}
		if c.View == "sch" {
			if err := p.placeFromSheet(&part, c.At, c.Sheet); err != nil {
				return err
			}
		}
		if !p.contains(part.At) || p.Layers[part.Side(len(p.Layers))].Locked {
			return errors.New("cannot place here")
		}
		p.Parts = append(p.Parts, part)
	case "move", "rotate", "flip", "set", "lock":
		if obj == nil {
			return errors.New("unknown component")
		}
		if c.Op == "lock" {
			obj.Locked = c.On
			break
		}
		if obj.Locked || c.View != "sch" && p.Layers[obj.Side(len(p.Layers))].Locked {
			return errors.New("locked component")
		}
		before := *obj
		switch c.Op {
		case "move":
			if c.View == "sch" {
				obj.Sch = c.At.Round()
			} else if !p.contains(c.At) {
				return errors.New("outside board")
			} else {
				obj.At = c.At.Round()
			}
		case "rotate":
			if c.View == "sch" {
				obj.SchAngle = c.Angle % 360
			} else {
				obj.Angle = c.Angle % 360
			}
		case "flip":
			if p.Layers[len(p.Layers)-1-obj.Side(len(p.Layers))].Locked {
				return errors.New("locked side")
			}
			obj.Bottom = !obj.Bottom
		case "set":
			if !finite(c.Value) || c.Value < 0 && obj.Kind != "source" || c.Value == 0 && slices.Contains([]string{"resistor", "pot", "capacitor", "inductor", "clock", "sine"}, obj.Kind) {
				return errors.New("invalid component value")
			}
			if f, ok := FamilyOf(obj.Kind); ok {
				obj.Model = f.Behavior
			}
			obj.Value = c.Value
			obj.Label = c.Label
			if obj.Label == "" {
				obj.Label = ValueLabel(obj.Kind, c.Value)
			}
		}
		if c.View == "sch" && (c.Op == "move" || c.Op == "rotate") {
			p.moveTerminals(before, *obj)
		}
	case "remove":
		if obj != nil {
			if obj.Locked || p.Layers[obj.Side(len(p.Layers))].Locked {
				return errors.New("locked component")
			}
			for _, pin := range obj.Pins {
				p.unlink(c.ID + "." + pin.Num)
			}
			p.Parts = slices.DeleteFunc(p.Parts, func(a Part) bool { return a.ID == c.ID })
		} else {
			before := len(p.Tracks) + len(p.Vias) + len(p.Zones)
			p.Tracks = slices.DeleteFunc(p.Tracks, func(t Track) bool { return t.ID == c.ID && !t.Locked && !p.Layers[t.Layer].Locked })
			p.Vias = slices.DeleteFunc(p.Vias, func(v Via) bool { return v.ID == c.ID && !v.Locked && !p.layerLocked(v.Start, v.End) })
			p.Zones = slices.DeleteFunc(p.Zones, func(z Zone) bool { return z.ID == c.ID && !p.Layers[z.Layer].Locked })
			if before == len(p.Tracks)+len(p.Vias)+len(p.Zones) {
				return errors.New("unknown or locked object")
			}
		}
	case "wire":
		return p.wire(c)
	case "connect":
		a, b := p.Pin(c.From), p.Pin(c.To)
		if a == nil || b == nil || a == b || a.NC || b.NC || p.protected(c.From) || p.protected(c.To) {
			return errors.New("invalid or locked endpoints")
		}
		net := a.Net
		if net == "" {
			net = b.Net
		}
		if net == "" {
			net = c.Net
		}
		if net == "" {
			net = "N_" + strings.ReplaceAll(c.From, ".", "_")
			for i := 1; p.Nets()[net] != nil; i++ {
				net = fmt.Sprintf("N%d", i)
			}
		}
		if b.Net != "" && b.Net != net {
			if !c.On {
				return errors.New("different nets require explicit merge")
			}
			if e := p.rename(b.Net, net); e != nil {
				return e
			}
		}
		a.Net = net
		b.Net = net
		for _, w := range p.Wires {
			if w.From == c.From && w.To == c.To || w.From == c.To && w.To == c.From {
				return nil
			}
		}
		p.Wires = append(p.Wires, Wire{From: c.From, To: c.To, Points: slices.Clone(c.Points), Named: c.Named})
	case "disconnect", "label", "nc":
		pin := p.Pin(c.From)
		if pin == nil || p.protected(c.From) {
			return errors.New("unknown or locked pin")
		}
		p.unlink(c.From)
		pin.Net = ""
		pin.NC = c.Op == "nc" && c.On
		if c.Op == "label" {
			if strings.TrimSpace(c.Net) == "" {
				return errors.New("missing net")
			}
			pin.Net = c.Net
		}
	case "bind":
		return bind(obj, c)
	case "rename-part":
		if obj == nil || obj.Locked || !idRE.MatchString(c.Label) {
			return errors.New("无效或已锁定的位号")
		}
		if c.Label == obj.ID {
			return nil
		}
		if p.Part(c.Label) != nil {
			return errors.New("位号已使用")
		}
		rename := func(ref string) string {
			if strings.HasPrefix(ref, obj.ID+".") {
				return c.Label + ref[len(obj.ID):]
			}
			return ref
		}
		for i := range p.Wires {
			w := &p.Wires[i]
			w.From = rename(w.From)
			w.To = rename(w.To)
		}
		obj.ID = c.Label
	case "rename":
		nets := p.Nets()
		if len(nets[c.From]) == 0 {
			return errors.New("原网络不存在")
		}
		if c.Net != c.From && len(nets[c.Net]) > 0 {
			return errors.New("目标网络已存在，不能通过改名合并网络")
		}
		return p.rename(c.From, c.Net)
	case "refill":
		return p.refill()
	case "track", "zone", "keepout":
		if p.layerLocked(c.Layer, c.Layer) {
			return errors.New("unavailable layer")
		}
		if c.Op != "keepout" && len(p.Nets()[c.Net]) == 0 {
			return errors.New("unknown net")
		}
		if c.Op == "track" {
			if c.ID == "" {
				c.ID = p.NextID("T")
			}
			if c.Width == 0 {
				c.Width = p.Rules.Width
			}
			p.Tracks = append(p.Tracks, Track{c.ID, c.Net, c.Layer, c.Width, slices.Clone(c.Points), false})
		} else {
			if c.ID == "" {
				c.ID = p.NextID("Z")
			}
			if !validPolygon(c.Points) {
				return errors.New("无效铜区轮廓")
			}
			p.Zones = append(p.Zones, Zone{ID: c.ID, Net: c.Net, Layer: c.Layer, Points: slices.Clone(c.Points), Keepout: c.Op == "keepout"})
		}
	case "via":
		if p.layerLocked(c.Start, c.End) || c.Start == c.End || len(p.Nets()[c.Net]) == 0 {
			return errors.New("invalid via")
		}
		if c.ID == "" {
			c.ID = p.NextID("VIA")
		}
		if c.Hole == 0 {
			c.Hole = .4
		}
		if c.Width == 0 {
			c.Width = .85
		}
		p.Vias = append(p.Vias, Via{c.ID, c.Net, c.At.Round(), c.Start, c.End, c.Width, c.Hole, false})
	case "layers":
		if len(c.Layers) != len(p.Layers) {
			if len(p.Tracks)+len(p.Vias)+len(p.Zones) > 0 {
				return errors.New("remove routed copper before changing layer count")
			}
		}
		p.Layers = slices.Clone(c.Layers)
	case "rules":
		if c.Rules == nil {
			return errors.New("missing rules")
		}
		p.Rules = *c.Rules
	case "outline":
		p.Outline = slices.Clone(c.Points)
	case "cutout":
		p.Cutouts = append(p.Cutouts, slices.Clone(c.Points))
	case "route", "unroute":
		if c.Net != "" && len(p.Nets()[c.Net]) < 2 {
			return errors.New("route needs two terminals")
		}
		for _, t := range p.Tracks {
			if (c.Net == "" || t.Net == c.Net) && (t.Locked || p.Layers[t.Layer].Locked) {
				return errors.New("locked route")
			}
		}
		for _, v := range p.Vias {
			if (c.Net == "" || v.Net == c.Net) && (v.Locked || p.layerLocked(v.Start, v.End)) {
				return errors.New("locked via")
			}
		}
		p.Tracks = slices.DeleteFunc(p.Tracks, func(t Track) bool { return c.Net == "" || t.Net == c.Net })
		p.Vias = slices.DeleteFunc(p.Vias, func(v Via) bool { return c.Net == "" || v.Net == c.Net })
		if c.Op == "route" {
			return route(p, c.Net, c.Layer)
		}
	case "schematic":
		if c.On {
			rebuild(p, true)
			break
		}
		result, e := Reconstruct(*p, nil)
		if e != nil {
			return e
		}
		*p = result.Project
	case "layout":
		return layout(p, c.On)
	default:
		return fmt.Errorf("unknown operation %q", c.Op)
	}
	return nil
}
func Apply(p Project, c Command) (Project, error) {
	if err := p.Validate(); err != nil {
		return p, err
	}
	q := p.Clone()
	if err := q.edit(c); err != nil {
		return p, err
	}
	if err := q.Validate(); err != nil {
		return p, err
	}
	return q, nil
}
