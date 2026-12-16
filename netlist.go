package weave

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

func (d *Document) applyNetlist(root string, source *expr) error {
	name := strings.ReplaceAll(source.get("design").get("source").arg(1), "\\", "/")
	if path.Base(name) != path.Base(root) {
		return errors.New("根图页与网表来源不一致")
	}
	if len(source.get("nets").all("net")) == 0 {
		return errors.New("网表没有可用连接")
	}
	pins := map[string]*Pin{}
	for i := range d.Project.Parts {
		c := &d.Project.Parts[i]
		for j := range c.Pins {
			pin := &c.Pins[j]
			pins[c.ID+"."+pin.Num] = pin
		}
	}
	linked := map[string]string{}
	for _, net := range source.get("nets").all("net") {
		name := net.get("name").arg(1)
		if name == "" || !textOK(name, 256) {
			return errors.New("invalid KiCad netlist label")
		}
		for _, node := range net.all("node") {
			ref := node.get("ref").arg(1) + "." + node.get("pin").arg(1)
			pin := pins[ref]
			if pin == nil {
				return fmt.Errorf("原理图缺少网表对应脚 %s", ref)
			}
			if linked[ref] != "" && linked[ref] != name {
				return fmt.Errorf("网表端点 %s 重复归属", ref)
			}
			linked[ref] = name
		}
	}
	for _, ref := range keys(pins) {
		pin := pins[ref]
		name := linked[ref]
		if name == "" {
			if pin.Net != "" && !pin.NC {
				return fmt.Errorf("网表缺少已连接的 %s", ref)
			}
			continue
		}
		if pin.NC && !strings.HasPrefix(name, "unconnected-") {
			return fmt.Errorf("不连接标记冲突 %s", ref)
		}
		if pin.NC {
			continue
		}
		pin.Net = name
	}
	for _, wire := range d.Project.Wires {
		if pins[wire.From].Net != pins[wire.To].Net {
			return fmt.Errorf("图纸与网表连线不一致 %s / %s", wire.From, wire.To)
		}
	}
	d.warn("总线端点按配套 KiCad 网表核对")
	return nil
}
