package product

import (
	"fmt"
	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
	"math"
)

const (
	timingRate       = 16000
	timingSamples    = 1536
	timingPhaseTol   = 10.0
	timingDelayTol   = 0.0002
	timingMaxGap     = 60.0
	timingMarkerPass = 0.002
	timingMarkerWide = 0.005
)

var timingFreqs = []float64{500, 1000, 2000}

// timingCapture 合成一段参考通道带已知授时延迟的双声道录音。
// 参考通道各校核频率相对发射标记统一滞后 delay 秒；拾音通道与参考相同，
// 授时验收只依赖参考通道，故不模拟转向引起的拾音相位变化。
func timingCapture(angle float64, delay float64) measure.Capture {
	mic := make([]float64, timingSamples)
	ref := make([]float64, timingSamples)
	amplitudes := map[float64]float64{500: 0.22, 1000: 0.19, 2000: 0.18}
	for i := range ref {
		t := float64(i) / timingRate
		for _, f := range timingFreqs {
			ref[i] += amplitudes[f] * math.Sin(2*math.Pi*f*(t-delay))
		}
		mic[i] = ref[i]
	}
	return measure.Capture{Angle: angle, WAV: measure.EncodeWAV(timingRate, mic, ref)}
}

// timingInput 构建整圈 8 站、相邻延迟差 0.125ms 的授时验收样例。
// 最大延迟 0.875ms 在 2000Hz 上对应相位变化 630°，单频跨正负边界绕相近两圈，
// 多频联合仍应给出唯一时间差。
func timingInput(markerWindow float64) measure.Input {
	in := measure.Input{
		FFT: 512, Frequencies: timingFreqs, MinimumCoherence: 0.85, MaxGap: 55,
		Timing: &measure.TimingSpec{
			PhaseToleranceDeg: timingPhaseTol,
			DelayToleranceSec: timingDelayTol,
			MaxGapDeg:         timingMaxGap,
			MarkerWindowSec:   markerWindow,
		},
	}
	for k := 0; k < 8; k++ {
		angle := float64(k * 45)
		delay := float64(k) * 0.000125
		in.Captures = append(in.Captures, timingCapture(angle, delay))
	}
	in.Timing.Closing = ptrCapture(timingCapture(0, 0))
	return in
}

func ptrCapture(c measure.Capture) *measure.Capture { return &c }

func findTimingStation(r measure.TimingReport, angle float64) *measure.TimingStation {
	for i := range r.Stations {
		if r.Stations[i].Angle == angle {
			return &r.Stations[i]
		}
	}
	return nil
}

func hasConflict(r measure.TimingReport, kind string) (measure.TimingConflict, bool) {
	for _, c := range r.Conflicts {
		if c.Kind == kind {
			return c, true
		}
	}
	return measure.TimingConflict{}, false
}

