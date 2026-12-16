package weave

import (
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
)

type sheetPort struct {
	at        Point
	child     *expr
	name, net string
}
type sheetPage struct {
	resolved             bool
	id                   int
	instance, name       string
	doc                  Document
	global, hierarchical map[string]bool
	alias                map[string]string
	ports                []*sheetPort
}
type sheetNet struct {
	page int
	name string
}
type sheetLink struct{ a, b sheetNet }

func (s *sheetPage) reference(symbol *expr) (string, error) {
	var ref string
	anyPath := false
	for _, project := range symbol.get("instances").all("project") {
		for _, instance := range project.all("path") {
			anyPath = true
			if instance.arg(1) != s.instance {
				continue
			}
			next := instance.get("reference").arg(1)
			if ref != "" && ref != next {
				return "", errors.New("ambiguous sheet reference")
			}
			ref = next
		}
	}
	if anyPath && ref == "" {
		return "", fmt.Errorf("找不到图页 %s 的符号实例 %s", s.name, symbol.prop("Reference"))
	}
	return ref, nil
}

func sheetField(sheet *expr, field string) string {
	for _, p := range sheet.all("property") {
		if strings.EqualFold(strings.ReplaceAll(p.arg(1), " ", ""), field) {
			return p.arg(2)
		}
	}
	return ""
}

func sheetFile(parent string, sheet *expr) (string, error) {
	file := strings.ReplaceAll(sheetField(sheet, "Sheetfile"), "\\", "/")
	if file == "" || path.IsAbs(file) || strings.ContainsAny(file, ":$\x00") {
		return "", errors.New("invalid sheet path")
	}
	name := path.Join(path.Dir(parent), file)
	if name == ".." || strings.HasPrefix(name, "../") {
		return "", errors.New("sheet outside archive")
	}
	return name, nil
}

func readSheets(files map[string]*expr, companion *expr) (Document, error) {
	referenced := map[string]bool{}
	for _, file := range keys(files) {
		for _, sheet := range files[file].all("sheet") {
			name, e := sheetFile(file, sheet)
			if e != nil {
				return Document{}, e
			}
			if files[name] == nil {
				return Document{}, fmt.Errorf("压缩包缺少子图页 %s", name)
			}
			referenced[name] = true
		}
	}
	root := ""
	for _, file := range keys(files) {
		if !referenced[file] {
			if root != "" {
				return Document{}, errors.New("请选择一个根图页及其配套子图页")
			}
			root = file
		}
	}
	if root == "" {
		return Document{}, errors.New("图页存在循环引用")
	}
	title := strings.TrimSuffix(path.Base(root), path.Ext(root))
	result := Document{Project: New(title), Format: "kicad_sch", Warnings: []string{}}
	if len(files) == 1 && companion == nil {
		if e := result.readSch(files[root]); e != nil {
			return Document{}, e
		}
		if len(result.Project.Parts) == 0 {
			return Document{}, errors.New("no schematic symbols")
		}
		return result, result.Project.Validate()
	}
	var pages []*sheetPage
	var links []sheetLink
	busy, visited := map[string]bool{}, map[string]bool{}
	instances := map[string]bool{}
	parts, points := 0, 0
	var load func(string, string, string, int) (*sheetPage, error)
	load = func(file, instance, name string, depth int) (*sheetPage, error) {
		if busy[file] || instances[instance] {
			return nil, errors.New("循环或重复的图页实例")
		}
		if depth > 15 || len(pages) >= 64 {
			return nil, errors.New("分层图纸超出 64 页或 16 层限制")
		}
		busy[file], visited[file], instances[instance] = true, true, true
		defer delete(busy, file)
		page := &sheetPage{id: len(pages) + 1, instance: instance, name: name, global: map[string]bool{}, hierarchical: map[string]bool{}, alias: map[string]string{}, doc: Document{Project: New(title)}}
		pages = append(pages, page)
		page.resolved = companion != nil
		node := files[file]
		for _, sheet := range node.all("sheet") {
			for _, pin := range sheet.all("pin") {
				page.ports = append(page.ports, &sheetPort{at: pin.get("at").point(), child: sheet, name: strings.ReplaceAll(pin.arg(1), "{slash}", "/")})
			}
		}
		if e := page.doc.readSchPage(node, page); e != nil {
			return nil, fmt.Errorf("%s: %w", file, e)
		}
		parts += len(page.doc.Project.Parts)
		for _, c := range page.doc.Project.Parts {
			points += len(c.Pins)
		}
		if parts > 5000 || points > 100000 {
			return nil, errors.New("expanded design exceeds limit")
		}
		for _, s := range keys(page.global) {
			links = append(links, sheetLink{sheetNet{page.id, page.alias[s]}, sheetNet{0, s}})
		}
		for _, sheet := range node.all("sheet") {
			sub, e := sheetFile(file, sheet)
			if e != nil {
				return nil, e
			}
			uuid := sheet.get("uuid").arg(1)
			label := sheetField(sheet, "Sheetname")
			if uuid == "" || label == "" {
				return nil, errors.New("缺少子图页标识或名称")
			}
			child, e := load(sub, instance+"/"+uuid, strings.TrimRight(name, "/")+"/"+label, depth+1)
			if e != nil {
				return nil, e
			}
			for _, tap := range page.ports {
				if tap.child != sheet {
					continue
				}
				if !child.hierarchical[tap.name] {
					return nil, fmt.Errorf("图页 %s 缺少层次端口 %s", child.name, tap.name)
				}
				if tap.net != "" {
					links = append(links, sheetLink{sheetNet{page.id, tap.net}, sheetNet{child.id, child.alias[tap.name]}})
				}
			}
		}
		return page, nil
	}
	if _, e := load(root, "/"+files[root].get("uuid").arg(1), "/", 0); e != nil {
		return Document{}, e
	}
	if len(visited) != len(files) || parts == 0 {
		return Document{}, errors.New("存在未解析图页或空工程")
	}
	if e := result.combineSheets(pages, links); e != nil {
		return Document{}, e
	}
	if companion != nil {
		if e := result.applyNetlist(root, companion); e != nil {
			return Document{}, e
		}
	}
	result.warn(fmt.Sprintf("已展开 %d 个图页实例。层次端口和全局标签已合并，导出为平面图纸。", len(pages)))
	return result, result.Project.Validate()
}

