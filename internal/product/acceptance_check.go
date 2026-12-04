package product

import (
	"fmt"

	"local/polar-mic/internal/envelope"
	"local/polar-mic/internal/webkit"
)

func acceptanceChecks() map[string]webkit.Check {
	call := func(p webkit.Probe, scene string) (envelope.Report, error) {
		var rep envelope.Report
		err := p.Call("POST", acceptEndpoint, acceptanceSample(scene), &rep, 200)
		return rep, err
	}
	findRegions := func(rep envelope.Report, kind string) []envelope.Region {
		var out []envelope.Region
		for _, r := range rep.Regions {
			if r.Kind == kind {
				out = append(out, r)
			}
		}
		return out
	}
	return map[string]webkit.Check{
		// 规格断点落在实测单元内部：断点两侧必须分别在各自规格三角形内
		// 分段线性插读；越界区未达门槛但与未测区边相邻，接通后可达门槛 → 待测。
		"envelope_breakpoint": func(p webkit.Probe) error {
			rep, err := call(p, "breakpoint")
			if err != nil {
				return err
			}
			if rep.Verdict != "pending" {
				return fmt.Errorf("断点样本应判待测，实际 %s（%s）", rep.Verdict, rep.Reason)
			}
			above := findRegions(rep, "above")
			un := findRegions(rep, "unmeasured")
			if len(above) != 1 || len(un) != 1 {
				return fmt.Errorf("断点样本应各有一个高出区与未测区，实际 above=%d unmeasured=%d", len(above), len(un))
			}
			if above[0].AreaReaches {
				return fmt.Errorf("已确认越界区在补测前不应单独达到门槛")
			}
			if !un[0].TouchesAbove || un[0].CombinedAbove < rep.Threshold {
				return fmt.Errorf("未测区应与高出区边相邻且接通面积达到门槛")
			}
			return nil
		},
		// 超限区跨零度：零度两侧两瓣必须靠圆周回绕合并成一个连续区，
		// 合并后面积达标 → 不合格。
		"envelope_seam": func(p webkit.Probe) error {
			rep, err := call(p, "seam")
			if err != nil {
				return err
			}
			if rep.Verdict != "fail" {
				return fmt.Errorf("跨零度样本应判不合格，实际 %s（%s）", rep.Verdict, rep.Reason)
			}
			above := findRegions(rep, "above")
			if len(above) != 1 || !above[0].CrossesZero || !above[0].AreaReaches {
				return fmt.Errorf("应恰好存在一个跨零度且达门槛的高出区，实际 %d 个", len(above))
			}
			return nil
		},
		// 左高右低仅在角点接触：高出区与低过区不同侧、不共边，
		// 4-邻接下不得合并；全覆盖无未测区，两域各自不达标 → 合格。
		"envelope_corner": func(p webkit.Probe) error {
			rep, err := call(p, "corner")
			if err != nil {
				return err
			}
			if rep.Verdict != "pass" {
				return fmt.Errorf("仅角点接触样本应判合格，实际 %s（%s）", rep.Verdict, rep.Reason)
			}
			above := findRegions(rep, "above")
			below := findRegions(rep, "below")
			un := findRegions(rep, "unmeasured")
			if len(above) != 1 || len(below) != 1 || len(un) != 0 {
				return fmt.Errorf("应各有一个高出区与低过区且无未测区，实际 above=%d below=%d unmeasured=%d",
					len(above), len(below), len(un))
			}
			if above[0].AreaReaches || below[0].AreaReaches {
				return fmt.Errorf("仅点相触的两个区域被错误合并后凑够了门槛")
			}
			return nil
		},
		// 低过下界：独立成片且面积达门槛 → 不合格，且不与高出通道混淆。
		"envelope_below": func(p webkit.Probe) error {
			rep, err := call(p, "below")
			if err != nil {
				return err
			}
			if rep.Verdict != "fail" {
				return fmt.Errorf("低过下界样本应判不合格，实际 %s（%s）", rep.Verdict, rep.Reason)
			}
			below := findRegions(rep, "below")
			if len(below) != 1 || !below[0].AreaReaches {
				return fmt.Errorf("应恰好存在一个达门槛的低过下界区，实际 %d 个", len(below))
			}
			if len(findRegions(rep, "above")) != 0 {
				return fmt.Errorf("低过下界样本不应出现高出上界区")
			}
			return nil
		},
		// 干净样本：全覆盖且全部在界内 → 合格。
		"envelope_clean": func(p webkit.Probe) error {
			rep, err := call(p, "clean")
			if err != nil {
				return err
			}
			if rep.Verdict != "pass" || len(rep.Regions) != 0 {
				return fmt.Errorf("干净样本应无任何越界/未测区并判合格，实际 %s", rep.Verdict)
			}
			if rep.Coverage.UnmeasuredArea != 0 {
				return fmt.Errorf("干净样本未测面积应为 0")
			}
			return nil
		},
		// 失败分支：非法输入返回 422。
		"envelope_format": func(p webkit.Probe) error {
			in := acceptanceSample("clean")
			in.Spec.UpperDB = in.Spec.UpperDB[:1]
			return p.Call("POST", acceptEndpoint, in, nil, 422)
		},
	}
}
