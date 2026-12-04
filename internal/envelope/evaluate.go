package envelope

import (
	"fmt"
	"math"
	"sort"
)

// Evaluate 执行一次完整验收，返回分区统计与合格/不合格/待测结论。
func Evaluate(in Input) (*Report, error) {
	if in.MaxAngleGap <= 0 || in.MaxLogFreqGap <= 0 {
		return nil, fmt.Errorf("角距与对数频率距门限必须为正数")
	}
	if in.Contract.AreaThreshold < 0 {
		return nil, fmt.Errorf("越界面积门槛不得为负")
	}
	spec, err := buildSpec(in.Spec)
	if err != nil {
		return nil, err
	}
	measured, err := buildMeasured(in.Measured)
	if err != nil {
		return nil, err
	}
	cells := buildMeasuredCells(measured, in.MaxAngleGap, in.MaxLogFreqGap)
	r, err := buildRaster(in, spec, cells, in.RasterAnglePx, in.RasterLogFreqPx)
	if err != nil {
		return nil, err
	}
	comps, labels := r.components()
	rep := &Report{
		Unit:      "degree * ln(Hz)",
		Threshold: in.Contract.AreaThreshold,
	}
	rep.Raster.AngleCells = r.nA
	rep.Raster.LogFreqCells = r.nF
	rep.Raster.AngleStepDeg = r.dA
	rep.Raster.LogFreqStep = r.dL

	contractArea := (r.a1 - r.a0) * (r.l1 - r.l0)
	rep.Coverage.ContractArea = contractArea
	pxArea := r.pixelArea()

	// 先汇总面积与覆盖情况。
	var aboveComps, belowComps, unmeasuredComps []component
	coveredPixels := 0
	for _, c := range comps {
		switch c.kind {
		case pxAbove:
			aboveComps = append(aboveComps, c)
		case pxBelow:
			belowComps = append(belowComps, c)
		case pxUnmeasured:
			unmeasuredComps = append(unmeasuredComps, c)
		}
	}
	for i := 0; i < r.nA; i++ {
		for j := 0; j < r.nF; j++ {
			if r.kind[i*r.nF+j] != pxUnmeasured {
				coveredPixels++
			}
		}
	}
	rep.Coverage.CoveredArea = float64(coveredPixels) * pxArea
	rep.Coverage.UnmeasuredArea = contractArea - rep.Coverage.CoveredArea

	// 已确认越界区域：同侧连续区面积达到门槛即不合格（点相触不合并、跨零度已合并）。
	failAbove, failBelow := false, false
	for _, c := range aboveComps {
		reg := r.toRegion(c, "above", in.Contract.AreaThreshold)
		if reg.AreaReaches {
			failAbove = true
		}
		rep.Regions = append(rep.Regions, reg)
	}
	for _, c := range belowComps {
		reg := r.toRegion(c, "below", in.Contract.AreaThreshold)
		if reg.AreaReaches {
			failBelow = true
		}
		rep.Regions = append(rep.Regions, reg)
	}

	// 未测区：每个都当成可能与相邻同侧越界区接通；接通后面积可能达门槛则待测。
	pending := false
	for _, c := range unmeasuredComps {
		reg := r.toRegion(c, "unmeasured", in.Contract.AreaThreshold)
		adjAbove, adjBelow := adjacentAreas(r, labels, c, aboveComps, belowComps)
		if adjAbove > 0 {
			reg.TouchesAbove = true
			reg.CombinedAbove = reg.Area + adjAbove
			if reg.CombinedAbove >= in.Contract.AreaThreshold {
				pending = true
			}
		}
		if adjBelow > 0 {
			reg.TouchesBelow = true
			reg.CombinedBelow = reg.Area + adjBelow
			if reg.CombinedBelow >= in.Contract.AreaThreshold {
				pending = true
			}
		}
		rep.Regions = append(rep.Regions, reg)
	}

	sort.SliceStable(rep.Regions, func(i, j int) bool {
		if rep.Regions[i].Kind != rep.Regions[j].Kind {
			return rep.Regions[i].Kind < rep.Regions[j].Kind
		}
		return rep.Regions[i].Area > rep.Regions[j].Area
	})

	switch {
	case failAbove || failBelow:
		rep.Verdict = "fail"
		rep.Reason = failReason(failAbove, failBelow)
	case pending:
		rep.Verdict = "pending"
		rep.Reason = "未测区可能与相邻同侧越界区接通并达到合同面积门槛，需补测"
	case rep.Coverage.UnmeasuredArea > pxArea:
		rep.Verdict = "pending"
		rep.Reason = "合同范围内存在未测区域，证据覆盖不足以签合格"
	default:
		rep.Verdict = "pass"
		rep.Reason = "证据覆盖区内无达到合同面积门槛的同侧连续越界区"
	}
	return rep, nil
}