func (d *Document) combineSheets(pages []*sheetPage, links []sheetLink) error {
	parent := map[sheetNet]sheetNet{}
	find := func(k sheetNet) sheetNet {
		for {
			next, ok := parent[k]
			if !ok || next == k {
				return k
			}
			k = next
		}
	}
	for _, link := range links {
		a, b := find(link.a), find(link.b)
		if a == b {
			continue
		}
		if a.page == 0 && b.page == 0 {
			return fmt.Errorf("全局网络冲突 %s / %s", a.name, b.name)
		}
		if a.page > b.page {
			a, b = b, a
		}
		parent[b] = a
	}
	used := map[string]sheetNet{}
	ids := map[string]bool{}
	cols := int(math.Ceil(math.Sqrt(float64(len(pages)))))
	var width, height float64
	mins := make([]Point, len(pages))
	for i, page := range pages {
		var pts []Point
		for _, c := range page.doc.Project.Parts {
			pts = append(pts, c.Sch)
			for _, pin := range c.Pins {
				pts = append(pts, c.Terminal(pin))
			}
		}
		if len(pts) == 0 {
			continue
		}
		lo, hi := Bounds(pts)
		mins[i] = lo
		width = max(width, hi.X-lo.X+40.64)
		height = max(height, hi.Y-lo.Y+40.64)
	}
	for i, page := range pages {
		off := Point{20.32 + float64(i%cols)*width, 20.32 + float64(i/cols)*height}.Sub(mins[i])
		for _, c := range page.doc.Project.Parts {
			if ids[c.ID] {
				return fmt.Errorf("图页间位号重复 %s，请在源工程重新标注", c.ID)
			}
			ids[c.ID] = true
			c.Sheet = page.name
			c.Sch = c.Sch.Add(off)
			for j := range c.Pins {
				pin := &c.Pins[j]
				if pin.Net == "" {
					continue
				}
				key := find(sheetNet{page.id, pin.Net})
				name := key.name
				if key.page > 1 {
					name = pages[key.page-1].name + "/" + name
				}
				if prior, ok := used[name]; ok && prior != key {
					return fmt.Errorf("图页局部网络重名 %s", name)
				}
				used[name] = key
				pin.Net = name
			}
			d.Project.Parts = append(d.Project.Parts, c)
		}
		for _, wire := range page.doc.Project.Wires {
			for j := range wire.Points {
				wire.Points[j] = wire.Points[j].Add(off)
			}
			d.Project.Wires = append(d.Project.Wires, wire)
		}
		for _, m := range page.doc.Warnings {
			d.warn(m)
		}
	}
	placeMissing(&d.Project)
	return nil
}
