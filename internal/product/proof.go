package product

import (
	"fmt"
	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
	"math"
)

func checks() map[string]webkit.Check {
	return map[string]webkit.Check{
		"sweep": func(p webkit.Probe) error { return sweepCheck(p) },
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
	}
}
