package weave

import (
	"errors"
	"fmt"
	"slices"
)

func (p Project) padAt(ref string, pt Point, layer int) (Point, error) {
	pin := p.Pin(ref)
	if pin == nil || pin.NC || pin.Mechanical {
		return Point{}, fmt.Errorf("%s 不是可布线焊盘", ref)
	}
	for _, land := range p.physicalTerms(ref) {
		if land.pos.Distance(pt) <= 1e-5 {
			if !land.through && land.side != layer {
				return Point{}, fmt.Errorf("%s 不在当前铜层，请切换到 %s", ref, p.Layers[land.side].Name)
			}
			return land.pos, nil
		}
	}
	return Point{}, fmt.Errorf("%s 位置已改变，请重新选择焊盘", ref)
}

// Routing from pads assigns a new logical net only when a pad is unassigned.
// The membership and copper are committed together and share one undo step.
func (p *Project) contactTrack(c Command) error {
	if p.layerLocked(c.Layer, c.Layer) {
		return errors.New("当前铜层不存在或已锁定")
	}
	if c.From == "" || c.To == "" || c.On || len(c.Points) < 2 || len(c.Points) > 256 || !validatePoints(c.Points, 2) {
		return errors.New("请选择起点和终点焊盘")
	}
	a, err := p.padAt(c.From, c.Points[0], c.Layer)
	if err != nil {
		return err
	}
	b, err := p.padAt(c.To, c.Points[len(c.Points)-1], c.Layer)
	if err != nil {
		return err
	}
	if a == b {
		return errors.New("不能在同一个焊盘上结束走线")
	}
	from, to := p.Pin(c.From), p.Pin(c.To)
	if from.Net != "" && to.Net != "" && from.Net != to.Net {
		return errors.New("两个焊盘属于不同网络，请先核对原理图")
	}
	if from.Net == "" || to.Net == "" {
		if c.From == c.To {
			return errors.New("需要两个不同的引脚来建立网络")
		}
		if err = p.edit(Command{Op: "connect", From: c.From, To: c.To}); err != nil {
			return err
		}
	}
	if c.Net != "" && from.Net != c.Net {
		return errors.New("焊盘所属网络已改变")
	}
	if c.Width != 0 && c.Width != p.Rules.Width {
		return errors.New("交互布线使用当前规则线宽")
	}
	if len(c.Points) == 2 {
		for _, track := range p.Tracks {
			if track.Layer != c.Layer || track.Net != from.Net {
				continue
			}
			x, y := track.Points[0], track.Points[len(track.Points)-1]
			if x == a && y == b || x == b && y == a {
				return nil
			}
		}
	}
	p.clearFills()
	devices := p.copper()
	path := []Point{a}
	budget := 2000000
	for i, pt := range c.Points[1:] {
		pt = pt.Round()
		if i == len(c.Points)-2 {
			pt = b
		}
		prev := path[len(path)-1]
		if prev == pt {
			continue
		}
		segment := routePath(*p, devices, from.Net, prev, pt, c.Layer, &budget)
		if len(segment) < 2 {
			return errors.New("当前层没有满足间距的走线，请换层或增加折点")
		}
		path = append(path, segment[1:]...)
	}
	path = simplify(path)
	if len(path) < 2 || path[0] != a || path[len(path)-1] != b {
		return errors.New("走线起点或终点无效")
	}
	for _, t := range p.Tracks {
		if t.Net == from.Net && t.Layer == c.Layer && slices.Equal(t.Points, path) {
			return nil
		}
	}
	p.Tracks = append(p.Tracks, Track{ID: p.NextID("T"), Net: from.Net, Layer: c.Layer, Width: p.Rules.Width, Points: path})
	return nil
}
