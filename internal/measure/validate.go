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
	if len(input.Excitations) > 0 {
		return validateExcitations(input.Excitations)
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

// validateExcitations 校验双激励工单：恰好两路，起始区间、漂移与容差均在物理可行范围。
func validateExcitations(list []Excitation) error {
	if len(list) != 2 {
		return fmt.Errorf("双激励工单须恰好提供 2 路激励")
	}
	seen := make(map[string]bool, len(list))
	for _, e := range list {
		if e.Name == "" {
			return fmt.Errorf("每路激励须命名")
		}
		if seen[e.Name] {
			return fmt.Errorf("激励名称重复：%s", e.Name)
		}
		seen[e.Name] = true
		if e.StartMin < 20 || e.StartMax > 40000 || e.StartMin >= e.StartMax {
			return fmt.Errorf("激励 %s 的起始频率区间须在 20 至 40000 Hz 内且下限小于上限", e.Name)
		}
		if e.MaxDrift <= 0 || e.MaxDrift > 20000 {
			return fmt.Errorf("激励 %s 的单位时间最大漂移应在 0 至 20000 Hz/s", e.Name)
		}
		if e.Target < 20 || e.Target > 40000 {
			return fmt.Errorf("激励 %s 的目标频率须在 20 至 40000 Hz", e.Name)
		}
		if e.Tolerance <= 0 || e.Tolerance > 5000 {
			return fmt.Errorf("激励 %s 的目标频率容差应在 0 至 5000 Hz", e.Name)
		}
	}
	return nil
}
