package product

import (
	"fmt"
	"math"

	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
)

// dualHalfPower 与 measure.halfPower 相同：功率减半对应 10log10(1/2) dB。
const dualHalfPower = -3.010299956639812

// dualRate / dualFrames 与内置样例一致：16 kHz、1536 帧（≥3 个分析窗）。
const dualRate = 16000
const dualFrames = 1536

// dualDB 给出双频验收资料在指定频点、方位上的被测通道增益（dB）。
//
// 500 Hz 带（F1）：
//   - Z0：跨 0° 的较弱瓣，峰 -0.5 dB，在统一线 T1=最强峰(+2)-3.01=-1.01 上的
//     目标半宽约 20°（弧约 [340°,20°]）；
//   - S1：105° 侧面宽瓣，峰 +2 dB，是本频最强可信采样 —— 最强瓣在侧面。
//
// 1000 Hz 带（F2）：
//   - Z0：跨 0° 的瓣，峰 +2 dB，是本频最强瓣 —— 与 F1 发生强弱交换；
//   - B1/B2：75°/135° 两个关于 105° 对称的分裂瓣，峰 -0.2 dB，目标弧
//     [55°,95°] / [115°,155°]，被 F1 的 105° 宽瓣 S1（目标弧 [50°,160°]）
//     等宽重叠。于是 {Z0-Z0, S1-B1} 与 {Z0-Z0, S1-B2} 两个一对一方案
//     总共同角宽完全相同，且 S1 同时面对两个局部最大重叠 —— 必须保留争议待查。
func dualDB(frequency, angle float64) float64 {
	line := 2.0 + dualHalfPower // 两带最强峰均设计为 +2 dB，故统一线同为 -1.0103 dB
	if frequency == 500 {
		return math.Max(
			dualParabola(angle, 0, -0.5, 20, line),
			dualParabola(angle, 105, 2.0, 55, line),
		)
	}
	return math.Max(
		dualParabola(angle, 0, 2.0, 25, line),
		math.Max(
			dualParabola(angle, 75, -0.2, 20, line),
			dualParabola(angle, 135, -0.2, 20, line),
		),
	)
}

// dualParabola 以 dB-角距抛物线构造瓣形：center 处为 peak，在本带统一线
// threshold 处的角距为 halfWidth（即目标半功率交点）。
func dualParabola(angle, center, peak, halfWidth, threshold float64) float64 {
	d := dualAngularDistance(angle, center)
	return peak - (peak-threshold)*math.Pow(d/halfWidth, 2)
}

// dualAngularDistance 返回两角在圆环上的最短角距，范围 [0,180]。
func dualAngularDistance(a, b float64) float64 {
	d := math.Abs(math.Mod(a-b, 360))
	if d > 180 {
		d = 360 - d
	}
	return d
}

// dualInput 构造确定性的双频验收项目：24 个等间隔 15° 方位（0° 起），
// 每条录音含 500/1000 Hz 两个同步分量，右轨为恒定幅度参考。
func dualInput() measure.Input {
	input := measure.Input{
		FFT:              512,
		Frequencies:      []float64{500, 1000},
		MinimumCoherence: 0.85,
		MaxGap:           30,
	}
	referenceAmplitude := map[float64]float64{500: 0.20, 1000: 0.18}
	for degree := 0; degree < 360; degree += 15 {
		angle := float64(degree)
		mic := make([]float64, dualFrames)
		ref := make([]float64, dualFrames)
		for i := 0; i < dualFrames; i++ {
			phase := 2 * math.Pi * float64(i) / dualRate
			for _, frequency := range input.Frequencies {
				tone := math.Sin(frequency * phase)
				refAmplitude := referenceAmplitude[frequency]
				ref[i] += refAmplitude * tone
				shape := math.Pow(10, dualDB(frequency, angle)/20)
				mic[i] += refAmplitude * shape * tone
			}
		}
		input.Captures = append(input.Captures, measure.Capture{
			Angle: angle,
			WAV:   measure.EncodeWAV(dualRate, mic, ref),
		})
	}
	return input
}

// dualSilentCapture 用同长度双声道静音替换指定方位录音（模拟参考过弱/无效录音）。
func dualSilentCapture(in *measure.Input, angle float64) {
	for i := range in.Captures {
		if in.Captures[i].Angle == angle {
			silence := make([]float64, dualFrames)
			in.Captures[i].WAV = measure.EncodeWAV(dualRate, silence, silence)
			return
		}
	}
	panic(fmt.Sprintf("dual fixture 缺少方位 %g", angle))
}

