package product

import (
	"fmt"
	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
	"math"
)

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
		"accept": func(p webkit.Probe) error {
			in := acceptanceSample()
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			nb := r.Bands[0].Null
			if nb == nil {
				return fmt.Errorf("缺少窄陷验收结论")
			}
			if !nb.AxisPass {
				return fmt.Errorf("干净零轴应通过同频参考")
			}
			byAngle := map[float64]measure.NullPoint{}
			for _, pt := range nb.Points {
				byAngle[pt.Angle] = pt
			}
			expect := map[float64]string{
				0:   "measured",
				90:  "measured",
				135: "pickup_unresolved",
				180: "not_excited",
				225: "review",
				270: "measured",
			}
			for angle, status := range expect {
				pt, ok := byAngle[angle]
				if !ok || pt.Status != status {
					return fmt.Errorf("%g° 台位状态=%v，预期 %s", angle, pt.Status, status)
				}
			}
			// 拾音窄陷：只给上界，不报零或相位。
			weak := byAngle[135]
			if weak.Pickup == nil || weak.Pickup.Lower != 0 || weak.Phase != nil || weak.Transfer != nil {
				return fmt.Errorf("拾音窄陷应仅给幅度上界且无相位")
			}
			// 未激发：参考上界低于最低幅度，且不得产生测得点。
			null := byAngle[180]
			if null.Reference == nil || null.Reference.Upper >= nb.MinimumAmplitude || null.Transfer != nil {
				return fmt.Errorf("参考陷波未激发判定错误")
			}
			// 高噪证据不足：待查且无任何区间。
			high := byAngle[225]
			if high.Reference != nil || high.Pickup != nil {
				return fmt.Errorf("证据不足台位不得给出区间")
			}
			// 半功率交角只能由有证据的测得点约束，右向存在可信区间。
			if nb.HalfPowerRight == nil || nb.HalfPowerRight.Lower <= 0 || nb.HalfPowerRight.Upper <= nb.HalfPowerRight.Lower {
				return fmt.Errorf("半功率交角区间无效")
			}
			// 衰减签发：零轴可信下界成立后才存在；上界台位不出现在签发列表。
			if len(nb.Decay) == 0 {
				return fmt.Errorf("零轴通过后应给出衰减签发")
			}
			for _, d := range nb.Decay {
				if d.Angle == 135 || d.Angle == 180 || d.Angle == 225 {
					return fmt.Errorf("%g° 非测得台位不应参与衰减签发", d.Angle)
				}
			}
			// 去掉零轴可信下界：把零轴替换成参考陷波后，整圈不得签发任何相对量。
			in2 := acceptanceSample()
			for i := range in2.Captures {
				if in2.Captures[i].Angle == 0 {
					in2.Captures[i].WAV = synthAcceptanceStation(nullStation{angle: 0, refAmp: 0.0015, micAmp: 0.0012, noise: 0.004, seed: 909})
				}
			}
			var r2 measure.Report
			if e := p.Call("POST", endpoint, in2, &r2, 200); e != nil {
				return e
			}
			nb2 := r2.Bands[0].Null
			if nb2.AxisPass || len(nb2.Decay) != 0 || nb2.HalfPowerRight != nil || nb2.HalfPowerLeft != nil {
				return fmt.Errorf("零轴失去可信下界后不得签发相对衰减或交角")
			}
			return nil
		},
	}
}
