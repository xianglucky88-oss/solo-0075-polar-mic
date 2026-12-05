package measure

import "testing"

// 端到端集成：经 Analyze 跑完整窄陷流程，覆盖 acceptBand、decaySignOff 与
// 零轴失去可信下界后不签发相对量的分支。
func TestAnalyzeAcceptanceIntegration(t *testing.T) {
	silence, excitation := []Block{{Start: 0, Length: 512}, {Start: 512, Length: 512}},
		[]Block{{Start: 1024, Length: 512}, {Start: 1536, Length: 512}}
	mk := func(angle float64, refAmp, micAmp, sigma float64, seed uint64) Capture {
		rec := synthRecording(refAmp, micAmp, sigma, seed, false)
		return Capture{Angle: angle, WAV: EncodeWAV(aRate, rec.Mic, rec.Ref)}
	}
	input := Input{
		Captures: []Capture{
			mk(0, 0.22, 0.20, 0.004, 1),
			mk(90, 0.22, 0.018, 0.004, 2), // 约 -21 dB，应达到 20 dB 衰减
			mk(180, 0.0015, 0.0012, 0.004, 3),
		},
		FFT:              aSize,
		Frequencies:      []float64{500},
		MinimumCoherence: 0.85,
		MaxGap:           135,
		Acceptance: &Acceptance{
			SilenceBlocks:    silence,
			ExcitationBlocks: excitation,
			Orders:           []NullOrder{acceptOrder()},
		},
	}
	report, err := Analyze(input)
	if err != nil {
		t.Fatal(err)
	}
	nb := report.Bands[0].Null
	if nb == nil || !nb.AxisPass {
		t.Fatal("expected axis pass with null band")
	}
	if len(nb.Decay) == 0 {
		t.Fatal("expected decay sign-off rows")
	}
	byAngle := map[float64]NullDecay{}
	for _, d := range nb.Decay {
		byAngle[d.Angle] = d
	}
	side, ok := byAngle[90]
	if !ok || !side.Confirmed {
		t.Fatalf("90° deep null should confirm required decay, got %+v", side)
	}
	if _, present := byAngle[180]; present {
		t.Fatal("not-excited station must not appear in decay sign-off")
	}

	// 去掉零轴可信下界：零轴换成参考陷波后，不得签发任何相对量。
	input.Captures[0] = mk(0, 0.0015, 0.0012, 0.004, 99)
	report2, err := Analyze(input)
	if err != nil {
		t.Fatal(err)
	}
	nb2 := report2.Bands[0].Null
	if nb2.AxisPass || len(nb2.Decay) != 0 || nb2.HalfPowerLeft != nil || nb2.HalfPowerRight != nil {
		t.Fatal("without credible axis lower bound no relative sign-off is allowed")
	}
}

func TestAnalyzeRejectsOrderFrequencyOutsideBands(t *testing.T) {
	input := Input{
		Captures: []Capture{
			{Angle: 0, WAV: EncodeWAV(aRate, tone(0.2), tone(0.22))},
			{Angle: 90, WAV: EncodeWAV(aRate, tone(0.1), tone(0.22))},
			{Angle: 180, WAV: EncodeWAV(aRate, tone(0.05), tone(0.22))},
		},
		FFT:              aSize,
		Frequencies:      []float64{500},
		MinimumCoherence: 0.85,
		MaxGap:           135,
		Acceptance: &Acceptance{
			SilenceBlocks:    []Block{{Start: 0, Length: 512}, {Start: 512, Length: 512}},
			ExcitationBlocks: []Block{{Start: 1024, Length: 512}, {Start: 1536, Length: 512}},
			Orders: []NullOrder{{
				Frequency: 999, MinimumAmplitude: 0.05, RequiredDecayDB: 20, Confidence: 0.95,
			}},
		},
	}
	if _, err := Analyze(input); err == nil {
		t.Fatal("order frequency absent from measurement bands must error")
	}
}
