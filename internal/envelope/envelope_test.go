package envelope

import (
	"math"
	"testing"
)

// 构造一个像素级栅格，绕过插读，直接验证连通规则。
func newTestRaster(nA, nF int, kinds []pixelKind) *raster {
	return &raster{
		nA: nA, nF: nF,
		a0: 0, a1: 360, l0: math.Log(100), l1: math.Log(10000),
		dA: 360 / float64(nA), dL: math.Log(100) / float64(nF),
		kind: kinds,
	}
}

// 点相触：两个同侧越界区只在角点斜向相对，4-邻接下必须保持两个连通域，
// 任何一个单独面积都达不到门槛。
func TestPointContactDoesNotMerge(t *testing.T) {
	// 3x3 栅格；两个 above 像素在对角 (0,0) 与 (1,1)，其余合格。
	kinds := []pixelKind{
		pxAbove, pxPass, pxPass,
		pxPass, pxAbove, pxPass,
		pxPass, pxPass, pxPass,
	}
	r := newTestRaster(3, 3, kinds)
	comps, _ := r.components()
	above := 0
	for _, c := range comps {
		if c.kind == pxAbove {
			above++
			if c.pixels != 1 {
				t.Fatalf("点相触的像素被并入同一连通域，像素数=%d", c.pixels)
			}
		}
	}
	if above != 2 {
		t.Fatalf("点相触应保留 2 个独立连通域，实际 %d", above)
	}
}

// 跨零度：同一类像素占据角度维的首行与末行，必须靠圆周回绕合并为一个域，
// 并标记 CrossesZero。
func TestSeamWrapsAndMerges(t *testing.T) {
	nA, nF := 4, 2
	kinds := make([]pixelKind, nA*nF)
	for i := range kinds {
		kinds[i] = pxPass
	}
	// 首行与末行同一频率列各放一个 above。
	kinds[0*nF+0] = pxAbove
	kinds[(nA-1)*nF+0] = pxAbove
	r := newTestRaster(nA, nF, kinds)
	comps, _ := r.components()
	var above []component
	for _, c := range comps {
		if c.kind == pxAbove {
			above = append(above, c)
		}
	}
	if len(above) != 1 {
		t.Fatalf("跨零度的两瓣应合并，实际得到 %d 个连通域", len(above))
	}
	if !above[0].wrap || above[0].pixels != 2 {
		t.Fatalf("合并后的连通域应标记 wrap 且含 2 像素，wrap=%v pixels=%d", above[0].wrap, above[0].pixels)
	}
}

// 未测区只与越界区角点斜触时不得接通；正交边相邻时才接通。
func TestUnmeasuredConnectsOnlyByEdge(t *testing.T) {
	nA, nF := 3, 3
	kinds := []pixelKind{
		pxAbove, pxPass, pxUnmeasured,
		pxPass, pxUnmeasured, pxPass,
		pxPass, pxPass, pxPass,
	}
	r := newTestRaster(nA, nF, kinds)
	comps, labels := r.components()
	var un component
	for _, c := range comps {
		if c.kind == pxUnmeasured {
			un = c
		}
	}
	var above []component
	for _, c := range comps {
		if c.kind == pxAbove {
			above = append(above, c)
		}
	}
	adjAbove, _ := adjacentAreas(r, labels, un, above, nil)
	if adjAbove != 0 {
		t.Fatalf("角点斜触不应被视为接通，接触面积=%v", adjAbove)
	}

	// 改成正交边相邻后应立即接通。
	kinds[0*nF+1] = pxUnmeasured // 与 (0,0) 的 above 共享一条边
	r = newTestRaster(nA, nF, kinds)
	comps, labels = r.components()
	un = component{}
	above = nil
	for _, c := range comps {
		switch c.kind {
		case pxUnmeasured:
			un = c
		case pxAbove:
			above = append(above, c)
		}
	}
	adjAbove, _ = adjacentAreas(r, labels, un, above, nil)
	if adjAbove <= 0 {
		t.Fatalf("正交边相邻的未测区应与越界区接通")
	}
}

