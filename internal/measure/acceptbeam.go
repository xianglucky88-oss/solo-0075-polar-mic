package measure

// 半功率交角的区间约束：只使用有可信正下界的测得台位（同频零轴参考通过、
// 拾音可分辨且相干通过）。幅度上界台位、未激发台位与待查台位既不当作测得点，
// 也不允许跨过它们补点。交角以相邻台位的幅度区间给出角度上下界。

func relDB(point *NullPoint) *Interval {
	if point == nil || point.Status != statusMeasured || point.RelativeDB == nil {
		return nil
	}
	return point.RelativeDB
}

func interpolateAngle(a0, a1, db0, db1 float64) float64 {
	if db1 == db0 {
		return a0
	}
	return a0 + (a1-a0)*(halfPower-db0)/(db1-db0)
}

// bracketHalfPower 沿 direction（+1 右、-1 左）扫描，返回半功率交角的角度区间。
// 每个台位携带相对电平的置信区间 [L,U]（均 ≤ 0），逐段枚举 -3 dB 交点的可能位置。
func bracketHalfPower(points []NullPoint, maxGap, direction float64) *AngleInterval {
	n := len(points)
	if n < 2 {
		return nil
	}
	index := func(step int) int {
		return ((step*int(direction))%n + n) % n
	}
	angleAt := func(step int) float64 {
		a := Normalize(points[index(step)].Angle)
		if direction < 0 {
			// 左向扫描把角度展开为沿 360→0 方向递增的正向角（如 315°→45°）。
			if a > 0 {
				return 360 - a
			}
		}
		return a
	}
	// 相邻台位角距沿扫描方向单调递增，直接取相邻扫描角之差。
	gapAt := func(step int) float64 {
		return angleAt(step) - angleAt(step-1)
	}
	first := relDB(&points[0])
	if first == nil {
		return nil
	}
	previousAngle := 0.0
	previous := *first
	for step := 1; step < n; step++ {
		level := relDB(&points[index(step)])
		angle := angleAt(step)
		gap := gapAt(step)
		if gap > maxGap || level == nil {
			// 跨过缺口、未激发、待查或仅有上界的台位时不补点。
			return nil
		}
		var result AngleInterval
		switch {
		case previous.Upper <= halfPower:
			// 上一台位整个区间已在半功率以下：交点落在本段起点之前，
			// 最早只能定到本段起点。
			result = AngleInterval{Lower: previousAngle, Upper: angle}
		case previous.Lower > halfPower && level.Upper < halfPower:
			// 确定跨越且两侧区间均不覆盖半功率：用四条边界求最保守角度范围。
			result = AngleInterval{
				Lower: interpolateAngle(previousAngle, angle, previous.Lower, level.Upper),
				Upper: interpolateAngle(previousAngle, angle, previous.Upper, level.Lower),
			}
		case previous.Lower > halfPower && level.Lower <= halfPower && level.Upper >= halfPower:
			// 目标台位区间本身覆盖半功率：交点可能位于本段任意位置。
			result = AngleInterval{Lower: previousAngle, Upper: angle}
		default:
			// 本段整体仍高于半功率，继续向后扫描。
			previousAngle = angle
			previous = *level
			continue
		}
		if result.Lower > result.Upper {
			result.Lower, result.Upper = result.Upper, result.Lower
		}
		return &result
	}
	return nil
}

func halfPowerIntervals(points []NullPoint, maxGap float64) (left, right *AngleInterval) {
	if len(points) < 2 {
		return nil, nil
	}
	right = bracketHalfPower(points, maxGap, 1)
	leftRaw := bracketHalfPower(points, maxGap, -1)
	if leftRaw != nil {
		left = &AngleInterval{Lower: -leftRaw.Upper, Upper: -leftRaw.Lower}
	}
	return left, right
}
