package envelope

import "math"

const epsilon = 1e-10

// gridCell 描述一个由相邻角度行与相邻频率列围成的表格单元。
type gridCell struct {
	iA, iF         int // 左下角（小角、小频率）索引
	a0, a1, f0, f1 float64
}

// split 按声明的对角线把单元拆成两个三角形，返回顶点在单元四角中的取位：
// 角位编码 0=左下(a0,f0) 1=右下(a0,f1) 2=左上(a1,f0) 3=右上(a1,f1)。
func split(diag string) [2][3]int {
	if diag == diagonalBack {
		// 左下-右上（\）：(0,3,2) 与 (0,1,3)
		return [2][3]int{{0, 3, 2}, {0, 1, 3}}
	}
	// 左上-右下（/）：(0,1,2) 与 (1,3,2)
	return [2][3]int{{0, 1, 2}, {1, 3, 2}}
}

func cellCorners(c gridCell) [4]vertex {
	return [4]vertex{
		{angle: c.a0, logf: c.f0}, // 0 左下
		{angle: c.a0, logf: c.f1}, // 1 右下
		{angle: c.a1, logf: c.f0}, // 2 左上
		{angle: c.a1, logf: c.f1}, // 3 右上
	}
}

// barycentric 返回点 p 相对三角形的重心坐标 (l0,l1,l2)，以及点是否在三角形内
// （含边界，带数值容差）。
func barycentric(t *triangle, p vertex) (l0, l1, l2 float64, inside bool) {
	a, b, c := t.v[0], t.v[1], t.v[2]
	den := (b.logf-c.logf)*(a.angle-c.angle) + (c.angle-b.angle)*(a.logf-c.logf)
	if math.Abs(den) < epsilon {
		return 0, 0, 0, false
	}
	l0 = ((b.logf-c.logf)*(p.angle-c.angle) + (c.angle-b.angle)*(p.logf-c.logf)) / den
	l1 = ((c.logf-a.logf)*(p.angle-c.angle) + (a.angle-c.angle)*(p.logf-c.logf)) / den
	l2 = 1 - l0 - l1
	return l0, l1, l2, l0 >= -epsilon && l1 >= -epsilon && l2 >= -epsilon
}

func interp(t *triangle, vals [3]float64, l0, l1, l2 float64) float64 {
	return l0*vals[0] + l1*vals[1] + l2*vals[2]
}

// findCell 在展开的网格列中找到包含角度 a（已展开）与对数频率 lf 的单元索引。
// 角度按圆周处理；找不到（落在频率范围外）时返回 false。
func findCell(angles, logf []float64, a, lf float64) (gridCell, bool) {
	if lf < logf[0]-epsilon || lf > logf[len(logf)-1]+epsilon {
		return gridCell{}, false
	}
	iF := -1
	for j := 0; j+1 < len(logf); j++ {
		if lf >= logf[j]-epsilon && lf <= logf[j+1]+epsilon {
			iF = j
			break
		}
	}
	if iF < 0 {
		return gridCell{}, false
	}
	span := angles[len(angles)-1] - angles[0]
	aa := a
	if aa < angles[0]-epsilon {
		aa += 360
	}
	if aa > angles[len(angles)-1]+epsilon {
		aa -= 360
	}
	iA := -1
	for i := 0; i+1 < len(angles); i++ {
		if aa >= angles[i]-epsilon && aa <= angles[i+1]+epsilon {
			iA = i
			break
		}
	}
	if iA < 0 {
		// 圆周网格在封口写法之外理论上覆盖整圆；保险起见回退到最近边。
		if math.Abs(span-360) <= 1e-7 {
			iA = 0
		} else {
			return gridCell{}, false
		}
	}
	return gridCell{
		iA: iA, iF: iF,
		a0: angles[iA], a1: angles[iA+1],
		f0: logf[iF], f1: logf[iF+1],
	}, true
}

// specAt 在规格表面插读点 p 的上下界。规格断点天然落在实测单元内部时，
// 两侧分别在各自规格三角形内插读，因此断点两侧的分段线性规则自动保持。
func (s *surfaceGrid) specAt(p vertex) (upper, lower float64, ok bool) {
	cell, found := findCell(s.angles, s.logf, p.angle, p.logf)
	if !found {
		return 0, 0, false
	}
	corners := cellCorners(cell)
	nF := len(s.logf)
	for _, pick := range split(s.diag) {
		t := triangle{}
		for k, pos := range pick {
			c := corners[pos]
			t.v[k] = c
			ia := wrapAngleIndex(cell.iA, c.angle, s.angles)
			jf := nearestFreqIndex(s.logf, c.logf)
			t.specUpper[k] = s.upper[index(ia, jf, nF)]
			t.specLower[k] = s.lower[index(ia, jf, nF)]
		}
		l0, l1, l2, inside := barycentric(&t, p)
		if inside {
			return interp(&t, t.specUpper, l0, l1, l2),
				interp(&t, t.specLower, l0, l1, l2), true
		}
	}
	// 对角线边界上的点：取第一个三角形（两片共享对角线顶点，结果一致）。
	t := triangle{}
	pick := split(s.diag)[0]
	for k, pos := range pick {
		t.v[k] = corners[pos]
	}
	l0, l1, l2, _ := barycentric(&t, p)
	return interp(&t, t.specUpper, l0, l1, l2), interp(&t, t.specLower, l0, l1, l2), true
}

func wrapAngleIndex(iA int, angle float64, angles []float64) int {
	if iA+1 < len(angles) {
		if math.Abs(angle-angles[iA+1]) < 1e-7 {
			return iA + 1
		}
		return iA
	}
	// 封口单元的上行等价于首行。
	if math.Abs(angle-(angles[0]+360)) < 1e-7 || math.Abs(angle-angles[0]) < 1e-7 {
		return 0
	}
	return iA
}

func nearestFreqIndex(logf []float64, target float64) int {
	best, bestDelta := 0, math.Abs(logf[0]-target)
	for i, v := range logf[1:] {
		if d := math.Abs(v - target); d < bestDelta {
			best, bestDelta = i+1, d
		}
	}
	return best
}
