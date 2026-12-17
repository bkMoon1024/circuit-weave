// Package weave models editable circuits. Geometry is in millimetres, rounded
// to a nanometre at the editor boundary. Component values use SI units.
package weave

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const Version = 1

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func round(x float64) float64 {
	n := math.Round(x * 1e6)
	if n == 0 {
		return 0
	}
	return n / 1e6
}
func (p Point) Round() Point             { return Point{round(p.X), round(p.Y)} }
func (p Point) Add(q Point) Point        { return Point{p.X + q.X, p.Y + q.Y}.Round() }
func (p Point) Sub(q Point) Point        { return Point{p.X - q.X, p.Y - q.Y}.Round() }
func (p Point) Distance(q Point) float64 { return math.Hypot(q.X-p.X, q.Y-p.Y) }
func (p Point) Rotate(deg int) Point {
	s, c := math.Sincos(float64(deg%360) * math.Pi / 180)
	return Point{p.X*c - p.Y*s, p.X*s + p.Y*c}.Round()
}
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func (p Point) valid() bool {
	return finite(p.X) && finite(p.Y) && math.Abs(p.X) <= 100000 && math.Abs(p.Y) <= 100000
}
func Bounds(points []Point) (Point, Point) {
	if len(points) == 0 {
		return Point{}, Point{}
	}
	lo, hi := points[0], points[0]
	for _, pt := range points[1:] {
		lo.X = min(lo.X, pt.X)
		lo.Y = min(lo.Y, pt.Y)
		hi.X = max(hi.X, pt.X)
		hi.Y = max(hi.Y, pt.Y)
	}
	return lo, hi
}

