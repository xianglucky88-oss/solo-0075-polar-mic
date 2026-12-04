package measure

import (
	"math"
	"testing"
)

func TestSolveLPHands(t *testing.T) {
	// min x s.t. x >= 2
	if v, x, ok := solveLP(1, []lpRow{{coeff: []float64{1}, op: lpGE, rhs: 2}}, []float64{1}); !ok ||
		math.Abs(v-2) > 1e-8 || math.Abs(x[0]-2) > 1e-8 {
		t.Fatalf("x>=2 failed: ok=%v v=%v x=%v", ok, v, x)
	}
	// min x+y s.t. x+y>=1, x<=0.5 -> 1 at (0.5,0.5)
	rows := []lpRow{
		{coeff: []float64{1, 1}, op: lpGE, rhs: 1},
		{coeff: []float64{1, 0}, op: lpLE, rhs: .5},
	}
	if v, x, ok := solveLP(2, rows, []float64{1, 1}); !ok || math.Abs(v-1) > 1e-8 ||
		math.Abs(x[0]-.5) > 1e-8 || math.Abs(x[1]-.5) > 1e-8 {
		t.Fatalf("x+y failed: ok=%v v=%v x=%v", ok, v, x)
	}
	// max x+y s.t. x+y<=1, x-y<=0 -> objective -x-y minimized at -1
	rows = []lpRow{
		{coeff: []float64{1, 1}, op: lpLE, rhs: 1},
		{coeff: []float64{1, -1}, op: lpLE, rhs: 0},
	}
	if v, x, ok := solveLP(2, rows, []float64{-1, -1}); !ok || math.Abs(v+1) > 1e-8 ||
		math.Abs(x[0]-.5) > 1e-8 || math.Abs(x[1]-.5) > 1e-8 {
		t.Fatalf("max x+y failed: ok=%v v=%v x=%v", ok, v, x)
	}
	// inconsistent: x <= 0 and x >= 1
	if _, _, ok := solveLP(1, []lpRow{
		{coeff: []float64{1}, op: lpLE, rhs: 0},
		{coeff: []float64{1}, op: lpGE, rhs: 1},
	}, []float64{1}); ok {
		t.Fatal("expected infeasible LP")
	}
}

func runAcceptance(t *testing.T, in Input) *AcceptanceReport {
	t.Helper()
	report, err := Analyze(in)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	acc, err := Acceptance(in, &report)
	if err != nil {
		t.Fatalf("Acceptance: %v", err)
	}
	if acc == nil || len(acc.Bands) != 1 {
		t.Fatalf("expected one acceptance band, got %+v", acc)
	}
	return acc
}

func band0(acc *AcceptanceReport) BandAcceptance { return acc.Bands[0] }

