package measure

import (
	"math"
	"testing"
)

// readingsByAngle 用 angle->dB 回调构造 0° 起、每 15° 一个的有序读数；
// 回调返回 ok=false 表示该方位录音无效（无 GainDB）。
func readingsByAngle(level func(angle float64) (float64, bool), maxGap float64) []Reading {
	points := make([]Reading, 0, 24)
	for degree := 0; degree < 360; degree += 15 {
		angle := float64(degree)
		point := Reading{Angle: angle, Status: "measured"}
		if db, ok := level(angle); ok {
			db := db
			point.GainDB = &db
		} else {
			point.Status = "reference_silent"
		}
		points = append(points, point)
	}
	return points
}

func symmetricZeroLobeDB(angle float64) (float64, bool) {
	switch angle {
	case 0:
		return 0, true
	case 15, 345:
		return -1, true
	case 30, 330:
		return -6, true
	default:
		return -20, true
	}
}

func approx(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestSegmentLobesMergesAcrossZero(t *testing.T) {
	points := readingsByAngle(symmetricZeroLobeDB, 30)
	lobes := segmentLobes(points, 30)
	if len(lobes) != 1 {
		t.Fatalf("跨零同段应合并为 1 个瓣，实际 %d：%+v", len(lobes), lobes)
	}
	lobe := lobes[0]
	if !lobe.CrossZero {
		t.Fatalf("应识别为跨 0° 瓣")
	}
	if lobe.PeakAngle != 0 || lobe.PeakDB != 0 {
		t.Fatalf("峰值应在 0°/0 dB，实际 %g/%v", lobe.PeakAngle, lobe.PeakDB)
	}
	wantSamples := []float64{345, 0, 15}
	if len(lobe.SampleAngles) != len(wantSamples) {
		t.Fatalf("跨零段采样序列应为 %v，实际 %v", wantSamples, lobe.SampleAngles)
	}
	for i := range wantSamples {
		if lobe.SampleAngles[i] != wantSamples[i] {
			t.Fatalf("跨零段采样序列应为 %v，实际 %v", wantSamples, lobe.SampleAngles)
		}
	}
	if lobe.Width == nil {
		t.Fatalf("两端均有相邻有效点夹出交点，应报告宽度")
	}
	// 线性插值：起点边 330(-6)→345(-1)，终点边 15(-1)→30(-6)。
	if !approx(*lobe.Start.Angle, 338.97, 0.05) {
		t.Errorf("起点交点应约 338.97°，实际 %v", lobe.Start.Angle)
	}
	if !approx(*lobe.End.Angle, 21.03, 0.05) {
		t.Errorf("终点交点应约 21.03°，实际 %v", lobe.End.Angle)
	}
	if !approx(*lobe.Width, 42.06, 0.1) {
		t.Errorf("宽度应约 42.06°，实际 %v", *lobe.Width)
	}
}

func TestSegmentLobesInvalidEndKeepsUnconfirmed(t *testing.T) {
	level := func(angle float64) (float64, bool) {
		if angle == 330 {
			return 0, false // 相邻段外录音无效
		}
		return symmetricZeroLobeDB(angle)
	}
	lobes := segmentLobes(readingsByAngle(level, 30), 30)
	if len(lobes) != 1 {
		t.Fatalf("应保留 1 个跨零段，实际 %d", len(lobes))
	}
	lobe := lobes[0]
	if lobe.Start.Confirmed || lobe.Start.Reason != "invalid" || lobe.Start.Angle != nil {
		t.Fatalf("无效端应保留 invalid 未证实交点：%+v", lobe.Start)
	}
	if lobe.Start.EvidenceAngle == nil || *lobe.Start.EvidenceAngle != 345 {
		t.Fatalf("无效端应保留 345° 证据采样，实际 %+v", lobe.Start.EvidenceAngle)
	}
	if !lobe.End.Confirmed || lobe.End.Angle == nil {
		t.Fatalf("另一端应有真实交点：%+v", lobe.End)
	}
	if lobe.Width != nil {
		t.Fatalf("一端未证实时不应报告整段宽度，实际 %v", *lobe.Width)
	}
}

func TestSegmentLobesGapEndKeepsUnconfirmed(t *testing.T) {
	// 网格间距 15°，门限 10°：两条交点边的角距都超限。
	lobes := segmentLobes(readingsByAngle(symmetricZeroLobeDB, 10), 10)
	if len(lobes) != 1 {
		t.Fatalf("应保留 1 个跨零段，实际 %d", len(lobes))
	}
	lobe := lobes[0]
	if lobe.Start.Confirmed || lobe.Start.Reason != "gap" || lobe.Start.Angle != nil {
		t.Fatalf("起点角距超限应为 gap 未证实端：%+v", lobe.Start)
	}
	if lobe.End.Confirmed || lobe.End.Reason != "gap" || lobe.End.Angle != nil {
		t.Fatalf("终点角距超限应为 gap 未证实端：%+v", lobe.End)
	}
	if lobe.Width != nil {
		t.Fatalf("两端均未证实时不应报告宽度")
	}
	if !lobe.CrossZero {
		t.Fatalf("即使端点未证实，跨零合并段仍应标记 cross_zero")
	}
}

func TestSegmentLobesOrdinaryLobe(t *testing.T) {
	level := func(angle float64) (float64, bool) {
		switch angle {
		case 90:
			return 0, true
		case 75, 105:
			return -1, true
		case 60, 120:
			return -6, true
		default:
			return -20, true
		}
	}
	lobes := segmentLobes(readingsByAngle(level, 30), 30)
	if len(lobes) != 1 || lobes[0].CrossZero {
		t.Fatalf("90° 瓣应是单一非跨零段：%+v", lobes)
	}
	lobe := lobes[0]
	if !approx(*lobe.Start.Angle, 68.97, 0.05) || !approx(*lobe.End.Angle, 111.03, 0.05) {
		t.Fatalf("交点异常：start=%v end=%v", lobe.Start.Angle, lobe.End.Angle)
	}
	if !approx(*lobe.Width, 42.06, 0.1) {
		t.Fatalf("宽度异常：%v", *lobe.Width)
	}
}

func TestArcOverlapCrossesZero(t *testing.T) {
	// A 弧 [340,380)（跨零），B 弧 [10,30)；B 的 -360 平移副本 [-350,-330)
	// 不重叠，+360 副本 [370,390) 与 A 重叠 [370,380) = 10°。
	if got := arcOverlap(340, 40, 10, 20); !approx(got, 10, 1e-9) {
		t.Fatalf("跨零弧重叠应为 10°，实际 %.6f", got)
	}
	// 两条相同的跨零弧 [330,390)（即 0° 两侧各 30°）应完全重叠 60°。
	if got := arcOverlap(330, 60, 330, 60); !approx(got, 60, 1e-9) {
		t.Fatalf("相同跨零弧应完全重叠 60°，实际 %.6f", got)
	}
	// 跨零弧 [330,390) 与非跨零弧 [0,30]（= [360,390] 的平移）重叠 30°。
	if got := arcOverlap(330, 60, 0, 30); !approx(got, 30, 1e-9) {
		t.Fatalf("跨零弧与 0° 邻接弧应重叠 30°，实际 %.6f", got)
	}
}

func arcLobe(start, width float64) Lobe { return Lobe{arcStart: start, arcWidth: width} }

func TestTrackPairTieKeepsDisputed(t *testing.T) {
	a := []Lobe{arcLobe(340, 40), arcLobe(50, 110)}
	b := []Lobe{arcLobe(335, 50), arcLobe(55, 40), arcLobe(115, 40)}
	track := trackPair(0, 1, a, b)
	if track.Unique {
		t.Fatalf("两个等总宽方案应判定为非唯一：%+v", track)
	}
	if len(track.Schemes) != 2 {
		t.Fatalf("应重建 2 个最优方案，实际 %d", len(track.Schemes))
	}
	if !approx(track.BestTotal, 80, 1e-9) {
		t.Fatalf("最优总分应为 80，实际 %.9f", track.BestTotal)
	}
	if len(track.Pairs) != 1 || track.Pairs[0] != (LobePair{A: 0, B: 0, CommonWidth: 40, Status: "confirmed"}) {
		t.Fatalf("共有延续应只有 0↔0：%+v", track.Pairs)
	}
	got := map[[2]int]float64{}
	for _, p := range track.Disputed {
		if p.Status != "pending" || p.A != 1 {
			t.Fatalf("争议配对状态/归属错误：%+v", p)
		}
		got[[2]int{p.A, p.B}] = p.CommonWidth
	}
	if len(got) != 2 || !approx(got[[2]int{1, 1}], 40, 1e-9) || !approx(got[[2]int{1, 2}], 40, 1e-9) {
		t.Fatalf("应保留 S1↔B1、S1↔B2 两条等宽争议：%v", got)
	}
}

func TestTrackPairUniqueMatch(t *testing.T) {
	a := []Lobe{arcLobe(340, 40), arcLobe(50, 110)}
	b := []Lobe{arcLobe(335, 50), arcLobe(55, 40), arcLobe(120, 35)}
	track := trackPair(0, 1, a, b)
	if !track.Unique || len(track.Schemes) != 1 {
		t.Fatalf("应得到唯一最优方案：unique=%v schemes=%d", track.Unique, len(track.Schemes))
	}
	if len(track.Pairs) != 2 || len(track.Disputed) != 0 {
		t.Fatalf("唯一方案应有 2 条延续且无争议：pairs=%+v disputed=%+v", track.Pairs, track.Disputed)
	}
	want := map[[2]int]bool{{0, 0}: true, {1, 1}: true}
	for _, p := range track.Pairs {
		if p.Status != "confirmed" || !want[[2]int{p.A, p.B}] {
			t.Fatalf("意外配对：%+v", p)
		}
	}
}

func TestTrackPairOneLobeAtMostOneContinuation(t *testing.T) {
	// 一个宽瓣与两个对称窄瓣等重叠：只能二选一，两个方案并列 → 全部待查。
	a := []Lobe{arcLobe(50, 110)}
	b := []Lobe{arcLobe(55, 40), arcLobe(115, 40)}
	track := trackPair(0, 1, a, b)
	if track.Unique || len(track.Schemes) != 2 {
		t.Fatalf("一对一约束下应产生两个并列方案：%+v", track)
	}
	if len(track.Pairs) != 0 || len(track.Disputed) != 2 {
		t.Fatalf("无共有配对，应有 2 条争议：pairs=%+v disputed=%+v", track.Pairs, track.Disputed)
	}
	for _, scheme := range track.Schemes {
		if len(scheme.Pairs) != 1 {
			t.Fatalf("每个方案中每瓣最多一条延续：%+v", scheme.Pairs)
		}
	}
}

func TestTrackPairEmpty(t *testing.T) {
	track := trackPair(0, 1, nil, []Lobe{arcLobe(0, 10)})
	if !track.Unique || len(track.Pairs) != 0 || track.Pairs == nil || track.Schemes == nil {
		t.Fatalf("空瓣集合应返回唯一空跟踪：%+v", track)
	}
}
