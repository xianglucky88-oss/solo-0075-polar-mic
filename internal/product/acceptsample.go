package product

import (
	"local/polar-mic/internal/measure"
	"math"
)

// 窄陷验收确定性合成数据：
//
//	0°   干净零轴，参考与拾音均强且相干
//	90°  可靠旁瓣，可分辨、相干通过
//	135° 同频拾音窄陷，参考正常、拾音仅高于底噪一点，只给幅度上界
//	180° 同频参考陷波，参考几乎无激发，判未激发
//	270° 双通道高噪且静音证据不足，留待查
const (
	acceptRate   = 16000
	acceptFFT    = 512
	acceptLength = 2048
	acceptFreq   = 500
	acceptBinHz  = acceptFreq // 512 点 FFT、16 kHz 下 bin16 恰好 500 Hz
)

func acceptBlocks() (silence, excitation []measure.Block) {
	silence = []measure.Block{{Start: 0, Length: 512}, {Start: 512, Length: 512}}
	excitation = []measure.Block{{Start: 1024, Length: 512}, {Start: 1536, Length: 512}}
	return silence, excitation
}

type lcg struct{ state uint64 }

func (r *lcg) unit() float64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return float64(r.state>>11) / float64(uint64(1)<<53)
}

func (r *lcg) gaussian() float64 {
	u1, u2 := math.Max(r.unit(), 1e-12), r.unit()
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

type nullStation struct {
	angle   float64
	refAmp  float64
	micAmp  float64
	noise   float64 // 每通道高斯噪声标准差（静音与激发相同）
	clipped bool
	short   bool
	seed    uint64
}

func synthAcceptanceStation(st nullStation) []byte {
	length := acceptLength
	if st.short {
		length = 1024
	}
	mic := make([]float64, length)
	ref := make([]float64, length)
	rng := lcg{state: st.seed}
	omega := 2 * math.Pi * acceptBinHz / acceptRate
	silenceEnd, activeStart, activeEnd := 1024, 1024, acceptLength
	if st.short {
		silenceEnd, activeStart, activeEnd = 512, 512, length
	}
	for i := range mic {
		nM, nR := st.noise*rng.gaussian(), st.noise*rng.gaussian()
		m, r := nM, nR
		if i >= activeStart && i < activeEnd {
			m += st.micAmp * math.Sin(omega*float64(i))
			r += st.refAmp * math.Sin(omega*float64(i))
		}
		mic[i], ref[i] = m, r
	}
	_ = silenceEnd
	if st.clipped && len(mic) > 0 {
		mic[activeStart+7] = 1.5
	}
	return measure.EncodeWAV(acceptRate, mic, ref)
}

func acceptanceSample() measure.Input {
	silence, excitation := acceptBlocks()
	stations := []nullStation{
		{angle: 0, refAmp: 0.22, micAmp: 0.20, noise: 0.004, seed: 101},
		{angle: 90, refAmp: 0.22, micAmp: 0.12, noise: 0.004, seed: 202},
		{angle: 135, refAmp: 0.22, micAmp: 0.001, noise: 0.004, seed: 303},
		{angle: 180, refAmp: 0.0015, micAmp: 0.0012, noise: 0.004, seed: 404},
		{angle: 225, refAmp: 0.22, micAmp: 0.10, noise: 0.03, seed: 454, short: true},
		{angle: 270, refAmp: 0.22, micAmp: 0.10, noise: 0.03, seed: 505},
	}
	input := measure.Input{
		FFT:              acceptFFT,
		Frequencies:      []float64{acceptFreq},
		MinimumCoherence: 0.85,
		MaxGap:           135,
		Acceptance: &measure.Acceptance{
			SilenceBlocks:    silence,
			ExcitationBlocks: excitation,
			Orders: []measure.NullOrder{{
				Frequency:        acceptFreq,
				MinimumAmplitude: 0.05,
				RequiredDecayDB:  20,
				Confidence:       0.95,
			}},
		},
	}
	for _, st := range stations {
		input.Captures = append(input.Captures, measure.Capture{
			Angle: st.angle,
			WAV:   synthAcceptanceStation(st),
		})
	}
	return input
}
