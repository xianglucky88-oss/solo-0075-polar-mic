package envelope

import (
	"fmt"
	"sort"
)

type pixelKind int

const (
	pxUnmeasured pixelKind = iota // 未测（含证据门控未通过与无单元覆盖）
	pxPass                        // 在界内
	pxAbove                       // 已确认高出上界
	pxBelow                       // 已确认低过下界
)

type raster struct {
	nA, nF int
	a0, a1 float64 // 合同角度范围（可能跨越 360，采用展开坐标）
	l0, l1 float64 // 合同对数频率范围
	dA, dL float64
	kind   []pixelKind
}

// buildRaster 在合同角频矩形上建立确定性细栅，逐像素中心按相同的
// 三角形分段线性规则插读规格与实测并分类。
func buildRaster(in Input, spec *surfaceGrid, cells []measuredCell, nAimA, nAimF int) (*raster, error) {
	c := in.Contract
	a0 := c.AngleMin
	a1 := c.AngleMax
	if a1 <= a0 {
		return nil, fmt.Errorf("合同角度范围必须为正且不超过 360°")
	}
	if a1-a0 > 360+1e-9 {
		return nil, fmt.Errorf("合同角度跨度不得超过 360°")
	}
	l0 := logFreq(c.FreqMin)
	l1 := logFreq(c.FreqMax)
	if l1 <= l0 {
		return nil, fmt.Errorf("合同频率范围必须为正")
	}
	nA := nAimA
	nF := nAimF
	if nA <= 0 {
		nA = 360
	}
	if nF <= 0 {
		nF = 240
	}
	// 控制总像素规模，保持两轴比例大致均衡。
	for nA*nF > 240000 && (nA > 40 || nF > 40) {
		if nA > nF {
			nA = nA * 3 / 4
		} else {
			nF = nF * 3 / 4
		}
	}
	r := &raster{
		nA: nA, nF: nF, a0: a0, a1: a1, l0: l0, l1: l1,
		dA:   (a1 - a0) / float64(nA),
		dL:   (l1 - l0) / float64(nF),
		kind: make([]pixelKind, nA*nF),
	}
	for i := 0; i < nA; i++ {
		angle := a0 + (float64(i)+0.5)*r.dA
		for j := 0; j < nF; j++ {
			lf := l0 + (float64(j)+0.5)*r.dL
			p := vertex{angle: angle, logf: lf}
			upper, lower, specOK := spec.specAt(p)
			if !specOK {
				// 合同范围超出规格表覆盖：不能形成结论。
				r.kind[i*nF+j] = pxUnmeasured
				continue
			}
			mc, pick, weights, found := locate(cells, in.Measured.Diagonal, p)
			if !found {
				r.kind[i*nF+j] = pxUnmeasured
				continue
			}
			value, evidence := mc.sample(pick, weights)
			if !evidence {
				r.kind[i*nF+j] = pxUnmeasured
				continue
			}
			switch {
			case value > upper+epsilon:
				r.kind[i*nF+j] = pxAbove
			case value < lower-epsilon:
				r.kind[i*nF+j] = pxBelow
			default:
				r.kind[i*nF+j] = pxPass
			}
		}
	}
	return r, nil
}

func (r *raster) at(i, j int) pixelKind {
	// 角度维按圆周回绕：过零度的相邻像素互为邻居。
	i = ((i % r.nA) + r.nA) % r.nA
	if j < 0 || j >= r.nF {
		return -1
	}
	return r.kind[i*r.nF+j]
}

// component 是一个 4-邻接连通域（仅点相触不会合并；圆周回绕使跨零度合并）。
type component struct {
	root       int
	kind       pixelKind
	pixels     int
	iMin, iMax int
	jMin, jMax int
	wrap       bool  // 出现过角度维回绕邻居，即跨零度
	rows       []int // 该域覆盖的全部角度行索引（已去重、排序）
}

type unionFind struct{ parent []int }

func newUnionFind(n int) *unionFind {
	u := &unionFind{parent: make([]int, n)}
	for i := range u.parent {
		u.parent[i] = i
	}
	return u
}
func (u *unionFind) find(x int) int {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}
func (u *unionFind) union(a, b int) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u.parent[rb] = ra
	}
}

// components 按像素类别分别求 4-邻接连通域，并返回每个非合格像素的
// 连通域根标号（合格像素为 -1），供精确的域归属与邻接判断使用。
func (r *raster) components() ([]component, []int) {
	uf := newUnionFind(r.nA * r.nF)
	wrap := make([]bool, r.nA*r.nF)
	for i := 0; i < r.nA; i++ {
		for j := 0; j < r.nF; j++ {
			k := r.kind[i*r.nF+j]
			if k == pxPass {
				continue
			}
			// 右邻居
			if j+1 < r.nF && r.kind[i*r.nF+(j+1)] == k {
				uf.union(i*r.nF+j, i*r.nF+(j+1))
			}
			// 下一行邻居（角度维，含圆周回绕）
			ni := (i + 1) % r.nA
			if r.kind[ni*r.nF+j] == k {
				uf.union(i*r.nF+j, ni*r.nF+j)
				if ni == 0 {
					wrap[i*r.nF+j] = true
				}
			}
		}
	}
	labels := make([]int, r.nA*r.nF)
	for idx, k := range r.kind {
		if k == pxPass {
			labels[idx] = -1
			continue
		}
		labels[idx] = uf.find(idx)
	}
	groups := map[int]*component{}
	rowSeen := map[int]map[int]bool{}
	order := []int{}
	for i := 0; i < r.nA; i++ {
		for j := 0; j < r.nF; j++ {
			k := r.kind[i*r.nF+j]
			if k == pxPass {
				continue
			}
			root := labels[i*r.nF+j]
			c, ok := groups[root]
			if !ok {
				c = &component{root: root, kind: k, iMin: i, iMax: i, jMin: j, jMax: j}
				groups[root] = c
				order = append(order, root)
			}
			c.pixels++
			if i < c.iMin {
				c.iMin = i
			}
			if i > c.iMax {
				c.iMax = i
			}
			if j < c.jMin {
				c.jMin = j
			}
			if j > c.jMax {
				c.jMax = j
			}
			if wrap[i*r.nF+j] {
				c.wrap = true
			}
			if rowSeen[root] == nil {
				rowSeen[root] = map[int]bool{}
			}
			if !rowSeen[root][i] {
				rowSeen[root][i] = true
				c.rows = append(c.rows, i)
			}
		}
	}
	out := make([]component, 0, len(order))
	for _, root := range order {
		c := *groups[root]
		sort.Ints(c.rows)
		out = append(out, c)
	}
	return out, labels
}

// rootOf 返回像素的连通域根标号，角度维按圆周回绕。
func (r *raster) rootOf(labels []int, i, j int) int {
	if j < 0 || j >= r.nF {
		return -1
	}
	i = ((i % r.nA) + r.nA) % r.nA
	return labels[i*r.nF+j]
}

func (r *raster) pixelArea() float64 { return r.dA * r.dL }

func (r *raster) angleAt(i int) float64 { return r.a0 + (float64(i)+0.5)*r.dA }
func (r *raster) logfAt(j int) float64  { return r.l0 + (float64(j)+0.5)*r.dL }
