package measure

import (
	"fmt"
	"sort"
)

type direction struct {
	index int
	angle float64
}

func order(input Input) ([]direction, error) {
	if len(input.Captures) < 3 || len(input.Captures) > 24 {
		return nil, fmt.Errorf("需提供 3 至 24 个方位")
	}
	points := make([]direction, len(input.Captures))
	for i, sample := range input.Captures {
		if sample.Angle < -360 || sample.Angle > 360 {
			return nil, fmt.Errorf("方位必须位于 -360° 到 360°")
		}
		points[i] = direction{i, Normalize(sample.Angle)}
	}
	sort.Slice(points, func(i, j int) bool { return points[i].angle < points[j].angle })
	if points[0].angle != 0 {
		return nil, fmt.Errorf("缺少 0° 轴向录音")
	}
	for i := 1; i < len(points); i++ {
		if points[i].angle-points[i-1].angle < 0.001 {
			return nil, fmt.Errorf("记录角度重复或过近")
		}
	}
	return points, nil
}
