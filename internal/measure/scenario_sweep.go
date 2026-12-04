package measure

import "math"

// SweepScenario builds the deterministic acceptance核对 dataset required by the
// task: two partially overlapping constant-speed sweep sheets that both cross
// the planned-but-unrecorded 120° station. Fixed points alone cannot certify
// the 1000 Hz band (the proven factor range crosses the gate); the two sheets
// together tighten the circle integral enough to pass. The WAV captures encode
// the same piecewise-linear axial power curve used to choose the sheet ranges.
func SweepScenario() Input {
	const rate = 16000
	const hz = 1000.0
	angles := []float64{0, 30, 60, 90, 120, 150, 180, 210, 240, 270, 300, 330}
	q := map[float64]float64{
		0: 1.00, 30: 0.92, 60: 0.78, 90: 0.62, 120: 0.22, 150: 0.55,
		180: 0.30, 210: 0.42, 240: 0.58, 270: 0.72, 300: 0.85, 330: 0.95,
	}
	input := Input{
		FFT:              512,
		Frequencies:      []float64{hz},
		MinimumCoherence: 0.85,
		MaxGap:           45,
		WorkOrder: &WorkOrder{
			Threshold:          1.45,
			FactorDecimals:     2,
			MaxChangePerDegree: 0.015,
			PlannedStations:    angles,
		},
		Sweeps: []SweepSheet{
			{
				ID:            "SW-01",
				Frequency:     hz,
				StartAngle:    60,
				EndAngle:      135,
				Direction:     "inc",
				CumulativeMin: 33,
				CumulativeMax: 43,
				Note:          "匀速扫测 A：60°→135°，与 SW-02 部分重叠并跨过计划缺站 120°",
			},
			{
				ID:            "SW-02",
				Frequency:     hz,
				StartAngle:    105,
				EndAngle:      180,
				Direction:     "inc",
				CumulativeMin: 24,
				CumulativeMax: 34,
				Note:          "匀速扫测 B：105°→180°，与 SW-01 部分重叠并跨过计划缺站 120°",
			},
		},
	}
	const frames = 1536 // 5 analysis windows of 512 with 50% hop
	for _, angle := range angles {
		if angle == 120 {
			continue // 计划缺站：该方位没有定点录音
		}
		amplitude := 0.19 * math.Sqrt(q[angle])
		mic := make([]float64, frames)
		ref := make([]float64, frames)
		for i := 0; i < frames; i++ {
			phase := 2 * math.Pi * hz * float64(i) / rate
			ref[i] = 0.19 * math.Sin(phase)
			mic[i] = amplitude * math.Sin(phase)
		}
		input.Captures = append(input.Captures, Capture{Angle: angle, WAV: EncodeWAV(rate, mic, ref)})
	}
	return input
}

// CloneInput returns a deep-enough copy for check mutations: WAV byte slices
// are shared read-only and the mutable evidence slices are duplicated.
func CloneInput(in Input) Input {
	out := in
	out.Captures = append([]Capture(nil), in.Captures...)
	out.Frequencies = append([]float64(nil), in.Frequencies...)
	out.Sweeps = append([]SweepSheet(nil), in.Sweeps...)
	out.DisabledSweeps = append([]string(nil), in.DisabledSweeps...)
	out.DisableLog = append([]DisableEvent(nil), in.DisableLog...)
	if in.WorkOrder != nil {
		wo := *in.WorkOrder
		wo.PlannedStations = append([]float64(nil), in.WorkOrder.PlannedStations...)
		out.WorkOrder = &wo
	}
	return out
}
