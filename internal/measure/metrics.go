package measure

func atAngle(points []Reading, target, maxGap float64) *float64 {
	angles := make([]float64, len(points))
	for i, point := range points {
		angles[i] = point.Angle
	}
	a, b, left, right := angleBrackets(angles, target)
	x, y := points[a].RelativeDB, points[b].RelativeDB
	if x == nil || y == nil || right-left > maxGap {
		return nil
	}
	if a == b {
		return x
	}
	result := *x + (*y-*x)*(target-left)/(right-left)
	return &result
}
func metrics(band *Band, maxGap float64) {
	if rear := atAngle(band.Points, 180, maxGap); rear != nil {
		v := -*rear
		band.FrontBack = &v
	}
	band.Width = beam(band.Points, maxGap)
}
