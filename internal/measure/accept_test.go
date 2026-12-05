package measure

import (
	"math"
	"testing"
)

type rngA struct{ s uint64 }

func (r *rngA) unit() float64 {
	r.s = r.s*6364136223846793005 + 1442695040888963407
	return float64(r.s>>11) / float64(uint64(1)<<53)
}
func (r *rngA) gauss() float64 {
	u1, u2 := math.Max(r.unit(), 1e-12), r.unit()
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

const (
	aRate   = 16000
	aSize   = 512
	aLength = 2048
)

func synthRecording(refAmp, micAmp, sigma float64, seed uint64, clip bool) Recording {
	mic := make([]float64, aLength)
	ref := make([]float64, aLength)
	rng := rngA{s: seed}
	omega := 2 * math.Pi * 500 / aRate
	for i := range mic {
		m, r := sigma*rng.gauss(), sigma*rng.gauss()
		if i >= 1024 {
			m += micAmp * math.Sin(omega*float64(i))
			r += refAmp * math.Sin(omega*float64(i))
		}
		mic[i], ref[i] = m, r
	}
	rec := Recording{Rate: aRate, Mic: mic, Ref: ref}
	if clip {
		rec.Clips = 1
	}
	return rec
}

func acceptOrder() NullOrder {
	return NullOrder{
		Frequency:        500,
		MinimumAmplitude: 0.05,
		RequiredDecayDB:  20,
		Confidence:       0.95,
	}
}

func acceptBlockSets() (silence, excitation []Block) {
	return []Block{{Start: 0, Length: 512}, {Start: 512, Length: 512}},
		[]Block{{Start: 1024, Length: 512}, {Start: 1536, Length: 512}}
}

func TestNullVerdicts(t *testing.T) {
	silence, excitation := acceptBlockSets()
	weights := hann(aSize)
	bin := 16
	order := acceptOrder()
	run := func(rec Recording) NullPoint {
		return analyzeNullPoint(rec, 0, 500, order.MinimumAmplitude, order.Confidence, 0.85,
			aSize, bin, silence, excitation, weights)
	}

	t.Run("clean measured", func(t *testing.T) {
		p := run(synthRecording(0.22, 0.20, 0.004, 11, false))
		if p.Status != statusMeasured || p.Phase == nil || p.Transfer == nil || p.Transfer.Lower <= 0 {
			t.Fatalf("expected measured with phase and positive lower bound, got %+v", p)
		}
	})
	t.Run("clipping is review", func(t *testing.T) {
		p := run(synthRecording(0.22, 0.20, 0.004, 12, true))
		if p.Status != statusReview || p.Reference != nil {
			t.Fatalf("clipped station must be review without intervals, got %+v", p)
		}
	})
	t.Run("insufficient evidence is review", func(t *testing.T) {
		rec := synthRecording(0.22, 0.20, 0.004, 13, false)
		shortSilence := []Block{{Start: 0, Length: aSize}}
		p := analyzeNullPoint(rec, 0, 500, order.MinimumAmplitude, order.Confidence, 0.85,
			aSize, bin, shortSilence, excitation, weights)
		if p.Status != statusReview {
			t.Fatalf("single-window silence must be review, got %s", p.Status)
		}
	})
	t.Run("not excited", func(t *testing.T) {
		p := run(synthRecording(0.0015, 0.0012, 0.004, 14, false))
		if p.Status != statusNotExcited || p.Reference == nil || p.Reference.Upper >= order.MinimumAmplitude {
			t.Fatalf("expected not_excited with reference upper below threshold, got %+v", p)
		}
		if p.Transfer != nil || p.Phase != nil {
			t.Fatal("not-excited station must not carry transfer or phase")
		}
	})
	t.Run("pickup unresolved gives upper bound only", func(t *testing.T) {
		p := run(synthRecording(0.22, 0.001, 0.004, 15, false))
		if p.Status != statusPickupUnresolved || p.Pickup == nil || p.Pickup.Lower != 0 {
			t.Fatalf("expected pickup_unresolved with zero lower bound, got %+v", p)
		}
		if p.Phase != nil || p.Transfer != nil {
			t.Fatal("unresolved pickup must not report zero amplitude or phase")
		}
	})
	t.Run("threshold spanning is review", func(t *testing.T) {
		// 提高最低幅度门槛使其落入参考置信区间内部。
		rec := synthRecording(0.22, 0.20, 0.004, 16, false)
		p := analyzeNullPoint(rec, 0, 500, 0.220, order.Confidence, 0.85,
			aSize, bin, silence, excitation, weights)
		if p.Status != statusReview {
			t.Fatalf("reference interval crossing threshold must be review, got %s", p.Status)
		}
	})
	t.Run("incoherent strong response", func(t *testing.T) {
		// 参考为强相干正弦；拾音在激发段为独立强高斯能量，可从自身静音底噪中
		// 分辨出来，却与参考不相关，因此通不过原相干筛查。
		rec := synthRecording(0.22, 0.0, 0.004, 17, false)
		rng := rngA{s: 777}
		for i := 1024; i < aLength; i++ {
			rec.Mic[i] += 0.06 * rng.gauss()
		}
		p := analyzeNullPoint(rec, 0, 500, order.MinimumAmplitude, order.Confidence, 0.85,
			aSize, bin, silence, excitation, weights)
		if p.Status != statusIncoherent || p.Transfer != nil || p.Phase != nil {
			t.Fatalf("expected incoherent without transfer/phase, got %+v coh=%.3f", p, p.Coherence)
		}
		if p.Pickup == nil || p.Pickup.Lower <= 0 {
			t.Fatalf("incoherent station should still carry resolved pickup bounds, got %+v", p.Pickup)
		}
	})
}

func TestAcceptanceBackwardCompatible(t *testing.T) {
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
	}
	report, err := Analyze(input)
	if err != nil {
		t.Fatal(err)
	}
	if report.Bands[0].Null != nil {
		t.Fatal("without acceptance order there must be no null band")
	}
}

func tone(amp float64) []float64 {
	out := make([]float64, aLength)
	omega := 2 * math.Pi * 500 / aRate
	for i := range out {
		out[i] = amp * math.Sin(omega*float64(i))
	}
	return out
}

func TestAcceptanceValidation(t *testing.T) {
	base := Input{
		FFT: aSize, Frequencies: []float64{500}, MinimumCoherence: 0.85, MaxGap: 135,
		Acceptance: &Acceptance{
			SilenceBlocks:    []Block{{Start: 0, Length: 512}},
			ExcitationBlocks: []Block{{Start: 1024, Length: 256}},
			Orders:           []NullOrder{acceptOrder()},
		},
	}
	if err := validate(base); err == nil {
		t.Fatal("unequal-length blocks must be rejected")
	}
	base.Acceptance.ExcitationBlocks = []Block{{Start: 256, Length: 512}}
	if err := validate(base); err == nil {
		t.Fatal("overlapping blocks must be rejected")
	}
}