func TestSweepScenarioMandatedChain(t *testing.T) {
	// Stage B: two overlapping sweeps crossing the missing 120° station,
	// fixed points + sweeps together certify the band.
	acc := runAcceptance(t, SweepScenario())
	b := band0(acc)
	if b.Conclusion != VerdictPass || b.Reason != ReasonRangeAbove {
		t.Fatalf("stage B: want pass, got %s/%s msg=%s", b.Conclusion, b.Reason, b.Message)
	}
	if b.ProvenMin == nil || b.ProvenMax == nil {
		t.Fatal("stage B missing proven bounds")
	}
	if *b.ProvenMin < 1.46 || *b.ProvenMin > 1.50 || *b.ProvenMax < 1.51 || *b.ProvenMax > 1.55 {
		t.Fatalf("stage B bounds outside reference: [%.5f,%.5f]", *b.ProvenMin, *b.ProvenMax)
	}
	if *b.FactorMin != 1.47 || *b.FactorMax != 1.54 {
		t.Fatalf("stage B reported range wrong: [%v,%v]", *b.FactorMin, *b.FactorMax)
	}
	if len(b.UsedSheetIDs) != 2 || b.UsedSheetIDs[0] != "SW-01" || b.UsedSheetIDs[1] != "SW-02" {
		t.Fatalf("stage B used sheets: %v", b.UsedSheetIDs)
	}
	var plannedMissing bool
	for _, st := range b.Stations {
		if st.Angle == 120 && st.Status == "planned_missing" && st.Source == "planned" {
			plannedMissing = true
		}
	}
	if !plannedMissing {
		t.Fatal("polar station map must retain the planned missing 120° station")
	}

	// Stage A: both sheets disabled -> fixed points alone cross the gate.
	fixed := CloneInput(SweepScenario())
	fixed.DisabledSweeps = []string{"SW-01", "SW-02"}
	bf := band0(runAcceptance(t, fixed))
	if bf.Conclusion != VerdictPending || bf.Reason != ReasonThresholdCrossed {
		t.Fatalf("stage A: want pending/threshold_crossed, got %s/%s", bf.Conclusion, bf.Reason)
	}
	if *bf.ProvenMin >= 1.45 || *bf.ProvenMax <= 1.45 {
		t.Fatalf("stage A range must straddle gate: [%.4f,%.4f]", *bf.ProvenMin, *bf.ProvenMax)
	}
	accFixed := runAcceptance(t, fixed)
	for _, s := range accFixed.Sheets {
		if s.State != "disabled" {
			t.Fatalf("sheet %s state = %s, want disabled", s.ID, s.State)
		}
	}

	// Disable either sheet: recomputed range must widen (nesting) and stay feasible.
	for _, disabledID := range []string{"SW-02", "SW-01"} {
		one := CloneInput(SweepScenario())
		one.DisabledSweeps = []string{disabledID}
		bo := band0(runAcceptance(t, one))
		if bo.Conclusion == VerdictConflict {
			t.Fatalf("disabling %s must stay feasible: %+v", disabledID, bo.Conflicts)
		}
		if *bo.ProvenMin > *b.ProvenMin+1e-6 || *bo.ProvenMax < *b.ProvenMax-1e-6 {
			t.Fatalf("disable %s range not nested: one=[%.5f,%.5f] both=[%.5f,%.5f]",
				disabledID, *bo.ProvenMin, *bo.ProvenMax, *b.ProvenMin, *b.ProvenMax)
		}
	}

	// Stage C: mutate SW-01 so each sheet is individually feasible with the
	// fixed points but the pair cannot share one curve.
	mut := CloneInput(SweepScenario())
	mut.Sweeps[0].CumulativeMin = 52
	mut.Sweeps[0].CumulativeMax = 56
	bm := band0(runAcceptance(t, mut))
	if bm.Conclusion != VerdictConflict || len(bm.Conflicts) == 0 {
		t.Fatalf("stage C: want conflict, got %s conflicts=%+v", bm.Conclusion, bm.Conflicts)
	}
	core := bm.Conflicts[0]
	if core.Kind != "sheets" || !containsString(core.SheetIDs, "SW-01") || !containsString(core.SheetIDs, "SW-02") {
		t.Fatalf("stage C conflict must name both sheets: %+v", core)
	}
	foundPair := false
	for _, pair := range core.PairConflicts {
		if containsString(pair, "SW-01") && containsString(pair, "SW-02") {
			foundPair = true
		}
	}
	if !foundPair {
		t.Fatalf("stage C pair conflicts must list SW-01/SW-02: %+v", core.PairConflicts)
	}
	if !containsFloat(core.StationAngles, 120) {
		t.Fatalf("stage C conflict should reference the crossed missing station 120: %v", core.StationAngles)
	}
	// Each mutated sheet alone is still explainable by some curve.
	mutOnly1 := CloneInput(mut)
	mutOnly1.DisabledSweeps = []string{"SW-02"}
	b1 := band0(runAcceptance(t, mutOnly1))
	if b1.Conclusion == VerdictConflict {
		t.Fatalf("mutated SW-01 alone must be feasible: %+v", b1.Conflicts)
	}
	mutOnly2 := CloneInput(mut)
	mutOnly2.DisabledSweeps = []string{"SW-01"}
	b2 := band0(runAcceptance(t, mutOnly2))
	if b2.Conclusion == VerdictConflict {
		t.Fatalf("original SW-02 alone must be feasible: %+v", b2.Conflicts)
	}
}