type Layer struct {
	Name   string  `json:"name"`
	Color  string  `json:"color"`
	Copper float64 `json:"copper"`
	Gap    float64 `json:"gap"`
	Locked bool    `json:"locked,omitempty"`
}
type Rules struct {
	Width     float64 `json:"width"`
	Clearance float64 `json:"clearance"`
	Edge      float64 `json:"edge"`
	Drill     float64 `json:"drill"`
}
type PadPrimitive struct {
	Center Point   `json:"center"`
	Radius float64 `json:"radius,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
}

type Pin struct {
	CopperOffset Point          `json:"copperOffset,omitzero"`
	ChamferRatio float64        `json:"chamferRatio,omitempty"`
	Chamfer      uint8          `json:"chamfer,omitempty"`
	Extensions   []PadPrimitive `json:"extensions,omitempty"`
	Castellated  bool           `json:"castellated,omitempty"`
	RadiusRatio  float64        `json:"radiusRatio,omitempty"`
	Angle        int            `json:"angle,omitempty"`
	Slot         float64        `json:"slot,omitempty"`
	Mechanical   bool           `json:"mechanical,omitempty"`
	Num          string         `json:"num"`
	Name         string         `json:"name,omitempty"`
	Net          string         `json:"net,omitempty"`
	NC           bool           `json:"nc,omitempty"`
	Offset       Point          `json:"offset"`
	Symbol       Point          `json:"symbol"`
	Width        float64        `json:"width"`
	Height       float64        `json:"height"`
	Hole         float64        `json:"hole,omitempty"`
	Shape        string         `json:"shape,omitempty"`
}
type Part struct {
	Light     string         `json:"light,omitempty"`
	Name      string         `json:"name,omitempty"`
	Glyph     []Mark         `json:"glyph,omitempty"`
	Ports     []string       `json:"ports,omitempty"`
	Lands     []Pin          `json:"lands,omitempty"`
	Units     []UnitPosition `json:"units,omitempty"`
	Silk      []Mark         `json:"silk,omitempty"`
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Label     string         `json:"label"`
	Value     float64        `json:"value"`
	Footprint string         `json:"footprint"`
	At        Point          `json:"at"`
	Sch       Point          `json:"sch"`
	Angle     int            `json:"angle"`
	SchAngle  int            `json:"schAngle"`
	Bottom    bool           `json:"bottom,omitempty"`
	Locked    bool           `json:"locked,omitempty"`
	Pins      []Pin          `json:"pins"`
	Sheet     string         `json:"sheet,omitempty"`
	Model     string         `json:"model,omitempty"`
	DNP       bool           `json:"dnp,omitempty"`
}

func (p Part) Pad(pin Pin) Point {
	o := pin.Offset
	if p.Bottom {
		o.X = -o.X
	}
	return p.At.Add(o.Rotate(p.Angle))
}
func (p Part) Terminal(pin Pin) Point { return p.Sch.Add(pin.Symbol.Rotate(p.SchAngle)) }
func (p Part) Side(n int) int {
	if p.Bottom {
		return n - 1
	}
	return 0
}
func (p Part) Pin(num string) *Pin {
	for i := range p.Pins {
		if p.Pins[i].Num == num {
			return &p.Pins[i]
		}
	}
	return nil
}

type Track struct {
	ID     string  `json:"id"`
	Net    string  `json:"net"`
	Layer  int     `json:"layer"`
	Width  float64 `json:"width"`
	Points []Point `json:"points"`
	Locked bool    `json:"locked,omitempty"`
}
type Via struct {
	ID     string  `json:"id"`
	Net    string  `json:"net"`
	At     Point   `json:"at"`
	Start  int     `json:"start"`
	End    int     `json:"end"`
	Width  float64 `json:"width"`
	Hole   float64 `json:"hole"`
	Locked bool    `json:"locked,omitempty"`
}
type Wire struct {
	Named  bool    `json:"named,omitempty"`
	From   string  `json:"from"`
	To     string  `json:"to"`
	Points []Point `json:"points,omitempty"`
}
type Zone struct {
	Poured  [][]int64 `json:"poured,omitempty"`
	ID      string    `json:"id"`
	Net     string    `json:"net"`
	Layer   int       `json:"layer"`
	Points  []Point   `json:"points"`
	Keepout bool      `json:"keepout,omitempty"`
}
type Project struct {
	Fills   []Fill    `json:"fills,omitempty"`
	Silk    []Mark    `json:"silk,omitempty"`
	Version int       `json:"version"`
	Title   string    `json:"title"`
	Outline []Point   `json:"outline"`
	Cutouts [][]Point `json:"cutouts,omitempty"`
	Layers  []Layer   `json:"layers"`
	Rules   Rules     `json:"rules"`
	Parts   []Part    `json:"parts"`
	Tracks  []Track   `json:"tracks"`
	Vias    []Via     `json:"vias"`
	Zones   []Zone    `json:"zones"`
	Wires   []Wire    `json:"wires"`
	Notes   []string  `json:"notes,omitempty"`
}

func Rect(x, y, w, h float64) []Point { return []Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}} }
func DefaultLayers(n int) []Layer {
	if n < 2 || n > 32 {
		return nil
	}
	colors := []string{"#ed775e", "#e5b64f", "#a18afb", "#37c2a4", "#db7fae"}
	out := make([]Layer, n)
	for i := range out {
		name := "In" + strconv.Itoa(i) + ".Cu"
		col := colors[i%len(colors)]
		if i == 0 {
			name = "F.Cu"
		}
		if i == n-1 {
			name = "B.Cu"
			col = "#54a9ed"
		}
		out[i] = Layer{Name: name, Color: col, Copper: .035, Gap: round((1.6 - .035*float64(n)) / float64(n-1))}
	}
	out[n-1].Gap = 0
	return out
}
func New(title string) Project {
	return Project{Version: Version, Title: title, Outline: Rect(0, 0, 64, 40), Layers: DefaultLayers(2), Rules: Rules{.35, .2, .35, .2}, Parts: []Part{}, Tracks: []Track{}, Vias: []Via{}, Zones: []Zone{}, Wires: []Wire{}}
}
func (p Project) Part(id string) *Part {
	for i := range p.Parts {
		if p.Parts[i].ID == id {
			return &p.Parts[i]
		}
	}
	return nil
}
func (p Project) Pin(ref string) *Pin {
	id, num, _ := strings.Cut(ref, ".")
	if part := p.Part(id); part != nil {
		return part.Pin(num)
	}
	return nil
}
func (part Part) Clone() Part {
	q := part
	q.Ports = slices.Clone(part.Ports)
	q.Pins = slices.Clone(part.Pins)
	for i := range q.Pins {
		q.Pins[i].Extensions = slices.Clone(part.Pins[i].Extensions)
	}
	q.Silk = cloneMarks(part.Silk)
	q.Glyph = cloneMarks(part.Glyph)
	q.Lands = slices.Clone(part.Lands)
	for i := range q.Lands {
		q.Lands[i].Extensions = slices.Clone(part.Lands[i].Extensions)
	}
	q.Units = slices.Clone(part.Units)
	for j := range q.Units {
		q.Units[j].Pins = slices.Clone(part.Units[j].Pins)
	}
	return q
}
func (p Project) Clone() Project {
	q := p
	q.Fills = slices.Clone(p.Fills)
	for i := range q.Fills {
		q.Fills[i].Spans = slices.Clone(p.Fills[i].Spans)
	}
	q.Silk = cloneMarks(p.Silk)
	q.Parts = slices.Clone(p.Parts)
	for i := range p.Parts {
		q.Parts[i] = p.Parts[i].Clone()
	}
	q.Layers = slices.Clone(p.Layers)
	q.Outline = slices.Clone(p.Outline)
	q.Tracks = slices.Clone(p.Tracks)
	q.Vias = slices.Clone(p.Vias)
	q.Zones = slices.Clone(p.Zones)
	q.Wires = slices.Clone(p.Wires)
	q.Notes = slices.Clone(p.Notes)
	q.Cutouts = slices.Clone(p.Cutouts)
	for i := range q.Cutouts {
		q.Cutouts[i] = slices.Clone(p.Cutouts[i])
	}
	for i := range q.Tracks {
		q.Tracks[i].Points = slices.Clone(p.Tracks[i].Points)
	}
	for i := range q.Zones {
		q.Zones[i].Points = slices.Clone(p.Zones[i].Points)
		q.Zones[i].Poured = slices.Clone(p.Zones[i].Poured)
		for j := range q.Zones[i].Poured {
			q.Zones[i].Poured[j] = slices.Clone(p.Zones[i].Poured[j])
		}
	}
	for i := range q.Wires {
		q.Wires[i].Points = slices.Clone(p.Wires[i].Points)
	}
	return q
}
func (p Project) Hash() string {
	b, e := json.Marshal(p)
	if e != nil {
		return ""
	}
	// PostgreSQL jsonb normalizes negative zero. Leave string values intact.
	if bytes.Contains(b, []byte("-0")) {
		b = normalizeZero(b)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (p Project) Nets() map[string][]string {
	nets := map[string][]string{}
	for _, part := range p.Parts {
		for _, pin := range part.Pins {
			if pin.Net != "" {
				nets[pin.Net] = append(nets[pin.Net], part.ID+"."+pin.Num)
			}
		}
	}
	for k := range nets {
		slices.Sort(nets[k])
	}
	return nets
}

var idRE = regexp.MustCompile(`^[\p{L}\p{N}_+@#?~:/-]{1,100}$`)
var colorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func textOK(s string, n int) bool {
	return len(s) <= n && utf8.ValidString(s) && !strings.ContainsAny(s, "\x00\r\n")
}
func positive(v float64) bool { return v > 0 && v <= 1000 }
func validatePoints(pts []Point, minN int) bool {
	if len(pts) < minN || len(pts) > 20000 {
		return false
	}
	for _, pt := range pts {
		if !pt.valid() {
			return false
		}
	}
	return true
}
func validPad(pin Pin) bool {
	if !pin.CopperOffset.valid() || pin.CopperOffset != (Point{}) && (pin.Hole <= 0 || math.Abs(pin.CopperOffset.X) > pin.Width/2 || math.Abs(pin.CopperOffset.Y) > pin.Height/2) {
		return false
	}
	if pin.Chamfer > 15 || !(pin.ChamferRatio >= 0 && pin.ChamferRatio <= .5) || pin.Chamfer != 0 && (pin.ChamferRatio == 0 || pin.Shape != "roundrect") {
		return false
	}
	if len(pin.Extensions) > 32 || len(pin.Extensions) > 0 && pin.Shape != "rect" {
		return false
	}
	for _, v := range pin.Extensions {
		if !v.Center.valid() || !(positive(v.Radius) && v.Width == 0 && v.Height == 0 || v.Radius == 0 && positive(v.Width) && positive(v.Height)) {
			return false
		}
	}
	return (!pin.Castellated || pin.Hole > 0 && !pin.Mechanical) && pin.RadiusRatio >= 0 && pin.RadiusRatio <= .5 && (pin.RadiusRatio == 0 || pin.Shape == "roundrect") && pin.Offset.valid() && pin.Symbol.valid() && positive(pin.Width) && positive(pin.Height) && pin.Hole >= 0 && pin.Hole <= max(pin.Width, pin.Height)+1e-6 && pin.Slot >= 0 && pin.Slot <= max(pin.Width, pin.Height)+1e-6 && pin.Angle >= -360 && pin.Angle <= 360 && textOK(pin.Shape, 32)
}
func (p Project) Validate() error {
	if p.Version != Version || !textOK(p.Title, 300) || strings.TrimSpace(p.Title) == "" {
		return errors.New("invalid project header")
	}
	if !validMarks(p.Silk) {
		return errors.New("invalid board silkscreen")
	}
	if !validPolygon(p.Outline) || len(p.Layers) < 2 || len(p.Layers) > 32 {
		return errors.New("invalid outline or stack")
	}
	if !(positive(p.Rules.Width) && positive(p.Rules.Clearance) && positive(p.Rules.Edge) && positive(p.Rules.Drill)) {
		return errors.New("invalid design rules")
	}
	lo, hi := Bounds(p.Outline)
	if hi.X-lo.X < 1 || hi.Y-lo.Y < 1 {
		return errors.New("empty board")
	}
	if len(p.Parts) > 5000 || len(p.Tracks) > 30000 || len(p.Vias) > 10000 || len(p.Zones) > 5000 || len(p.Wires) > 30000 || len(p.Notes) > 512 {
		return errors.New("project limit exceeded")
	}
	names := map[string]bool{}
	for _, l := range p.Layers {
		if names[l.Name] || !textOK(l.Name, 96) || l.Name == "" || !colorRE.MatchString(l.Color) || !positive(l.Copper) || !(l.Gap >= 0 && l.Gap <= 100) {
			return errors.New("invalid copper layer")
		}
		names[l.Name] = true
	}
	if len(p.Cutouts) > 500 {
		return errors.New("too many cutouts")
	}
	for k, cut := range p.Cutouts {
		if !validPolygon(cut) || !inside(cut[0], p.Outline) || polysTouch(cut, p.Outline) {
			return errors.New("invalid cutout")
		}
		for _, other := range p.Cutouts[:k] {
			if inside(cut[0], other) || inside(other[0], cut) || polysTouch(cut, other) {
				return errors.New("overlapping cutouts")
			}
		}
	}
	ids := map[string]bool{}
	register := func(id string) bool {
		if ids[id] || !idRE.MatchString(id) {
			return false
		}
		ids[id] = true
		return true
	}
	n := len(p.Layers)
	count := 0
	endpoints := map[string]string{}
	for _, part := range p.Parts {
		if part.Light != "" && (part.Kind != "led" || !slices.Contains([]string{"red", "amber", "green", "blue", "white"}, part.Light)) {
			return fmt.Errorf("invalid indicator color for %s", part.ID)
		}
		if !textOK(part.Name, 160) {
			return fmt.Errorf("invalid component name for %s", part.ID)
		}
		if len(part.Lands) > 4096 || len(part.Units) > 256 {
			return errors.New("excessive footprint complexity")
		}
		for _, x := range part.Lands {
			if x.Net != "" || x.NC || part.Pin(x.Num) == nil || !validPad(x) {
				return fmt.Errorf("invalid extra pad for %s.%s", part.ID, x.Num)
			}
			count++
		}
		for _, u := range part.Units {
			if !u.Offset.valid() || !textOK(u.Unit, 64) || len(u.Pins) > 2048 {
				return errors.New("invalid symbol unit")
			}
		}
		if !part.portsValid() {
			return fmt.Errorf("invalid port mapping on %s", part.ID)
		}
		if !validMarks(part.Silk) {
			return fmt.Errorf("%s invalid silkscreen", part.ID)
		}
		if !validMarks(part.Glyph) {
			return fmt.Errorf("%s invalid schematic strokes", part.ID)
		}
		if !register(part.ID) || !part.At.valid() || !part.Sch.valid() || !finite(part.Value) || math.Abs(part.Value) > 1e16 || len(part.Pins) < 1 || len(part.Pins) > 2048 || !textOK(part.Label, 256) || !textOK(part.Footprint, 256) || !textOK(part.Kind, 64) || part.Kind == "" || !textOK(part.Model, 256) || !textOK(part.Sheet, 256) || part.Angle > 360000 || part.Angle < -360000 || part.SchAngle > 360000 || part.SchAngle < -360000 {
			return fmt.Errorf("invalid or duplicate part %q", part.ID)
		}
		for _, pin := range part.Pins {
			ref := part.ID + "." + pin.Num
			if _, ok := endpoints[ref]; ok || !textOK(pin.Num, 64) || pin.Num == "" || !textOK(pin.Net, 256) || !textOK(pin.Name, 256) || !validPad(pin) || pin.NC && pin.Net != "" {
				return fmt.Errorf("invalid pad %s", ref)
			}
			endpoints[ref] = pin.Net
			count++
		}
	}
	for _, t := range p.Tracks {
		if !register(t.ID) || t.Net == "" || !textOK(t.Net, 256) || t.Layer < 0 || t.Layer >= n || !positive(t.Width) || !validatePoints(t.Points, 2) {
			return fmt.Errorf("invalid track %s", t.ID)
		}
		count += len(t.Points)
	}
	for _, v := range p.Vias {
		if !register(v.ID) || v.Net == "" || !textOK(v.Net, 256) || !v.At.valid() || v.Start < 0 || v.End >= n || v.Start >= v.End || !positive(v.Width) || !positive(v.Hole) || v.Hole >= v.Width {
			return fmt.Errorf("invalid via %s", v.ID)
		}
	}
	contours := 0
	for _, z := range p.Zones {
		if len(z.Poured) > 0 && (z.Keepout || z.Net == "" || len(z.Poured) > 4096 || p.filled(z.ID)) {
			return errors.New("invalid source fill")
		}
		for _, contour := range z.Poured {
			contours += len(contour) / 2
			if contours > 200000 || !validContour(contour) {
				return errors.New("invalid poured contour")
			}
		}
		if !register(z.ID) || !textOK(z.Net, 256) || z.Layer < 0 || z.Layer >= n || !validatePoints(z.Points, 3) {
			return fmt.Errorf("invalid zone %s", z.ID)
		}
		count += len(z.Points)
	}
	for _, w := range p.Wires {
		if w.Named && len(w.Points) > 0 || endpoints[w.From] == "" || endpoints[w.From] != endpoints[w.To] || w.From == w.To || !validatePoints(w.Points, 0) {
			return errors.New("invalid wire")
		}
		count += len(w.Points)
	}
	if err := p.validateFills(); err != nil {
		return err
	}
	if count > 100000 {
		return errors.New("too many points")
	}
	return nil
}