func timingChecks() map[string]webkit.Check {
	return map[string]webkit.Check{
		// 跨正负相位边界：单频绕相一圈以上，多频仍收敛到同一组时间差，
		// 回到 0° 的收尾录音与开头一致，整圈通过。
		"timing_pass": func(p webkit.Probe) error {
			var r measure.Report
			if e := p.Call("POST", endpoint, timingInput(timingMarkerPass), &r, 200); e != nil {
				return e
			}
			if r.Timing == nil {
				return fmt.Errorf("缺少授时验收结果")
			}
			t := *r.Timing
			if t.Verdict != "pass" {
				return fmt.Errorf("整圈应通过，实际结论 %q，冲突 %v", t.Verdict, t.Conflicts)
			}
			for k := 0; k < 8; k++ {
				station := findTimingStation(t, float64(k*45))
				if station == nil || station.Status != "measured" || station.DelaySec == nil {
					return fmt.Errorf("%d° 站应给出唯一授时解", k*45)
				}
				want := float64(k) * 0.000125
				if math.Abs(*station.DelaySec-want) > 2e-5 {
					return fmt.Errorf("%d° 站延迟 %v 偏离预期 %v", k*45, *station.DelaySec, want)
				}
				if len(station.Frequencies) != len(timingFreqs) {
					return fmt.Errorf("%d° 站未用全部校核频率定解", k*45)
				}
			}
			if t.Closing == nil || t.Closing.Status != "consistent" {
				return fmt.Errorf("零度首末同位核对未通过")
			}
			if len(t.Gaps) != 0 || len(t.Conflicts) != 0 {
				return fmt.Errorf("通过样例不应出现缺口或冲突")
			}
			return nil
		},
		// 末站错误标记：收尾录音的起始标记偏移，应判零度首末同位冲突，
		// 并指出冲突位于 0° 及涉及的校核频率，而不是把各站判成设备错时。
		"timing_closing_marker": func(p webkit.Probe) error {
			in := timingInput(timingMarkerPass)
			in.Timing.Closing = ptrCapture(timingCapture(0, 0.0003))
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Timing == nil || r.Timing.Verdict != "conflict" {
				return fmt.Errorf("收尾标记错误应判冲突")
			}
			conflict, ok := hasConflict(*r.Timing, "zero_endpoint")
			if !ok {
				return fmt.Errorf("缺少零度首末同位冲突")
			}
			if len(conflict.Stations) != 1 || conflict.Stations[0] != 0 {
				return fmt.Errorf("冲突应定位到 0° 首站")
			}
			if len(conflict.Frequencies) != len(timingFreqs) {
				return fmt.Errorf("冲突应列出全部校核频率")
			}
			if r.Timing.Closing == nil || r.Timing.Closing.Status != "conflict" {
				return fmt.Errorf("收尾核对状态应为 conflict")
			}
			return nil
		},
		// 删除关键侧站：180° 缺站造成 90° 断档，超过最大跨角 60°，
		// 断档另一侧各站给未覆盖/断开，不能诊断成设备错时。
		"timing_gap": func(p webkit.Probe) error {
			in := timingInput(timingMarkerPass)
			in.Captures = append(in.Captures[:4], in.Captures[5:]...)
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Timing == nil || r.Timing.Verdict != "uncovered" {
				return fmt.Errorf("缺站超跨角应判未覆盖")
			}
			if len(r.Timing.Gaps) == 0 {
				return fmt.Errorf("应记录未覆盖角段")
			}
			gap := r.Timing.Gaps[0]
			if gap.FromAngle != 135 || gap.ToAngle != 225 || gap.Span != 90 {
				return fmt.Errorf("缺口定位错误：%+v", gap)
			}
			for _, angle := range []float64{225, 270, 315} {
				station := findTimingStation(*r.Timing, angle)
				if station == nil || station.Status != "disconnected" {
					return fmt.Errorf("%g° 站应标记为与首站断开而非设备错时", angle)
				}
			}
			for _, conflict := range r.Timing.Conflicts {
				if conflict.Kind == "adjacent" {
					return fmt.Errorf("未覆盖段不应被诊断成相邻站错时")
				}
			}
			return nil
		},
		// 起始标记窗口过宽时，整周模糊度产生多组可行解释，
		// 解释间时间差超过工单容差的站标多解。
		"timing_multi_solution": func(p webkit.Probe) error {
			var r measure.Report
			if e := p.Call("POST", endpoint, timingInput(timingMarkerWide), &r, 200); e != nil {
				return e
			}
			if r.Timing == nil || r.Timing.Verdict != "multi_solution" {
				return fmt.Errorf("宽标记窗口下应判多解")
			}
			count := 0
			for _, station := range r.Timing.Stations {
				if station.Status != "multi_solution" {
					continue
				}
				count++
				if len(station.Alternatives) < 2 {
					return fmt.Errorf("%g° 站缺少多解候选", station.Angle)
				}
				if station.SpreadSec <= timingDelayTol {
					return fmt.Errorf("%g° 站候选时间差未超过容差", station.Angle)
				}
			}
			if count == 0 {
				return fmt.Errorf("至少应有一个多解站")
			}
			return nil
		},
		// 侧站标记错误使其延迟偏离相邻站，应定位为相邻站冲突并给出相关站与频率。
		"timing_adjacent": func(p webkit.Probe) error {
			in := timingInput(timingMarkerPass)
			in.Captures[2] = timingCapture(90, 0.0009)
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Timing == nil || r.Timing.Verdict != "conflict" {
				return fmt.Errorf("侧站错时应判冲突")
			}
			conflict, ok := hasConflict(*r.Timing, "adjacent")
			if !ok {
				return fmt.Errorf("缺少相邻站冲突")
			}
			if len(conflict.Stations) != 2 || conflict.Stations[0] != 45 || conflict.Stations[1] != 90 {
				return fmt.Errorf("相邻站冲突定位错误：%v", conflict.Stations)
			}
			if len(conflict.Frequencies) != len(timingFreqs) {
				return fmt.Errorf("相邻站冲突应列出共有校核频率")
			}
			return nil
		},
		// 0° 首站参考通道无证据时，起始标记无法建立全圈时间基准。
		"timing_start_marker": func(p webkit.Probe) error {
			in := timingInput(timingMarkerPass)
			silent := make([]float64, timingSamples)
			in.Captures[0].WAV = measure.EncodeWAV(timingRate, silent, silent)
			var r measure.Report
			if e := p.Call("POST", endpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Timing == nil || r.Timing.Verdict != "conflict" {
				return fmt.Errorf("首站缺证据应判冲突")
			}
			conflict, ok := hasConflict(*r.Timing, "start_marker")
			if !ok {
				return fmt.Errorf("缺少起始标记冲突")
			}
			if len(conflict.Stations) != 1 || conflict.Stations[0] != 0 {
				return fmt.Errorf("起始标记冲突应定位到 0°")
			}
			if len(conflict.Frequencies) != len(timingFreqs) {
				return fmt.Errorf("起始标记冲突应列出缺证据的频率")
			}
			return nil
		},
	}
}
