package envelope

import "math"

// measuredCell 是通过证据门控后的实测单元：四角数据、可信度与跨度门限结论。
type measuredCell struct {
	gridCell
	values      [4]float64 // 角位编码同 cellCorners
	trusted     [4]bool
	allTrusted  bool
	gapsValid   bool
	angleSpan   float64
	logFreqSpan float64
}

// buildMeasuredCells 枚举实测网格的全部单元并应用工单门限。
// 角距门限按角度差（度），频距门限按对数频率差；单元的四条边取最大跨度。
func buildMeasuredCells(m *measuredSurface, maxAngleGap, maxLogFreqGap float64) []measuredCell {
	nA, nF := len(m.angles), len(m.logf)
	cells := make([]measuredCell, 0, (nA-1)*(nF-1))
	for i := 0; i+1 < nA; i++ {
		for j := 0; j+1 < nF; j++ {
			c := gridCell{
				iA: i, iF: j,
				a0: m.angles[i], a1: m.angles[i+1],
				f0: m.logf[j], f1: m.logf[j+1],
			}
			mc := measuredCell{gridCell: c}
			ia1 := i + 1
			if ia1 == nA-1 && math.Abs((m.angles[nA-1]-m.angles[0])-360) <= 1e-7 {
				ia1 = 0 // 封口行取首行数据
			}
			idx := [4]int{
				index(i, j, nF),     // 0 左下
				index(i, j+1, nF),   // 1 右下
				index(ia1, j, nF),   // 2 左上
				index(ia1, j+1, nF), // 3 右上
			}
			mc.allTrusted = true
			for k, id := range idx {
				mc.values[k] = m.values[id]
				mc.trusted[k] = m.trusted[id]
				if !m.trusted[id] {
					mc.allTrusted = false
				}
			}
			mc.angleSpan = c.a1 - c.a0
			mc.logFreqSpan = c.f1 - c.f0
			mc.gapsValid = mc.angleSpan <= maxAngleGap+1e-9 && mc.logFreqSpan <= maxLogFreqGap+1e-9
			cells = append(cells, mc)
		}
	}
	return cells
}

// locate 在实测单元中定位点 p，返回所在单元（含证据门控结论）与重心坐标。
// 落在单元对角线上时两片结论相同，统一取第一片。
func locate(cells []measuredCell, diag string, p vertex) (measuredCell, [3]int, [3]float64, bool) {
	for _, mc := range cells {
		if p.angle < mc.a0-epsilon || p.angle > mc.a1+epsilon ||
			p.logf < mc.f0-epsilon || p.logf > mc.f1+epsilon {
			continue
		}
		corners := cellCorners(mc.gridCell)
		pieces := split(diag)
		for pi, pick := range pieces {
			t := triangle{}
			for k, pos := range pick {
				t.v[k] = corners[pos]
			}
			l0, l1, l2, inside := barycentric(&t, p)
			if inside {
				return mc, pick, [3]float64{l0, l1, l2}, true
			}
			_ = pi
		}
		// 数值边界兜底
		pick := pieces[0]
		t := triangle{}
		for k, pos := range pick {
			t.v[k] = corners[pos]
		}
		l0, l1, l2, _ := barycentric(&t, p)
		return mc, pick, [3]float64{l0, l1, l2}, true
	}
	return measuredCell{}, [3]int{}, [3]float64{}, false
}

// sample 在已通过证据门控的单元内做分段线性插读；门控未通过时返回无证据。
func (mc measuredCell) sample(pick [3]int, weights [3]float64) (float64, bool) {
	if !mc.allTrusted || !mc.gapsValid {
		return 0, false
	}
	out := 0.0
	for k, pos := range pick {
		out += weights[k] * mc.values[pos]
	}
	return out, true
}
