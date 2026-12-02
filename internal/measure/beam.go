package measure

const halfPower = -3.010299956639812

func crossing(points []Reading, maxGap float64, direction int) *float64 {
	if points[0].RelativeDB == nil {
		return nil
	}
	previousAngle, previousDB := 0.0, *points[0].RelativeDB
	for step := 1; step < len(points); step++ {
		index := (step*direction + len(points)) % len(points)
		point := points[index]
		angle := point.Angle
		if direction < 0 {
			angle = 360 - angle
		}
		if angle > 180 || angle-previousAngle > maxGap || point.RelativeDB == nil {
			return nil
		}
		if *point.RelativeDB <= halfPower {
			cross := previousAngle + (angle-previousAngle)*(halfPower-previousDB)/(*point.RelativeDB-previousDB)
			cross *= float64(direction)
			return &cross
		}
		previousAngle, previousDB = angle, *point.RelativeDB
	}
	return nil
}
func beam(points []Reading, gap float64) Width {
	left, right := crossing(points, gap, -1), crossing(points, gap, 1)
	out := Width{Left: left, Right: right}
	if left != nil && right != nil {
		total := *right - *left
		out.Total = &total
	}
	return out
}