func TestSweepCrossZeroAndFrequencyGate(t *testing.T) {
	// A cross-zero arc whose tiny claimed integral contradicts the anchored
	// 330/0/30 stations must be diagnosed as a sheet-vs-fixed conflict, proving
	// the slew/integral model wraps across 0°.
	xz := CloneInput(SweepScenario())
	xz.Sweeps = append(xz.Sweeps, SweepSheet{
		ID: "SW-XZ", Frequency: 1000, StartAngle: 330, EndAngle: 30,
		Direction: "inc", CumulativeMin: 0, CumulativeMax: 10,
	})
	b := band0(runAcceptance(t, xz))
	if b.Conclusion != VerdictConflict || len(b.Conflicts) == 0 || b.Conflicts[0].Kind != "sheet_vs_fixed" {
		t.Fatalf("cross-zero contradiction not detected: %s %+v", b.Conclusion, b.Conflicts)
	}
	var xzReport *SheetReport
	acc := runAcceptance(t, xz)
	for i := range acc.Sheets {
		if acc.Sheets[i].ID == "SW-XZ" {
			xzReport = &acc.Sheets[i]
		}
	}
	if xzReport == nil || !xzReport.CrossesZero || len(xzReport.Pieces) != 2 {
		t.Fatalf("cross-zero arc geometry wrong: %+v", xzReport)
	}

	// A sweep at the wrong measured frequency must not enter the band.
	mm := CloneInput(SweepScenario())
	mm.Sweeps[0].Frequency = 2000
	accMM := runAcceptance(t, mm)
	bmm := band0(accMM)
	for _, s := range accMM.Sheets {
		if s.ID == "SW-01" && s.State != "frequency_mismatch" {
			t.Fatalf("SW-01 should be frequency_mismatch, got %s", s.State)
		}
	}
	if len(bmm.UsedSheetIDs) != 1 || bmm.UsedSheetIDs[0] != "SW-02" {
		t.Fatalf("only matching SW-02 may be used: %v", bmm.UsedSheetIDs)
	}
	if bmm.Conclusion != VerdictPass {
		t.Fatalf("mismatch exclusion should leave SW-02 judgment, got %s", bmm.Conclusion)
	}
}

func TestAxisUnavailablePending(t *testing.T) {
	in := SweepScenario()
	// Captures are appended in station order; index 0 is the 0° axial recording.
	in.Captures[0].WAV = EncodeWAV(16000, make([]float64, 1536), make([]float64, 1536))
	acc := runAcceptance(t, in)
	b := band0(acc)
	if b.Conclusion != VerdictPending || b.Reason != ReasonAxisUnavailable || b.AxisPower != nil {
		t.Fatalf("axis failure must pending the band: %s/%s axis=%v", b.Conclusion, b.Reason, b.AxisPower)
	}
}

func TestAcceptanceValidation(t *testing.T) {
	in := SweepScenario()
	in.Sweeps[0].CumulativeMin = 40
	in.Sweeps[0].CumulativeMax = 30
	report, err := Analyze(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acceptance(in, &report); err == nil {
		t.Fatal("expected validation error for inverted cumulative range")
	}
	in2 := SweepScenario()
	in2.DisabledSweeps = []string{"NOPE"}
	report2, err := Analyze(in2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acceptance(in2, &report2); err == nil {
		t.Fatal("expected validation error for unknown disabled sheet")
	}
}

func containsString(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func containsFloat(xs []float64, want float64) bool {
	for _, x := range xs {
		if math.Abs(x-want) < 1e-6 {
			return true
		}
	}
	return false
}
