package product

import (
	"fmt"
	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
	"math"
)

// at returns the reading for one angle of one band.
func at(r measure.Report, band int, angle float64) measure.Reading {
	for _, point := range r.Bands[band].Points {
		if point.Angle == angle {
			return point
		}
	}
	return measure.Reading{}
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
		"takes": func(p webkit.Probe) error {
			var in measure.Input
			var r measure.Report
			if e := p.Call("GET", endpoint+"/sample", nil, &in, 200); e != nil {
				return e
			}
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			// The clipped take at 0° loses its polluted windows but keeps the
			// unpolluted ones; the clean take joins it.
			row := at(r, 1, 0)
			if row.Status != "measured" || len(row.Takes) != 2 {
				return fmt.Errorf("0° 未联合出结果：%s", row.Status)
			}
			var clean, clipped *measure.Take
			for i := range row.Takes {
				switch row.Takes[i].Clips > 0 {
				case true:
					clipped = &row.Takes[i]
				default:
					clean = &row.Takes[i]
				}
			}
			if clean == nil || clipped == nil {
				return fmt.Errorf("0° 测次缺失")
			}
			if clipped.Windows == 0 || len(clipped.Dropped) == 0 || !clipped.Accepted {
				return fmt.Errorf("削顶测次未保留可用窗：窗 %d 弃 %d", clipped.Windows, len(clipped.Dropped))
			}
			if !clean.Accepted || clipped.RawPhase == nil || clipped.Phase == nil {
				return fmt.Errorf("测次复查数据不完整")
			}
			if row.Windows != clean.Windows+clipped.Windows {
				return fmt.Errorf("合成窗数未覆盖两条互补有效窗：%d ≠ %d+%d", row.Windows, clean.Windows, clipped.Windows)
			}
			if clipped.GainDB == nil || *clipped.GainDB < -0.05 || *clipped.GainDB > 0.05 {
				return fmt.Errorf("削顶测次原始估计偏离轴向：%v", *clipped.GainDB)
			}
			return nil
		},
		"timing": func(p webkit.Probe) error {
			var in measure.Input
			var r measure.Report
			if e := p.Call("GET", endpoint+"/sample", nil, &in, 200); e != nil {
				return e
			}
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			row := at(r, 1, 270)
			if row.Status != "measured" || len(row.Takes) != 2 {
				return fmt.Errorf("270° 未合成：%s", row.Status)
			}
			var delayed *measure.Take
			for i := range row.Takes {
				if row.Takes[i].DelayMS != 0 {
					delayed = &row.Takes[i]
				}
			}
			if delayed == nil {
				return fmt.Errorf("缺固定延迟测次")
			}
			if delayed.RawPhase == nil || delayed.Phase == nil {
				return fmt.Errorf("延迟测次缺相位")
			}
			// The declared delay rotates 1 kHz by 45°, so the raw and common
			// timing phases differ by that much, yet both takes still combine.
			shift := math.Abs(*delayed.RawPhase - *delayed.Phase)
			if math.Abs(shift-45) > .05 {
				return fmt.Errorf("固定延迟未换算到共同时序：偏移 %.3f", shift)
			}
			if !delayed.Accepted {
				return fmt.Errorf("延迟测次未参与合成")
			}
			if row.Phase != nil && math.Abs(*row.Phase) > .05 {
				return fmt.Errorf("共同时序相位不等于零度参考：%.3f", *row.Phase)
			}
			return nil
		},
		"conflict": func(p webkit.Probe) error {
			var in measure.Input
			var r measure.Report
			if e := p.Call("GET", endpoint+"/sample", nil, &in, 200); e != nil {
				return e
			}
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			row := at(r, 1, 180)
			if row.Status != "conflict" || len(row.Takes) != 2 {
				return fmt.Errorf("180° 未保留冲突：%s", row.Status)
			}
			// Both rear takes are equally trustworthy yet disagree, so the
			// beam and the front-to-back reading must not be filled across it.
			if r.Bands[1].FrontBack != nil || r.Bands[1].Width.Total != nil || r.Bands[1].Width.Right != nil {
				return fmt.Errorf("冲突被跨过补值")
			}
			// The neighbouring bands are unaffected.
			if r.Bands[0].FrontBack == nil || r.Bands[2].FrontBack == nil {
				return fmt.Errorf("健康频带的前后比被牵连")
			}
			return nil
		},
	}
}
