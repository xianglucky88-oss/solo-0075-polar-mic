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
	if len(input.Frequencies) < 1 || len(input.Frequencies) > 12 {
		return fmt.Errorf("需提供 1 至 12 个频点")
	}
	for i, hz := range input.Frequencies {
		if hz < 20 || hz > 40000 || (i > 0 && hz <= input.Frequencies[i-1]) {
			return fmt.Errorf("频点必须严格递增且在 20 至 40000 Hz")
		}
	}
	if input.Timing != nil {
		if err := validateTiming(input.Timing); err != nil {
			return err
		}
	}
	return nil
}

func validateTiming(spec *TimingSpec) error {
	if spec.PhaseToleranceDeg <= 0 || spec.PhaseToleranceDeg > 180 {
		return fmt.Errorf("每频相位误差须在 0 到 180 度之间")
	}
	if spec.DelayToleranceSec <= 0 {
		return fmt.Errorf("相邻站延迟差容差须为正值")
	}
	if spec.MaxGapDeg < 5 || spec.MaxGapDeg > 360 {
		return fmt.Errorf("授时最大跨角须在 5° 到 360° 之间")
	}
	if spec.MarkerWindowSec < 0 {
		return fmt.Errorf("起始标记允许窗口不能为负")
	}
	return nil
}