// 整圆覆盖的跨零度域：行索引连续铺满全部角度行时，包围盒切分不得越界。
func TestFullCircleWrapRegionBounds(t *testing.T) {
	nA, nF := 6, 2
	kinds := make([]pixelKind, nA*nF)
	for i := range kinds {
		kinds[i] = pxAbove
	}
	r := newTestRaster(nA, nF, kinds)
	comps, _ := r.components()
	if len(comps) != 1 {
		t.Fatalf("整圆同类像素应合并为一个连通域，实际 %d 个", len(comps))
	}
	reg := r.toRegion(comps[0], "above", 0)
	if !reg.CrossesZero {
		t.Fatalf("整圆域应标记跨零度")
	}
	if reg.AngleMin != 0 || reg.AngleMax != 360 {
		t.Fatalf("整圆域包围盒应为 0→360，实际 %v→%v", reg.AngleMin, reg.AngleMax)
	}
	if len(reg.WrapLobes) != 1 || reg.WrapLobes[0] != [2]float64{0, 360} {
		t.Fatalf("整圆域应报告单个整圆瓣，实际 %v", reg.WrapLobes)
	}
}

// 三角形重心插读：规格断点落在实测单元内部时，断点两侧分别在各自的
// 规格三角形内取值，分段线性规则不被打穿。
func TestSpecInterpolationAcrossBreakpoint(t *testing.T) {
	spec := &surfaceGrid{
		angles: []float64{0, 45, 90},
		logf:   []float64{math.Log(100), math.Log(1000)},
		diag:   diagonalBack,
		// 0° 行上界 2，45°/90° 行上界 8：断点在 45°。
		upper: []float64{2, 2, 8, 8, 8, 8},
		lower: []float64{-8, -8, -8, -8, -8, -8},
	}
	// 断点左侧 22.5° 取两行中点，上界应为 5；断点右侧 67.5° 应为 8。
	mid := math.Log(math.Sqrt(100 * 1000))
	for _, tc := range []struct {
		angle float64
		want  float64
	}{
		{22.5, 5},
		{67.5, 8},
		{0, 2},
	} {
		upper, _, ok := spec.specAt(vertex{angle: tc.angle, logf: mid})
		if !ok || math.Abs(upper-tc.want) > 1e-9 {
			t.Fatalf("角度 %v 处上界插读=%v ok=%v，期望 %v", tc.angle, upper, ok, tc.want)
		}
	}
}

// 证据门控：四顶点可信但角距超限时单元无证据；任一顶点不可信时同样无证据。
func TestEvidenceGating(t *testing.T) {
	m := &measuredSurface{
		// 跨度依次为 20、180、100、60 度：只有首个单元在 30.5 度门限内。
		angles:  []float64{0, 20, 200, 300, 360},
		logf:    []float64{math.Log(100), math.Log(1000)},
		diag:    diagonalBack,
		values:  make([]float64, 10),
		trusted: []bool{true, true, true, true, true, true, true, true, true, true},
	}
	cells := buildMeasuredCells(m, 30.5, math.Log(100)+0.01)
	valid, gapFailed := 0, 0
	for _, c := range cells {
		if c.gapsValid {
			valid++
		} else {
			gapFailed++
		}
	}
	if valid != 1 || gapFailed != 3 {
		t.Fatalf("角距门限：期望 1 个有效、3 个超限，实际 valid=%d gapFailed=%d", valid, gapFailed)
	}

	// 让一个内部顶点（300° 行）不可信：它只属于已超限单元，唯一有效单元不受影响。
	m.trusted[6] = false
	cells = buildMeasuredCells(m, 30.5, math.Log(100)+0.01)
	trustedCells := 0
	for _, c := range cells {
		if c.allTrusted && c.gapsValid {
			trustedCells++
		}
	}
	if trustedCells != 1 {
		t.Fatalf("唯一有效单元应保持可信，实际可信单元 %d", trustedCells)
	}

	// 再让有效单元依赖的首行顶点不可信：可信单元归零。
	m.trusted[0] = false
	cells = buildMeasuredCells(m, 30.5, math.Log(100)+0.01)
	trustedCells = 0
	for _, c := range cells {
		if c.allTrusted && c.gapsValid {
			trustedCells++
		}
	}
	if trustedCells != 0 {
		t.Fatalf("顶点不可信后不应再有可信单元，实际 %d", trustedCells)
	}
}
