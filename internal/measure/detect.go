package measure

// detection 是一个分析窗内在参考轨上识别出的窄带激励峰。
type detection struct {
	bin   int
	freq  float64
	power float64
}

// detectTones 在一窗参考谱中识别窄带激励：峰须不低于最强峰的 1/16 幅度，
// 且与已收峰间隔三格以上，避免把 Hann 旁瓣误认成已停发的激励。
func detectTones(spectrum []complex128, rate, size int) []detection {
	half := size / 2
	power := make([]float64, half+1)
	strongest := 0.0
	for b := 1; b < half; b++ {
		power[b] = square(spectrum[b])
		if power[b] > strongest {
			strongest = power[b]
		}
	}
	floor := strongest / 256
	if absolute := 1e-12 * float64(size) * float64(size); floor < absolute {
		floor = absolute
	}
	suppressed := make([]bool, half+1)
	var tones []detection
	for len(tones) < 6 {
		best, peak := -1, 0.0
		for b := 1; b < half; b++ {
			if suppressed[b] || power[b] < floor || power[b] <= peak {
				continue
			}
			// 仅收局部峰：停发边界的短突发主瓣虽宽，裙边单调下降不成峰。
			if power[b] < power[b-1] || power[b] <= power[b+1] {
				continue
			}
			best, peak = b, power[b]
		}
		if best < 0 {
			break
		}
		tones = append(tones, detection{bin: best, freq: refine(power, best) * float64(rate) / float64(size), power: peak})
		for d := best - 2; d <= best+2; d++ {
			if d >= 1 && d <= half {
				suppressed[d] = true
			}
		}
	}
	return tones
}

// refine 用三点抛物线插值估计峰的真实格位，降低频格量化对漂移判定的影响。
func refine(power []float64, b int) float64 {
	denominator := power[b-1] - 2*power[b] + power[b+1]
	if denominator <= 0 {
		return float64(b)
	}
	delta := 0.5 * (power[b-1] - power[b+1]) / denominator
	if delta > 0.5 {
		delta = 0.5
	} else if delta < -0.5 {
		delta = -0.5
	}
	return float64(b) + delta
}
