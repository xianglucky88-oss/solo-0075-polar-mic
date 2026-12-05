package product

import (
	"fmt"

	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
)

// Additional failure-branch checks for the joint reconciliation.  Each
// rebuilds the fixture with a specific defect and asks the production route
// for the verdict.

func extraReconcileChecks() map[string]webkit.Check {
	return map[string]webkit.Check{
		"flip": func(p webkit.Probe) error {
			in := reconcileSample()
			levels := map[int]levelFunc{500: pattern(500), 1000: pattern(1000), 2000: pattern(2000)}
			in.Vertical = buildMount("V1", "vertical", 180, -1, fullCircle(45), -1.5, 0.6, levels)
			in.Vertical.MinAngle, in.Vertical.MaxAngle = -4, 4
			in.Vertical.MinGain, in.Vertical.MaxGain = -0.5, 0.5
			var r measure.ReconcileReport
			if e := p.Call("POST", reconcileEndpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Status != "proven" {
				return fmt.Errorf("竖面装反后应仍可复核，得到 %s", r.Status)
			}
			return nil
		},
		"share": func(p webkit.Probe) error {
			joint := shareConflict()
			// Each single frequency on its own must be alignable; the two
			// must not be alignable together.
			for _, frequency := range joint.Frequencies {
				single := joint
				single.Frequencies = []float64{frequency}
				single.Tolerances = joint.Tolerances[:1]
				var one measure.ReconcileReport
				if e := p.Call("POST", reconcileEndpoint, single, &one, 200); e != nil {
					return e
				}
				if one.Status == "conflict" {
					return fmt.Errorf("%g Hz 单独也无法对齐，不符合共用修正冲突前提", frequency)
				}
			}
			var r measure.ReconcileReport
			if e := p.Call("POST", reconcileEndpoint, joint, &r, 200); e != nil {
				return e
			}
			if r.Status != "conflict" || len(r.Conflicts) == 0 {
				return fmt.Errorf("两频分别对齐但不能共用修正时应报冲突，得到 %s", r.Status)
			}
			for _, c := range r.Conflicts {
				if c.Ray == "" || c.Detail == "" || c.Frequency == 0 {
					return fmt.Errorf("冲突未指出射线或频带：%+v", c)
				}
			}
			return nil
		},
		"undetermined": func(p webkit.Probe) error {
			in := reconcileSample()
			in.Horizontal.MinAngle, in.Horizontal.MaxAngle = -10, 10
			in.Vertical.MinAngle, in.Vertical.MaxAngle = -10, 10
			in.CoverageLimit = 5
			var r measure.ReconcileReport
			if e := p.Call("POST", reconcileEndpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Status != "undetermined" {
				return fmt.Errorf("宽修正范围下应标未定，得到 %s", r.Status)
			}
			for _, b := range r.Bands {
				if b.Status != "undetermined" || b.Reason == "" || b.Coverage != nil {
					return fmt.Errorf("%g Hz 未定状态或覆盖处理不当", b.Frequency)
				}
			}
			return nil
		},
		"backgap": func(p webkit.Probe) error {
			var r measure.ReconcileReport
			if e := p.Call("POST", reconcileEndpoint, backGap(), &r, 200); e != nil {
				return e
			}
			for _, b := range r.Bands {
				if b.Status != "proven" && b.Status != "insufficient" {
					return fmt.Errorf("背轴缺环不应否决正轴：%s", b.Reason)
				}
				if b.Back.Vertical.Covered || !b.Back.Vertical.Missing {
					return fmt.Errorf("%g Hz 背轴缺环未被标缺证", b.Frequency)
				}
			}
			return nil
		},
	}
}