// dualRemoveCapture 删除指定方位录音。
func dualRemoveCapture(in *measure.Input, angle float64) {
	for i := range in.Captures {
		if in.Captures[i].Angle == angle {
			in.Captures = append(in.Captures[:i], in.Captures[i+1:]...)
			return
		}
	}
	panic(fmt.Sprintf("dual fixture 缺少方位 %g", angle))
}

func dualLobeAtPeak(lobes []measure.Lobe, peakAngle float64, tolerance float64) *measure.Lobe {
	for i := range lobes {
		if math.Abs(lobes[i].PeakAngle-peakAngle) <= tolerance {
			return &lobes[i]
		}
	}
	return nil
}

func dualCrossZeroLobe(lobes []measure.Lobe) *measure.Lobe {
	for i := range lobes {
		if lobes[i].CrossZero {
			return &lobes[i]
		}
	}
	return nil
}

// dualMaxPointAngle 返回频带内最强有效采样的方位与电平。
func dualMaxPoint(band measure.Band) (float64, float64, bool) {
	bestAngle, bestDB := 0.0, math.Inf(-1)
	found := false
	for _, point := range band.Points {
		if point.GainDB == nil {
			continue
		}
		if *point.GainDB > bestDB {
			bestDB = *point.GainDB
			bestAngle = point.Angle
			found = true
		}
	}
	return bestAngle, bestDB, found
}

// VerifyDualReport 断言双频验收资料的完整期望结果。
func VerifyDualReport(report measure.Report) error {
	if len(report.Bands) != 2 {
		return fmt.Errorf("双频资料应有 2 个频带，实际 %d", len(report.Bands))
	}
	low, high := report.Bands[0], report.Bands[1]
	if low.Requested != 500 || high.Requested != 1000 {
		return fmt.Errorf("频点顺序不符：%g / %g", low.Requested, high.Requested)
	}
	if len(low.Lobes) != 2 {
		return fmt.Errorf("500 Hz 应识别 2 个连通角段（跨零段已合并），实际 %d：%s",
			len(low.Lobes), dualDumpLobes(low.Lobes))
	}
	if len(high.Lobes) != 3 {
		return fmt.Errorf("1000 Hz 应识别 3 个连通角段，实际 %d：%s",
			len(high.Lobes), dualDumpLobes(high.Lobes))
	}

	// 一瓣跨零：两带的 0° 瓣都必须是单一合并段，两端均为真实交点并报宽度。
	lowZero := dualCrossZeroLobe(low.Lobes)
	highZero := dualCrossZeroLobe(high.Lobes)
	if lowZero == nil || highZero == nil {
		return fmt.Errorf("两带都应存在跨 0° 的合并瓣：low=%s high=%s",
			dualDumpLobes(low.Lobes), dualDumpLobes(high.Lobes))
	}
	if err := dualExpectZeroLobe(lowZero, 341.1, 18.9, 37.8); err != nil {
		return fmt.Errorf("500Hz 跨零瓣：%w", err)
	}
	if err := dualExpectZeroLobe(highZero, 336.1, 23.9, 47.8); err != nil {
		return fmt.Errorf("1000Hz 跨零瓣：%w", err)
	}

	// 强弱交换：500 Hz 最强可信采样在 105° 侧面宽瓣；1000 Hz 最强在 0° 跨零瓣。
	lowPeakAngle, lowPeakDB, ok := dualMaxPoint(low)
	if !ok || math.Abs(lowPeakAngle-105) > 3 || lowPeakDB < 1.8 {
		return fmt.Errorf("500Hz 最强瓣应在 105° 侧面（约 +2 dB），实际 %g° / %.3f dB", lowPeakAngle, lowPeakDB)
	}
	highPeakAngle, highPeakDB, ok := dualMaxPoint(high)
	if !ok || math.Abs(highPeakAngle-0) > 1 || highPeakDB < 1.8 {
		return fmt.Errorf("1000Hz 最强瓣应在 0° 跨零瓣（约 +2 dB），实际 %g° / %.3f dB", highPeakAngle, highPeakDB)
	}
	side := dualLobeAtPeak(low.Lobes, 105, 3)
	if side == nil || side.Width == nil || math.Abs(*side.Width-109.1) > 2 {
		return fmt.Errorf("500Hz 105° 宽侧瓣缺失或宽度异常：%s", dualDumpLobes(low.Lobes))
	}
	for _, peak := range []float64{75, 135} {
		flank := dualLobeAtPeak(high.Lobes, peak, 3)
		if flank == nil || flank.Width == nil || math.Abs(*flank.Width-37.8) > 2 {
			return fmt.Errorf("1000Hz %g° 分裂瓣缺失或宽度异常：%s", peak, dualDumpLobes(high.Lobes))
		}
	}

	// 真零轴灵敏度仍由 AxisDB 单独保留：500Hz 约 -0.5 dB，1000Hz 约 +2 dB，
	// 不被“最强采样归一化”覆盖。
	if low.AxisDB == nil || math.Abs(*low.AxisDB+0.5) > 0.1 {
		return fmt.Errorf("500Hz 真零轴灵敏度应约 -0.5 dB，实际 %v", low.AxisDB)
	}
	if high.AxisDB == nil || math.Abs(*high.AxisDB-2.0) > 0.1 {
		return fmt.Errorf("1000Hz 真零轴灵敏度应约 +2 dB，实际 %v", high.AxisDB)
	}

	// 相邻频带跟踪：2 个等总宽最优方案，S1 争用 B1/B2 → 非唯一，争议配对待查。
	if len(report.Tracking) != 1 {
		return fmt.Errorf("双频应有 1 条相邻频带跟踪结果，实际 %d", len(report.Tracking))
	}
	track := report.Tracking[0]
	if track.Unique {
		return fmt.Errorf("双频资料应构成非唯一最大方案，但跟踪结果为唯一：%s", dualDumpTrack(track))
	}
	if len(track.Schemes) != 2 {
		return fmt.Errorf("应重建出 2 个并列最优方案，实际 %d：%s", len(track.Schemes), dualDumpTrack(track))
	}
	if len(track.Pairs) != 1 || track.Pairs[0].A != 0 || track.Pairs[0].B != 0 || track.Pairs[0].Status != "confirmed" {
		return fmt.Errorf("所有最优方案共有的延续应只有 0↔0：%s", dualDumpTrack(track))
	}
	if math.Abs(track.Pairs[0].CommonWidth-37.8) > 1.5 {
		return fmt.Errorf("0↔0 共同角宽应约 37.8°，实际 %.3f", track.Pairs[0].CommonWidth)
	}
	if len(track.Disputed) != 2 {
		return fmt.Errorf("应有 2 条争议配对（S1↔B1、S1↔B2），实际 %d：%s", len(track.Disputed), dualDumpTrack(track))
	}
	disputedB := map[int]float64{}
	for _, pair := range track.Disputed {
		if pair.A != 1 || pair.Status != "pending" {
			return fmt.Errorf("争议配对应均为 A 的 1 号侧瓣：%s", dualDumpTrack(track))
		}
		if math.Abs(pair.CommonWidth-37.8) > 1.5 {
			return fmt.Errorf("争议配对共同角宽应约 37.8°，实际 %.3f", pair.CommonWidth)
		}
		disputedB[pair.B] = pair.CommonWidth
	}
	if _, ok := disputedB[1]; !ok {
		return fmt.Errorf("缺少 S1↔B1 争议配对：%s", dualDumpTrack(track))
	}
	if _, ok := disputedB[2]; !ok {
		return fmt.Errorf("缺少 S1↔B2 争议配对：%s", dualDumpTrack(track))
	}
	if math.Abs(disputedB[1]-disputedB[2]) > 1e-6 {
		return fmt.Errorf("两条争议重叠应镜像等宽：%.9f 与 %.9f", disputedB[1], disputedB[2])
	}
	if math.Abs(track.Schemes[0].Total-track.Schemes[1].Total) > 1e-6 {
		return fmt.Errorf("两个最优方案总分应相等：%.9f / %.9f", track.Schemes[0].Total, track.Schemes[1].Total)
	}
	return nil
}

