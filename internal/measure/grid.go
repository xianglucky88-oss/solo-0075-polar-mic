package measure

import (
	"fmt"
	"sort"
)

// direction is one signed turntable azimuth together with every take recorded
// at it. Several takes of the same direction are combined later.
type direction struct {
	angle float64
	takes []int
}

// order sorts the captures onto the turntable grid. Repeated angles are legal
// and belong to the same direction; they are not an error.
func order(input Input) ([]direction, error) {
	if len(input.Captures) < 3 || len(input.Captures) > 96 {
		return nil, fmt.Errorf("需提供 3 至 96 条录音")
	}
	points := make([]direction, len(input.Captures))
	for i, sample := range input.Captures {
		if sample.Angle < -360 || sample.Angle > 360 {
			return nil, fmt.Errorf("方位必须位于 -360° 到 360°")
		}
		points[i] = direction{angle: Normalize(sample.Angle), takes: []int{i}}
	}
	sort.Slice(points, func(i, j int) bool { return points[i].angle < points[j].angle })
	grid := points[:0]
	for _, point := range points {
		if last := len(grid) - 1; last >= 0 && point.angle-grid[last].angle < 0.001 {
			grid[last].takes = append(grid[last].takes, point.takes...)
			continue
		}
		grid = append(grid, point)
	}
	if grid[0].angle != 0 {
		return nil, fmt.Errorf("缺少 0° 轴向录音")
	}
	if len(grid) < 3 || len(grid) > 24 {
		return nil, fmt.Errorf("需提供 3 至 24 个方位")
	}
	for _, point := range grid {
		sort.Ints(point.takes)
	}
	return grid, nil
}
