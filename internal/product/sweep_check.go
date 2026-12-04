package product

import (
	"encoding/json"
	"fmt"

	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
)

// sweepCheck verifies the sweep-assisted planar pointing acceptance through the
// production HTTP entry with the mandated two-sheet scenario:
//   - fixed points alone cannot sign the 1000 Hz band (range crosses the gate);
//   - the two partially overlapping sheets, both crossing the missing 120°
//     station, make the proven factor range pass;
//   - disabling a sheet widens the range and recomputes the conclusion;
//   - mutating one sheet makes each sheet individually feasible but the pair
//     jointly impossible, and the report names the conflicting sheets;
//   - cross-zero arcs and frequency matching are enforced;
//   - the downloaded-style report JSON retains sheets, disable state and verdict.
func sweepCheck(p webkit.Probe) error {
	var scenario measure.Input
	if err := p.Call("GET", endpoint+"/sweep-sample", nil, &scenario, 200); err != nil {
		return err
	}
	if scenario.WorkOrder == nil || len(scenario.Sweeps) != 2 || len(scenario.Captures) != 11 {
		return fmt.Errorf("扫测核对样例结构不符：工单=%v 扫测单=%d 定点录音=%d",
			scenario.WorkOrder != nil, len(scenario.Sweeps), len(scenario.Captures))
	}

	post := func(in measure.Input) (measure.Report, error) {
		var r measure.Report
		if err := p.Call("POST", endpoint, in, &r, 200); err != nil {
			return r, err
		}
		if r.Acceptance == nil || len(r.Acceptance.Bands) != 1 {
			return r, fmt.Errorf("响应缺少平面指向验收结果")
		}
		return r, nil
	}
	band := func(r measure.Report) measure.BandAcceptance { return r.Acceptance.Bands[0] }
	hasSheet := func(r measure.Report, id, state string) bool {
		for _, s := range r.Acceptance.Sheets {
			if s.ID == id {
				return state == "" || s.State == state
			}
		}
		return false
	}

	// Stage B: the shipped two-sheet judgment signs the band.
	rB, err := post(scenario)
	if err != nil {
		return err
	}
	bB := band(rB)
	if bB.Conclusion != measure.VerdictPass {
		return fmt.Errorf("合用两张扫测单后应判通过，实际 %s/%s（%s）", bB.Conclusion, bB.Reason, bB.Message)
	}
	if bB.ProvenMin == nil || *bB.ProvenMin < scenario.WorkOrder.Threshold {
		return fmt.Errorf("通过结论必须由整段范围高于门槛支撑：%+v", bB.ProvenMin)
	}
	if !hasSheet(rB, "SW-01", "used") || !hasSheet(rB, "SW-02", "used") {
		return fmt.Errorf("当次判定应使用两张扫测单：%+v", rB.Acceptance.Sheets)
	}
	if !stationMissing120(bB) {
		return fmt.Errorf("极图状态应保留 120° 计划缺站")
	}

	// The report JSON (the same payload the download button saves) must retain
	// the used sheets with their original ranges and the conclusion.
	raw, err := json.Marshal(rB)
	if err != nil {
		return err
	}
	var roundTrip measure.Report
	if err := json.Unmarshal(raw, &roundTrip); err != nil {
		return err
	}
	rb := band(roundTrip)
	if rb.Conclusion != measure.VerdictPass || len(roundTrip.Acceptance.Sheets) != 2 ||
		roundTrip.Acceptance.Sheets[0].CumulativeMin != 33 || roundTrip.Acceptance.Sheets[1].CumulativeMax != 34 {
		return fmt.Errorf("下载报告未完整保留扫测单与结论，接手人无法复算")
	}

	// Stage A: fixed points only (both sheets disabled) -> cannot sign.
	fixed := measure.CloneInput(scenario)
	fixed.DisabledSweeps = []string{"SW-01", "SW-02"}
	rA, err := post(fixed)
	if err != nil {
		return err
	}
	bA := band(rA)
	if bA.Conclusion != measure.VerdictPending || bA.Reason != measure.ReasonThresholdCrossed {
		return fmt.Errorf("定点单独应待查（跨门槛），实际 %s/%s", bA.Conclusion, bA.Reason)
	}
	if bA.ProvenMin == nil || bA.ProvenMax == nil ||
		*bA.ProvenMin >= scenario.WorkOrder.Threshold || *bA.ProvenMax <= scenario.WorkOrder.Threshold {
		return fmt.Errorf("定点单独的可证范围应跨过门槛：[%v,%v]", bA.ProvenMin, bA.ProvenMax)
	}
	for _, id := range []string{"SW-01", "SW-02"} {
		if !hasSheet(rA, id, "disabled") {
			return fmt.Errorf("停用记录未在报告中体现：%s", id)
		}
	}

	// Reviewer disables one sheet at a time: recompute stays feasible and the
	// proven interval only widens (stable grid nesting).
	for _, disabledID := range []string{"SW-01", "SW-02"} {
		one := measure.CloneInput(scenario)
		one.DisabledSweeps = []string{disabledID}
		rOne, err := post(one)
		if err != nil {
			return err
		}
		bOne := band(rOne)
		if bOne.Conclusion == measure.VerdictConflict {
			return fmt.Errorf("停用 %s 后不应无解：%+v", disabledID, bOne.Conflicts)
		}
		if bOne.ProvenMin == nil || bOne.ProvenMax == nil ||
			*bOne.ProvenMin > *bB.ProvenMin+1e-6 || *bOne.ProvenMax < *bB.ProvenMax-1e-6 {
			return fmt.Errorf("停用 %s 后范围应包含合用范围：one=[%v,%v] both=[%v,%v]",
				disabledID, bOne.ProvenMin, bOne.ProvenMax, bB.ProvenMin, bB.ProvenMax)
		}
	}

	// Stage C: alter SW-01 so the two sheets are individually feasible but
	// jointly impossible; the response must name the conflicting sheets.
	mut := measure.CloneInput(scenario)
	mut.Sweeps[0].CumulativeMin = 52
	mut.Sweeps[0].CumulativeMax = 56
	rC, err := post(mut)
	if err != nil {
		return err
	}
	bC := band(rC)
	if bC.Conclusion != measure.VerdictConflict || len(bC.Conflicts) == 0 {
		return fmt.Errorf("改动后应证无解，实际 %s，冲突=%+v", bC.Conclusion, bC.Conflicts)
	}
	conflict := bC.Conflicts[0]
	if !containsID(conflict.SheetIDs, "SW-01") || !containsID(conflict.SheetIDs, "SW-02") {
		return fmt.Errorf("无解诊断必须指出不能同时成立的两张扫测单：%+v", conflict)
	}
	pairNamed := false
	for _, pair := range conflict.PairConflicts {
		if containsID(pair, "SW-01") && containsID(pair, "SW-02") {
			pairNamed = true
		}
	}
	if !pairNamed {
		return fmt.Errorf("无解诊断应给出 SW-01/SW-02 两两冲突：%+v", conflict.PairConflicts)
	}
	// Each mutated sheet alone remains feasible with the fixed points.
	mutOnly1 := measure.CloneInput(mut)
	mutOnly1.DisabledSweeps = []string{"SW-02"}
	rC1, err := post(mutOnly1)
	if err != nil {
		return err
	}
	if band(rC1).Conclusion == measure.VerdictConflict {
		return fmt.Errorf("改动后的 SW-01 单独应仍可由一条曲线解释：%+v", band(rC1).Conflicts)
	}
	mutOnly2 := measure.CloneInput(mut)
	mutOnly2.DisabledSweeps = []string{"SW-01"}
	rC2, err := post(mutOnly2)
	if err != nil {
		return err
	}
	if band(rC2).Conclusion == measure.VerdictConflict {
		return fmt.Errorf("原 SW-02 单独应仍可由一条曲线解释：%+v", band(rC2).Conflicts)
	}

	// Cross-zero arc: the per-degree limit and integral constraints must wrap.
	xz := measure.CloneInput(scenario)
	xz.Sweeps = append(xz.Sweeps, measure.SweepSheet{
		ID: "SW-XZ", Frequency: 1000, StartAngle: 330, EndAngle: 30, Direction: "inc",
		CumulativeMin: 0, CumulativeMax: 10,
	})
	rXZ, err := post(xz)
	if err != nil {
		return err
	}
	bXZ := band(rXZ)
	if bXZ.Conclusion != measure.VerdictConflict || len(bXZ.Conflicts) == 0 ||
		bXZ.Conflicts[0].Kind != "sheet_vs_fixed" || !containsID(bXZ.Conflicts[0].SheetIDs, "SW-XZ") {
		return fmt.Errorf("跨零角弧约束未按整圈处理：%s %+v", bXZ.Conclusion, bXZ.Conflicts)
	}

	// Frequency gate: a sheet whose measured frequency differs from the band's
	// actual FFT frequency is excluded and reported as frequency_mismatch.
	wrongFreq := measure.CloneInput(scenario)
	wrongFreq.Sweeps[0].Frequency = 2000
	rW, err := post(wrongFreq)
	if err != nil {
		return err
	}
	if !hasSheet(rW, "SW-01", "frequency_mismatch") {
		return fmt.Errorf("频率不符的扫测单应标记 frequency_mismatch：%+v", rW.Acceptance.Sheets)
	}
	if len(band(rW).UsedSheetIDs) != 1 || band(rW).UsedSheetIDs[0] != "SW-02" {
		return fmt.Errorf("频率核对失败后应只剩 SW-02 参与：%v", band(rW).UsedSheetIDs)
	}
	return nil
}

func stationMissing120(b measure.BandAcceptance) bool {
	for _, st := range b.Stations {
		if st.Angle == 120 && st.Status == "planned_missing" {
			return true
		}
	}
	return false
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