func dualExpectZeroLobe(lobe *measure.Lobe, startAngle, endAngle, width float64) error {
	if lobe.Width == nil {
		return fmt.Errorf("跨零瓣两端应均为真实交点并报告宽度：%s", dualDumpLobe(lobe))
	}
	if lobe.Start.Angle == nil || lobe.End.Angle == nil {
		return fmt.Errorf("跨零瓣端点交点缺失：start=%+v end=%+v", lobe.Start, lobe.End)
	}
	if math.Abs(*lobe.Start.Angle-startAngle) > 3 || math.Abs(*lobe.End.Angle-endAngle) > 3 {
		return fmt.Errorf("交点角偏离设计：start=%.2f(期望~%.1f) end=%.2f(期望~%.1f) width=%.2f",
			*lobe.Start.Angle, startAngle, *lobe.End.Angle, endAngle, *lobe.Width)
	}
	if math.Abs(*lobe.Width-width) > 2 {
		return fmt.Errorf("宽度偏离设计：%.2f（期望~%.1f）", *lobe.Width, width)
	}
	return nil
}

func dualDumpLobes(lobes []measure.Lobe) string {
	out := ""
	for _, l := range lobes {
		w := "nil"
		if l.Width != nil {
			w = fmt.Sprintf("%.2f", *l.Width)
		}
		sa, ea := "nil", "nil"
		if l.Start.Angle != nil {
			sa = fmt.Sprintf("%.2f", *l.Start.Angle)
		} else {
			sa = "unconfirmed:" + l.Start.Reason
		}
		if l.End.Angle != nil {
			ea = fmt.Sprintf("%.2f", *l.End.Angle)
		} else {
			ea = "unconfirmed:" + l.End.Reason
		}
		out += fmt.Sprintf("[id=%d peak=%.0f°/%.2fdB cross=%v start=%s end=%s width=%s] ",
			l.ID, l.PeakAngle, l.PeakDB, l.CrossZero, sa, ea, w)
	}
	return out
}