func failReason(above, below bool) string {
	switch {
	case above && below:
		return "高出上界与低过下界均存在达到合同面积门槛的连续越界区"
	case above:
		return "存在高出上界且面积达到合同门槛的连续越界区"
	default:
		return "存在低过下界且面积达到合同门槛的连续越界区"
	}
}

// adjacentAreas 求与指定未测连通域 4-邻接的同侧越界连通域面积合计（分别统计）。
// 角度维按圆周回绕，保证过零度的接触也被计入。
func adjacentAreas(r *raster, labels []int, un component, above, below []component) (float64, float64) {
	pxArea := r.pixelArea()
	touchedAbove := map[int]bool{}
	touchedBelow := map[int]bool{}
	for i := 0; i < r.nA; i++ {
		for j := 0; j < r.nF; j++ {
			if r.rootOf(labels, i, j) != un.root {
				continue
			}
			for _, nb := range [4][2]int{{i - 1, j}, {i + 1, j}, {i, j - 1}, {i, j + 1}} {
				root := r.rootOf(labels, nb[0], nb[1])
				if root < 0 {
					continue
				}
				switch r.kind[root] {
				case pxAbove:
					touchedAbove[root] = true
				case pxBelow:
					touchedBelow[root] = true
				}
			}
		}
	}
	sumArea := func(touched map[int]bool, comps []component) float64 {
		total := 0.0
		for _, c := range comps {
			if touched[c.root] {
				total += float64(c.pixels) * pxArea
			}
		}
		return total
	}
	return sumArea(touchedAbove, above), sumArea(touchedBelow, below)
}

func (r *raster) toRegion(c component, kind string, threshold float64) Region {
	pxArea := r.pixelArea()
	area := float64(c.pixels) * pxArea
	aMin := r.angleAt(c.iMin) - r.dA/2
	aMax := r.angleAt(c.iMax) + r.dA/2
	var lobes [][2]float64
	if c.wrap && len(c.rows) >= 2 {
		// 找行索引的回绕断点：前段靠近合同角起点（0° 瓣），后段靠近 360° 瓣。
		// 若行索引连续覆盖全部角度行，说明该域铺满整圆，按单瓣整圆报告。
		gapAt := -1
		for k := 1; k < len(c.rows); k++ {
			if c.rows[k] != c.rows[k-1]+1 {
				gapAt = k
				break
			}
		}
		switch {
		case gapAt < 0 && len(c.rows) == r.nA:
			lobes = [][2]float64{{r.a0, r.a1}}
			aMin, aMax = r.a0, r.a1
		case gapAt > 0:
			low := [2]float64{r.angleAt(c.rows[0]) - r.dA/2, r.angleAt(c.rows[gapAt-1]) + r.dA/2}
			high := [2]float64{r.angleAt(c.rows[gapAt]) - r.dA/2, r.angleAt(c.rows[len(c.rows)-1]) + r.dA/2}
			lobes = [][2]float64{low, high}
			// 跨零度域的整体包围盒按圆周报告：起点取高角瓣，终点取低角瓣。
			aMin, aMax = high[0], low[1]
		}
	}
	fMin := math.Exp(r.logfAt(c.jMin) - r.dL/2)
	fMax := math.Exp(r.logfAt(c.jMax) + r.dL/2)
	return Region{
		Kind:        kind,
		Area:        area,
		AreaReaches: area >= threshold,
		AngleMin:    aMin,
		AngleMax:    aMax,
		FreqMin:     fMin,
		FreqMax:     fMax,
		CrossesZero: c.wrap,
		WrapLobes:   lobes,
	}
}
