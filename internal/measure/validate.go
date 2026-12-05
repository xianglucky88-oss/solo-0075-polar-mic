package measure

import "fmt"

func validate(input Input) error {
	if input.FFT < 128 || input.FFT > 4096 || (input.FFT&(input.FFT-1)) != 0 {
		return fmt.Errorf("窗长须为 128 至 4096 的二次幂")
	}
	if input.MinimumCoherence < 0 || input.MinimumCoherence > 1 {
		return fmt.Errorf("相干门限应在 0 到 1 之间")
	}
	if input.MaxGap < 5 || input.MaxGap > 180 {
		return fmt.Errorf("最大插值角距应在 5° 到 180° 之间")
	}
	if input.TimingTolerance < 0 || input.TimingTolerance > 2 {
		return fmt.Errorf("对时误差应在 0 到 2 ms 之间")
	}
	if input.PhaseTolerance <= 0 || input.PhaseTolerance > 180 {
		return fmt.Errorf("相位误差应在 0° 到 180° 之间")
	}
	if input.AmplitudeTolerance <= 0 || input.AmplitudeTolerance > 24 {
		return fmt.Errorf("幅值误差应在 0 到 24 dB 之间")
	}
	if len(input.Frequencies) < 1 || len(input.Frequencies) > 12 {
		return fmt.Errorf("需提供 1 至 12 个频点")
	}
	for i, hz := range input.Frequencies {
		if hz < 20 || hz > 40000 || (i > 0 && hz <= input.Frequencies[i-1]) {
			return fmt.Errorf("频点必须严格递增且在 20 至 40000 Hz")
		}
	}
	return nil
}
