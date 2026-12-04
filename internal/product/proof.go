package product

import (
	"fmt"
	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
	"math"
)

// hasSegment 判断回查中是否存在指定原因且覆盖给定时间段的记录。
func hasSegment(review []measure.Segment, reason string, start, end float64) bool {
	for _, s := range review {
		if s.Reason == reason && math.Abs(s.Start-start) < 0.001 && math.Abs(s.End-end) < 0.001 {
			return true
		}
	}
	return false
}

func checks() map[string]webkit.Check {
	return map[string]webkit.Check{
		"axis": func(p webkit.Probe) error {
			var in measure.Input
			var r measure.Report
			if e := p.Call("GET", endpoint+"/sample", nil, &in, 200); e != nil {
				return e
			}
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			for _, b := range r.Bands {
				if b.AxisDB == nil || math.Abs(*b.AxisDB) > .01 || b.Points[0].Coherence < .99 || b.Actual != b.Requested {
					return fmt.Errorf("轴向基准不符")
				}
			}
			return nil
		},
		"beam": func(p webkit.Probe) error {
			var r measure.Report
			if e := p.Call("POST", endpoint, sample(), &r, 200); e != nil {
				return e
			}
			a, c := r.Bands[0].Width.Total, r.Bands[2].Width.Total
			rear := r.Bands[0].FrontBack
			if a == nil || c == nil || *a <= *c || rear == nil || math.Abs(*rear+20*math.Log10(.12)) > .03 {
				return fmt.Errorf("宽度顺序或前后比错误")
			}
			return nil
		},
		"gap": func(p webkit.Probe) error {
			in := sample()
			in.Captures = append(in.Captures[:1], in.Captures[2:]...)
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			for _, b := range r.Bands {
				if b.Width.Right != nil || b.Width.Total != nil {
					return fmt.Errorf("跨缺口产生伪交点")
				}
			}
			return nil
		},
		"reference": func(p webkit.Probe) error {
			in := sample()
			in.Captures[0].WAV = measure.EncodeWAV(16000, make([]float64, 1536), make([]float64, 1536))
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Bands[0].AxisDB != nil || r.Bands[0].Points[0].Status != "reference_silent" || r.Bands[0].Points[1].GainDB == nil {
				return fmt.Errorf("轴向缺测错误传播")
			}
			return nil
		},
		"format": func(p webkit.Probe) error {
			in := sample()
			in.Captures[1].WAV = in.Captures[1].WAV[:25]
			return p.Call("POST", endpoint, in, nil, 422)
		},
		// 两路激励同速漂移、一起跨过显示频格：跟踪须保持身份，读数全程有效。
		"track": func(p webkit.Probe) error {
			in := excitationInput(16000, 512, 0.512, turntable(),
				[]toneSpec{
					{start: 500, drift: 200, amp: 0.22, shape: cardioid(0.4)},
					{start: 1500, drift: 200, amp: 0.19, shape: cardioid(0.25)},
				},
				[]measure.Excitation{
					{Name: "A", StartMin: 480, StartMax: 520, MaxDrift: 400, Target: 500, Tolerance: 150},
					{Name: "B", StartMin: 1480, StartMax: 1520, MaxDrift: 400, Target: 1500, Tolerance: 150},
				})
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			if len(r.Bands) != 2 || r.Bands[0].Name != "A" || r.Bands[1].Name != "B" {
				return fmt.Errorf("极图未沿用激励名称")
			}
			frontBack := []float64{13.9794, 6.0206}
			actual := []float64{551.2, 1551.2}
			for i, b := range r.Bands {
				if b.FrontBack == nil || math.Abs(*b.FrontBack-frontBack[i]) > 0.1 {
					return fmt.Errorf("激励 %s 一起跳频格后身份错乱", b.Name)
				}
				if math.Abs(b.Actual-actual[i]) > 3 {
					return fmt.Errorf("激励 %s 实际频率 %.1f 偏离轨迹", b.Name, b.Actual)
				}
				for _, pt := range b.Points {
					if pt.Status != "measured" || pt.Coherence < 0.99 || pt.Windows != 31 || len(pt.Review) != 0 {
						return fmt.Errorf("激励 %s 在 %g° 未全程稳定跟踪", b.Name, pt.Angle)
					}
				}
			}
			return nil
		},
		// 一路激励中段停发再接回：停发段剔除并留回查，接回后身份不变。
		"resume": func(p webkit.Probe) error {
			in := excitationInput(16000, 512, 0.512, turntable(),
				[]toneSpec{
					{start: 500, amp: 0.22, shape: cardioid(0.4)},
					{start: 1500, drift: 100, amp: 0.19, pauses: [][2]float64{{0.256, 0.352}}, shape: cardioid(0.25)},
				},
				[]measure.Excitation{
					{Name: "A", StartMin: 480, StartMax: 520, MaxDrift: 300, Target: 500, Tolerance: 100},
					{Name: "B", StartMin: 1480, StartMax: 1520, MaxDrift: 300, Target: 1500, Tolerance: 100},
				})
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			for _, pt := range r.Bands[0].Points {
				if pt.Status != "measured" || pt.Windows != 31 || len(pt.Review) != 0 {
					return fmt.Errorf("在测激励受停发牵连")
				}
			}
			for _, pt := range r.Bands[1].Points {
				if pt.Status != "measured" || pt.Coherence < 0.99 || pt.Windows != 26 {
					return fmt.Errorf("中断重现后停发段未被剔除")
				}
				if !hasSegment(pt.Review, "paused", 0.256, 0.352) {
					return fmt.Errorf("停发段未留存回查")
				}
			}
			if r.Bands[1].FrontBack == nil || math.Abs(*r.Bands[1].FrontBack-6.0206) > 0.1 {
				return fmt.Errorf("中断重现后激励身份错乱")
			}
			return nil
		},
		// B 停发期间残留 0.001，弱于 A 漂到 B 频格附近的旁瓣：旁瓣不得被误认成 B 接回。
		"sidelobe": func(p webkit.Probe) error {
			in := excitationInput(16000, 512, 0.512, turntable(),
				[]toneSpec{
					{start: 1596.875, drift: 25, amp: 0.4, shape: cardioid(0.4)},
					{start: 1500, amp: 0.19, pauseAmp: 0.001, pauses: [][2]float64{{0.256, 0.384}}, shape: cardioid(0.25)},
				},
				[]measure.Excitation{
					{Name: "A", StartMin: 1580, StartMax: 1610, MaxDrift: 300, Target: 1597, Tolerance: 100},
					{Name: "B", StartMin: 1480, StartMax: 1520, MaxDrift: 300, Target: 1500, Tolerance: 100},
				})
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			for _, pt := range r.Bands[0].Points {
				if pt.Status != "measured" || pt.Windows != 31 {
					return fmt.Errorf("在测激励受停发牵连")
				}
			}
			for _, pt := range r.Bands[1].Points {
				if pt.Status != "measured" || pt.Coherence < 0.98 || pt.Windows != 24 {
					return fmt.Errorf("参考旁瓣被误认成停发激励")
				}
				if !hasSegment(pt.Review, "paused", 0.256, 0.384) {
					return fmt.Errorf("停发段未留存回查")
				}
			}
			if r.Bands[1].FrontBack == nil || math.Abs(*r.Bands[1].FrontBack-6.0206) > 0.1 {
				return fmt.Errorf("停发激励受旁瓣污染")
			}
			return nil
		},
		// 双路同时停发后一音以两种身份都可能接回：有排除证据时恢复归属；
		// 录音结束仍多解的段不报告对应激励测值。
		"ambiguity": func(p webkit.Probe) error {
			excitations := []measure.Excitation{
				{Name: "A", StartMin: 950, StartMax: 1050, MaxDrift: 6000, Target: 1000, Tolerance: 500},
				{Name: "B", StartMin: 1950, StartMax: 2050, MaxDrift: 6000, Target: 2000, Tolerance: 500},
			}
			resolved := excitationInput(16000, 512, 0.512, turntable(),
				[]toneSpec{
					{start: 1000, amp: 0.22, pauses: [][2]float64{{0.256, 0.352}}, hops: []freqHop{{0.352, 1400}}, shape: cardioid(0.4)},
					{start: 2000, amp: 0.19, pauses: [][2]float64{{0.256, 0.448}}, hops: []freqHop{{0.448, 2400}}, shape: cardioid(0.25)},
				}, excitations)
			var r1 measure.Report
			if e := p.Call("POST", endpoint, resolved, &r1, 200); e != nil {
				return e
			}
			windows := []int{26, 20}
			paused := [][2]float64{{0.256, 0.352}, {0.256, 0.448}}
			frontBack := []float64{13.9794, 6.0206}
			for i, b := range r1.Bands {
				if b.FrontBack == nil || math.Abs(*b.FrontBack-frontBack[i]) > 0.1 {
					return fmt.Errorf("激励 %s 接回后身份错乱", b.Name)
				}
				for _, pt := range b.Points {
					if pt.Status != "measured" || pt.Coherence < 0.98 || pt.Windows != windows[i] {
						return fmt.Errorf("激励 %s 接回证据未恢复归属", b.Name)
					}
					if !hasSegment(pt.Review, "paused", paused[i][0], paused[i][1]) || hasSegment(pt.Review, "ambiguous", 0, 1) {
						return fmt.Errorf("激励 %s 回查段与停发事实不符", b.Name)
					}
				}
			}
			unresolved := excitationInput(16000, 512, 0.512, turntable(),
				[]toneSpec{
					{start: 1000, amp: 0.22, pauses: [][2]float64{{0.256, 0.352}}, hops: []freqHop{{0.352, 1400}}, shape: cardioid(0.4)},
					{start: 2000, amp: 0.19, pauses: [][2]float64{{0.256, 1}}, shape: cardioid(0.25)},
				}, excitations)
			var r2 measure.Report
			if e := p.Call("POST", endpoint, unresolved, &r2, 200); e != nil {
				return e
			}
			for _, b := range r2.Bands {
				for _, pt := range b.Points {
					if pt.Status != "measured" || pt.Coherence < 0.99 || pt.Windows != 16 {
						return fmt.Errorf("激励 %s 多解段被计入测值", b.Name)
					}
					if !hasSegment(pt.Review, "ambiguous", 0.336, 0.512) {
						return fmt.Errorf("激励 %s 多解段未留存回查", b.Name)
					}
				}
			}
			return nil
		},
		// 激励漂移超出工单目标容差：容差内的窗计入极图，偏离段留回查。
		"deviation": func(p webkit.Probe) error {
			in := excitationInput(16000, 512, 0.512, turntable(),
				[]toneSpec{
					{start: 500, drift: 400, amp: 0.22, shape: cardioid(0.4)},
					{start: 1500, amp: 0.19, shape: cardioid(0.25)},
				},
				[]measure.Excitation{
					{Name: "A", StartMin: 480, StartMax: 520, MaxDrift: 500, Target: 500, Tolerance: 54},
					{Name: "B", StartMin: 1480, StartMax: 1520, MaxDrift: 500, Target: 1500, Tolerance: 100},
				})
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			a := r.Bands[0]
			if math.Abs(a.Actual-522.32) > 0.5 {
				return fmt.Errorf("偏离段混入实际频率")
			}
			if a.FrontBack == nil || math.Abs(*a.FrontBack-13.9794) > 0.1 {
				return fmt.Errorf("容差内读数失真")
			}
			for _, pt := range a.Points {
				if pt.Status != "measured" || pt.Coherence < 0.99 || pt.Windows != 7 {
					return fmt.Errorf("偏离目标容差的段未被剔除")
				}
				if !hasSegment(pt.Review, "deviation", 0.112, 0.512) {
					return fmt.Errorf("偏离段未留存回查")
				}
			}
			for _, pt := range r.Bands[1].Points {
				if pt.Status != "measured" || pt.Windows != 31 || len(pt.Review) != 0 {
					return fmt.Errorf("容差内激励受偏离牵连")
				}
			}
			return nil
		},
	}
}
