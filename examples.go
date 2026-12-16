package weave

import (
	"fmt"
	"strings"
)

type Lesson struct {
	Key   string   `json:"key"`
	Title string   `json:"title"`
	Topic string   `json:"topic"`
	Goal  string   `json:"goal"`
	Steps []string `json:"steps"`
	Probe string   `json:"probe"`
}

func Lessons() []Lesson {
	return []Lesson{
		{"led", "一盏灯的电流路径", "开关与限流", "闭合开关，检查 LED 电流，再比较不同限流电阻。", []string{"找到电源正极和 LED 阳极，指出电流回路。", "闭合 SW1，测量 D1 电流。", "把 R1 从 330 Ω 改成 1 kΩ，复测并解释亮度差异。"}, "LED"},
		{"layers", "穿过四层板的电源线", "层叠与过孔", "沿同一网络检查顶层、内层及过孔的真实连接。", []string{"展开四个铜层，找出两个过孔。", "隐藏内层再检查，比较网络是否变化。", "移除一个过孔，检查断点并撤销。"}, "LED"},
		{"rc", "电容需要多久充满", "RC 瞬态", "观察阶跃响应，验证一个时间常数时的电压。", []string{"读取 R1 和 C1 的参数并计算时间常数。", "测量 1 ms 时 OUT 电压。", "把电容增大一倍，比较相同时间的电压。"}, "OUT"},
		{"divider", "分压器的中点电压", "直流测量", "从电阻比预测输出，验证负载对中点电压的影响。", []string{"记录 5 V 输入下的输出。", "将 R2 改为 2 kΩ。", "计算分压比并与 OUT 测量值核对。"}, "OUT"},
		{"logic", "两只开关的异或逻辑", "数字电路", "组合两个输入，按真值表核对输出。", []string{"观察两只开关都断开时的灯。", "分别闭合其中一只。", "同时闭合，再对比与门和或门行为。"}, "OUT"},
		{"bank", "八路输入状态指示板", "多通道 PCB", "沿顶层信号线和底层地线检查八路独立开关，比较各支路电流。", []string{"从 SW3 的第二脚沿顶层追踪到 R3 和 D3。", "只显示底层，检查八个阴极和输入端的回路。", "组合不同的开关，核对电源总电流与各支路电流之和。"}, "LED3"},
		{"timer", "NE555 闪烁节拍", "定时器与波形", "测量充放电时间，比较 RC 参数对振荡频率的影响。", []string{"追踪 2、6 脚共用的定时节点。", "在 OUT 波形上测量相邻上升沿的间隔。", "增大 R2，比较周期和占空比。"}, "OUT"},
		{"clockdiv", "T 触发器的时钟二分频", "触发器与双通道波形", "比较 100 Hz 时钟和 T 触发器输出，观察每个上升沿的翻转。", []string{"在测量设置中同时选择 CLK 和 OUT。", "移动采样点，找到输入的四个上升沿。", "比较相邻两次输出上升沿之间的时间。"}, "OUT"},
	}
}
func Example(key string) Project {
	p := New("空白工程")
	for _, l := range Lessons() {
		if l.Key == key {
			p.Title = l.Title
		}
	}
	add := func(kind, id string, v float64, x, y float64, angle int, nets string) {
		c := Make(kind, id, Point{x, y})
		c.Angle = angle
		c.SchAngle = angle
		c.Sch = Point{x * 1.6, y * 1.6}.Round()
		if v != 0 {
			c.Value = v
			c.Label = ValueLabel(kind, v)
		}
		for i, n := range strings.Fields(nets) {
			c.Pins[i].Net = n
		}
		p.Parts = append(p.Parts, c)
	}
	switch key {
	case "led", "layers":
		add("source", "V1", 5, 12, 20, 90, "VCC GND")
		add("switch", "SW1", 0, 29, 10, 0, "VCC SW")
		add("resistor", "R1", 330, 49, 14, 90, "SW LED")
		add("led", "D1", 2, 39, 30, 180, "LED GND")
	case "divider", "rc":
		add("source", "V1", 5, 13, 20, 90, "VIN GND")
		add("resistor", "R1", 1000, 32, 10, 0, "VIN OUT")
		if key == "rc" {
			add("capacitor", "C1", 1e-6, 50, 21, 90, "OUT GND")
		} else {
			add("resistor", "R2", 1000, 50, 21, 90, "OUT GND")
		}
		add("pin", "TP1", 0, 38, 22, 0, "OUT")
	case "bank":
		p.Outline = []Point{{0, 2}, {2, 0}, {84, 0}, {86, 2}, {86, 52}, {84, 54}, {2, 54}, {0, 52}}
		for _, center := range []Point{{4, 4}, {82, 4}, {82, 50}, {4, 50}} {
			var hole []Point
			for angle := 0; angle < 360; angle += 15 {
				hole = append(hole, center.Add(Point{1.6, 0}.Rotate(angle)))
			}
			p.Cutouts = append(p.Cutouts, hole)
		}
		add("source", "V1", 5, 7, 28, 90, "VCC GND")
		add("capacitor", "C1", 100e-9, 8.5, 13, 90, "VCC GND")
		for i := 1; i <= 8; i++ {
			x := 17 + float64(i-1)*8.5
			ch := fmt.Sprint(i)
			add("switch", "SW"+ch, 0, x, 40, -90, "VCC IN"+ch)
			add("resistor", "R"+ch, 330, x, 23, -90, "IN"+ch+" LED"+ch)
			add("led", "D"+ch, 2, x, 9, -90, "LED"+ch+" GND")
			add("pin", "TP"+ch, 0, x+2.75, 31, 0, "IN"+ch)
		}
		p.Rules.Width = .42
	case "clockdiv":
		p.Outline = Rect(0, 0, 74, 44)
		add("source", "V1", 5, 9, 10, 90, "VCC GND")
		add("clock", "V2", 100, 9, 32, 90, "CLK GND")
		add("tff", "U1", 0, 32, 21, 0, "VCC CLK GND OUT GND")
		add("resistor", "R1", 330, 50, 20, 0, "OUT LED")
		add("led", "D1", 2, 65, 25, 90, "LED GND")
	case "logic":
		p.Outline = Rect(0, 0, 80, 46)
		add("source", "V1", 5, 8, 23, 90, "VCC GND")
		add("switch", "SW1", 0, 21, 10, 0, "VCC A")
		add("switch", "SW2", 0, 21, 32, 0, "VCC B")
		add("resistor", "R1", 10000, 32, 10, 90, "A GND")
		add("resistor", "R2", 10000, 32, 32, 90, "B GND")
		add("xor", "U1", 0, 45, 22, 0, "A B OUT GND")
		add("resistor", "R3", 330, 60, 15, 0, "OUT LED")
		add("led", "D1", 2, 70, 26, 90, "LED GND")
	case "timer":
		p.Outline = Rect(0, 0, 80, 52)
		add("source", "V1", 5, 8, 25, 90, "VCC GND")
		add("timer", "U1", 0, 37, 26, 0, "GND CAP OUT VCC CTRL CAP DIS VCC")
		add("resistor", "R1", 10000, 25, 9, 0, "VCC DIS")
		add("resistor", "R2", 47000, 52, 9, 0, "DIS CAP")
		add("capacitor", "C1", 10e-6, 55, 24, 90, "CAP GND")
		add("capacitor", "C2", 10e-9, 42, 42, 0, "CTRL GND")
		add("resistor", "R3", 330, 21, 35, 90, "OUT LED")
		add("led", "D1", 2, 12, 43, 180, "LED GND")
	default:
		return p
	}
	if key == "layers" {
		p.Layers = DefaultLayers(4)
	}
	if e := route(&p, "", 0); e != nil {
		p.Notes = append(p.Notes, e.Error())
	}
	if key == "bank" || key == "led" || key == "layers" || key == "divider" || key == "rc" {
		for i := range p.Tracks {
			if p.Tracks[i].Net == "GND" {
				p.Tracks[i].Layer = len(p.Layers) - 1
			}
		}
	}
	if key == "layers" {
		p, _ = Apply(p, Command{Op: "unroute", Net: "SW"})
		pts := []Point{p.Part("SW1").Pad(*p.Pin("SW1.2")), {36, 10}, {45, 10}, p.Part("R1").Pad(*p.Pin("R1.1"))}
		for i := 0; i < 3; i++ {
			layer := 0
			if i == 1 {
				layer = 1
			}
			p.Tracks = append(p.Tracks, Track{p.NextID("T"), "SW", layer, .5, pts[i : i+2], false})
		}
		for i, pt := range pts[1:3] {
			p.Vias = append(p.Vias, Via{fmt.Sprintf("VIA%d", i+1), "SW", pt, 0, 3, 1.2, .5, false})
		}
	}
	return p
}
