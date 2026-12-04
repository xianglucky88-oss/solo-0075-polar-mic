package product

import (
	"testing"

	"local/polar-mic/internal/measure"
)

// TestDualAcceptance 直接走领域分析入口验收指定的双频资料：
// 一瓣跨零、强弱交换、两种对称重叠争同一瓣导致非唯一最大方案。
func TestDualAcceptance(t *testing.T) {
	report, err := measure.Analyze(dualInput())
	if err != nil {
		t.Fatalf("双频资料分析失败：%v", err)
	}
	if err := VerifyDualReport(report); err != nil {
		t.Fatalf("双频验收断言失败：%v", err)
	}
}

// TestDualEvidenceBranches 覆盖未证实端的两条成因：无效录音与角距超限。
func TestDualEvidenceBranches(t *testing.T) {
	invalid := dualInput()
	dualSilentCapture(&invalid, 330)
	invalidReport, err := measure.Analyze(invalid)
	if err != nil {
		t.Fatalf("无效录音变异分析失败：%v", err)
	}
	zeroInvalid := dualCrossZeroLobe(invalidReport.Bands[0].Lobes)
	if zeroInvalid == nil {
		t.Fatalf("无效录音变异后跨零段应保留：%s", dualDumpLobes(invalidReport.Bands[0].Lobes))
	}
	if zeroInvalid.Start.Confirmed || zeroInvalid.Start.Reason != "invalid" ||
		zeroInvalid.Start.Angle != nil || zeroInvalid.Width != nil {
		t.Fatalf("无效端应保留未证实状态且不报宽度：%s", dualDumpLobe(zeroInvalid))
	}
	if !zeroInvalid.End.Confirmed {
		t.Fatalf("另一侧交点应仍被相邻有效点夹出：%s", dualDumpLobe(zeroInvalid))
	}

	gapped := dualInput()
	gapped.MaxGap = 20
	dualRemoveCapture(&gapped, 30)
	gapReport, err := measure.Analyze(gapped)
	if err != nil {
		t.Fatalf("角距超限变异分析失败：%v", err)
	}
	zeroGap := dualCrossZeroLobe(gapReport.Bands[0].Lobes)
	if zeroGap == nil {
		t.Fatalf("角距超限变异后跨零段应保留：%s", dualDumpLobes(gapReport.Bands[0].Lobes))
	}
	if zeroGap.End.Confirmed || zeroGap.End.Reason != "gap" ||
		zeroGap.End.Angle != nil || zeroGap.Width != nil {
		t.Fatalf("角距超限端应保留 gap 未证实状态且不报宽度：%s", dualDumpLobe(zeroGap))
	}
	if !zeroGap.Start.Confirmed {
		t.Fatalf("另一侧交点应仍有效：%s", dualDumpLobe(zeroGap))
	}
}
