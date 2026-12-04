package product

import (
	"local/polar-mic/internal/measure"
	"math"
)

// freqHop 描述激励在某一时刻的频率跳变，例如停发后以新频率接回。
type freqHop struct {
	at   float64
	freq float64
}

// toneSpec 描述一路窄带激励的频率轨迹、停发段与指向形状，用于生成确定性验收录音。
type toneSpec struct {
	start    float64
	drift    float64
	amp      float64
	pauseAmp float64
	pauses   [][2]float64
	hops     []freqHop
	shape    func(angle float64) float64
}

func (t toneSpec) amplitude(at float64) float64 {
	for _, p := range t.pauses {
		if at >= p[0] && at < p[1] {
			return t.pauseAmp
		}
	}
	return t.amp
}

func (t toneSpec) frequency(at float64) float64 {
	f := t.start + t.drift*at
	for _, h := range t.hops {
		if at >= h.at {
			f = h.freq + t.drift*(at-h.at)
		}
	}
	return f
}

// cardioid 返回一阶心形指向形状，轴向为 1。
func cardioid(c float64) func(angle float64) float64 {
	return func(angle float64) float64 {
		return 1 - c + c*math.Cos(angle*math.Pi/180)
	}
}

func turntable() []float64 {
	angles := make([]float64, 0, 8)
	for d := 0; d < 360; d += 45 {
		angles = append(angles, float64(d))
	}
	return angles
}

// excitationInput 生成双激励工单与一组确定性双声道录音：右轨为同步参考，
// 左轨按各激励的指向形状加权，停发段只保留残留电平。
func excitationInput(rate, size int, seconds float64, angles []float64, tones []toneSpec, excitations []measure.Excitation) measure.Input {
	frames := int(seconds * float64(rate))
	input := measure.Input{FFT: size, MinimumCoherence: 0.85, MaxGap: 55, Excitations: excitations}
	for _, angle := range angles {
		mic := make([]float64, frames)
		ref := make([]float64, frames)
		phases := make([]float64, len(tones))
		for i := 0; i < frames; i++ {
			at := float64(i) / float64(rate)
			for k, tone := range tones {
				phases[k] += 2 * math.Pi * tone.frequency(at) / float64(rate)
				amp := tone.amplitude(at)
				if amp == 0 {
					continue
				}
				s := amp * math.Sin(phases[k])
				ref[i] += s
				mic[i] += tone.shape(angle) * s
			}
		}
		input.Captures = append(input.Captures, measure.Capture{Angle: angle, WAV: measure.EncodeWAV(rate, mic, ref)})
	}
	return input
}
