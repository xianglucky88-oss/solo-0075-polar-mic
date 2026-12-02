package measure

import "math"

func Normalize(angle float64) float64 {
	angle = math.Mod(angle, 360)
	if angle < 0 {
		angle += 360
	}
	return angle
}
func signed(angle float64) float64 {
	angle = Normalize(angle)
	if angle > 180 {
		return angle - 360
	}
	return angle
}
func angleBrackets(angles []float64, target float64) (left, right int, a, b float64) {
	for i, angle := range angles {
		if angle == target {
			return i, i, angle, angle
		}
		if angle > target {
			if i == 0 {
				return len(angles) - 1, 0, angles[len(angles)-1] - 360, angle
			}
			return i - 1, i, angles[i-1], angle
		}
	}
	return len(angles) - 1, 0, angles[len(angles)-1], angles[0] + 360
}
