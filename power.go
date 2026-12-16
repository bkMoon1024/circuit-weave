package weave

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type Rating struct {
	Watts       float64 `json:"watts,omitempty"`
	Volts       float64 `json:"volts,omitempty"`
	Theta       float64 `json:"theta,omitempty"`
	MaxTemp     float64 `json:"maxTemp,omitempty"`
	DerateStart float64 `json:"derateStart,omitempty"`
	DerateEnd   float64 `json:"derateEnd,omitempty"`
}
type Conditions struct {
	Ambient float64           `json:"ambient"`
	Limits  map[string]Rating `json:"limits,omitempty"`
}
type Heat struct {
	ID           string   `json:"id"`
	MeanWatts    float64  `json:"meanWatts"`
	PeakWatts    float64  `json:"peakWatts"`
	PeakVolts    float64  `json:"peakVolts"`
	Temperature  *float64 `json:"temperature,omitempty"`
	AllowedWatts *float64 `json:"allowedWatts,omitempty"`
	Issues       []string `json:"issues"`
	Basis        string   `json:"basis"`
}
type ThermalReport struct {
	Ambient   float64         `json:"ambient"`
	Model     string          `json:"model"`
	Parts     map[string]Heat `json:"parts"`
	Unmodeled []string        `json:"unmodeled"`
	Samples   int             `json:"samples"`
	Duration  float64         `json:"duration"`
}

func (r Rating) Validate() error {
	for _, n := range []float64{r.Watts, r.Volts, r.Theta, r.MaxTemp, r.DerateStart, r.DerateEnd} {
		if !finite(n) || math.Abs(n) > 1e8 {
			return errors.New("invalid rating")
		}
	}
	if r.Watts < 0 || r.Volts < 0 || r.Theta < 0 || r.Theta > 1e5 || r.MaxTemp < 0 || r.MaxTemp > 1000 {
		return errors.New("invalid power, voltage or thermal rating")
	}
	if r.DerateStart != 0 || r.DerateEnd != 0 {
		if r.DerateStart < -100 || r.DerateEnd <= r.DerateStart || r.DerateEnd > 1000 || r.Watts <= 0 {
			return errors.New("invalid linear derating range")
		}
	}
	return nil
}
func (r Rating) Allowed(ambient float64) float64 {
	if r.DerateEnd <= r.DerateStart || ambient <= r.DerateStart {
		return r.Watts
	}
	return r.Watts * max(0., (r.DerateEnd-ambient)/(r.DerateEnd-r.DerateStart))
}

// Thermal screens dissipation against explicit user conditions. Temperature
// estimates require an effective resistance measured for the actual assembly.
func Thermal(p Project, in Stimulus, c Conditions) (ThermalReport, error) {
	if !finite(c.Ambient) || c.Ambient < -100 || c.Ambient > 250 {
		return ThermalReport{}, errors.New("环境温度应在 -100 至 250 °C 范围内")
	}
	for id, r := range c.Limits {
		if p.Part(id) == nil || r.Validate() != nil {
			return ThermalReport{}, fmt.Errorf("请核对 %s 的位号、额定值与热参数", id)
		}
	}
	s, e := Simulate(p, in)
	if e != nil {
		return ThermalReport{}, e
	}
	result := ThermalReport{Model: s.Model, Parts: map[string]Heat{}, Ambient: c.Ambient, Samples: max(1, len(s.Wave)), Unmodeled: []string{}}
	if len(s.Wave) > 0 {
		result.Duration = s.Wave[len(s.Wave)-1].T
	}
	for _, part := range p.Parts {
		if part.DNP {
			continue
		}
		h := Heat{ID: part.ID, Issues: []string{}, Basis: "稳态或采样平均功耗"}
		switch part.Kind {
		case "capacitor", "inductor":
			h.Basis = "理想储能元件，未计 ESR 或绕组损耗"
		case "led", "diode":
			h.Basis = "电能吸收上界，未扣除光输出"
		case "resistor", "switch":
		case "buffer16":
			h.Basis = "输出导通损耗，未计静态及开关损耗"
		case "source", "clock", "sine":
			h.Basis = "电源输出不计入器件发热"
		default:
			result.Unmodeled = append(result.Unmodeled, part.ID)
			continue
		}
		loss := func(x float64) float64 {
			if slices.Contains([]string{"capacitor", "inductor", "source", "clock", "sine"}, part.Kind) {
				return 0
			}
			return max(0., x)
		}
		if readings := s.Traces[part.ID]; len(readings) > 1 && result.Duration > 0 {
			energy := 0.
			for i, r := range readings {
				h.PeakWatts = max(h.PeakWatts, loss(r.P))
				h.PeakVolts = max(h.PeakVolts, math.Abs(r.V))
				if i > 0 {
					energy += (loss(r.P) + loss(readings[i-1].P)) * .5 * (s.Wave[i].T - s.Wave[i-1].T)
				}
			}
			h.MeanWatts = energy / result.Duration
		} else {
			h.MeanWatts = loss(s.Power[part.ID])
			h.PeakWatts = h.MeanWatts
			if len(part.Pins) == 2 {
				h.PeakVolts = math.Abs(s.Volts[part.Pins[0].Net] - s.Volts[part.Pins[1].Net])
			}
			if part.Kind == "buffer16" {
				family, _ := FamilyOf(part.Kind)
				order, err := modelPins(part, family)
				if err != nil {
					return ThermalReport{}, err
				}
				h.PeakVolts = math.Abs(s.Volts[order[32].Net] - s.Volts[order[33].Net])
			}
		}
		r := c.Limits[part.ID]
		if r.Watts > 0 {
			allowed := r.Allowed(c.Ambient)
			h.AllowedWatts = &allowed
			if h.MeanWatts > allowed+1e-12 {
				h.Issues = append(h.Issues, "超过允许功耗")
			}
		}
		if r.Volts > 0 && h.PeakVolts > r.Volts+1e-9 {
			h.Issues = append(h.Issues, "超过额定电压")
		}
		if r.Theta > 0 && slices.Contains([]string{"resistor", "switch", "led", "diode", "buffer16"}, part.Kind) {
			temp := c.Ambient + r.Theta*h.MeanWatts
			h.Temperature = &temp
			if r.MaxTemp > 0 && temp > r.MaxTemp {
				h.Issues = append(h.Issues, "超过设定温度上限")
			}
		}
		result.Parts[part.ID] = h
	}
	return result, nil
}