func dualDumpTrack(track measure.Track) string {
	out := fmt.Sprintf("unique=%v best=%.3f pairs=%v disputed=%v schemes=%d",
		track.Unique, track.BestTotal, dualDumpPairs(track.Pairs), dualDumpPairs(track.Disputed), len(track.Schemes))
	for i, scheme := range track.Schemes {
		out += fmt.Sprintf(" | scheme%d(total=%.3f)=%s", i, scheme.Total, dualDumpPairs(scheme.Pairs))
	}
	return out
}

func dualDumpPairs(pairs []measure.LobePair) string {
	if len(pairs) == 0 {
		return "[]"
	}
	out := "["
	for _, p := range pairs {
		out += fmt.Sprintf("%d-%d(%.2f,%s) ", p.A, p.B, p.CommonWidth, p.Status)
	}
	return out + "]"
}

// lobesCheck 通过生产 HTTP 入口验收双叶跨零、强弱交换与争议配对，
// 并追加两个证据门限变异分支。
func lobesCheck(probe webkit.Probe) error {
	var report measure.Report
	if err := probe.Call("POST", endpoint, dualInput(), &report, 200); err != nil {
		return err
	}
	if err := VerifyDualReport(report); err != nil {
		return err
	}

	// 变异一：330° 录音静音（无效录音）→ 500Hz 跨零瓣进入端无真实交点，
	// 保留未证实端（invalid），整段宽度不再报告；段本身仍跨零合并。
	invalid := dualInput()
	dualSilentCapture(&invalid, 330)
	var invalidReport measure.Report
	if err := probe.Call("POST", endpoint, invalid, &invalidReport, 200); err != nil {
		return err
	}
	lowInvalid := invalidReport.Bands[0]
	zeroInvalid := dualCrossZeroLobe(lowInvalid.Lobes)
	if zeroInvalid == nil {
		return fmt.Errorf("无效录音变异后跨零段仍应保留：%s", dualDumpLobes(lowInvalid.Lobes))
	}
	if zeroInvalid.Start.Confirmed || zeroInvalid.Start.Reason != "invalid" ||
		zeroInvalid.Start.Angle != nil || zeroInvalid.Start.EvidenceAngle == nil ||
		math.Abs(*zeroInvalid.Start.EvidenceAngle-345) > 0.01 {
		return fmt.Errorf("无效录音端应保留 invalid 未证实端并指向 345° 证据：%s", dualDumpLobe(zeroInvalid))
	}
	if !zeroInvalid.End.Confirmed || zeroInvalid.Width != nil {
		return fmt.Errorf("仅一端未证实时不应报告整段宽度：%s", dualDumpLobe(zeroInvalid))
	}

	// 变异二：删除 30° 方位并把角距门限收紧到 20° → 15°→45° 跨度 30° 超限，
	// 跨零瓣离开端保留 gap 未证实端。
	gapped := dualInput()
	gapped.MaxGap = 20
	dualRemoveCapture(&gapped, 30)
	var gapReport measure.Report
	if err := probe.Call("POST", endpoint, gapped, &gapReport, 200); err != nil {
		return err
	}
	zeroGap := dualCrossZeroLobe(gapReport.Bands[0].Lobes)
	if zeroGap == nil {
		return fmt.Errorf("角距超限变异后跨零段仍应保留：%s", dualDumpLobes(gapReport.Bands[0].Lobes))
	}
	if zeroGap.End.Confirmed || zeroGap.End.Reason != "gap" ||
		zeroGap.End.Angle != nil || zeroGap.End.EvidenceAngle == nil ||
		math.Abs(*zeroGap.End.EvidenceAngle-15) > 0.01 {
		return fmt.Errorf("角距超限端应保留 gap 未证实端并指向 15° 证据：%s", dualDumpLobe(zeroGap))
	}
	if !zeroGap.Start.Confirmed || zeroGap.Width != nil {
		return fmt.Errorf("角距超限变异后不应报告跨零段宽度：%s", dualDumpLobe(zeroGap))
	}
	return nil
}

func dualDumpLobe(lobe *measure.Lobe) string {
	return dualDumpLobes([]measure.Lobe{*lobe})
}
