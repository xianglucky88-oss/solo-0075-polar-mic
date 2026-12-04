package envelope

import (
	"fmt"
	"math"
)

const (
	diagonalBack    = "back"    // 左下-右上（\）
	diagonalForward = "forward" // 左上-右下（/）
)

// DiagonalBack / DiagonalForward 是对外可用的对角线声明取值。
const (
	DiagonalBack    = diagonalBack
	DiagonalForward = diagonalForward
)

type vertex struct {
	angle float64 // 展开后的角度，允许超过 360
	logf  float64
}

type triangle struct {
	v               [3]vertex
	specUpper       [3]float64
	specLower       [3]float64
	measured        [3]float64
	measuredTrusted [3]bool
	hasMeasured     bool
	// 角度边跨度与对数频率边跨度，用于工单门限检查（取该三角形涉及的最大网格边）。
	angleSpan   float64
	logFreqSpan float64
	// 该三角形所属实测单元四顶点是否全部可信（整单元判定，三角形共享结论）。
	cellAllTrusted bool
	cellGapsValid  bool
}

type surfaceGrid struct {
	angles []float64 // 严格递增，最后一个可等于首角 +360
	logf   []float64 // 严格递增
	diag   string
	upper  []float64 // len = rows*cols，行优先：[iAngle][iFreq]
	lower  []float64
}

type measuredSurface struct {
	angles  []float64
	logf    []float64
	diag    string
	values  []float64
	trusted []bool
}

func logFreq(hz float64) float64 { return math.Log(hz) }

func normalizeAngle(a float64) float64 {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	return a
}

// checkAngles 校验圆周角度列：至少 3 个角；若末角等于首角+360 视为封口副本，
// 否则要求角列覆盖完整圆周（用于圆周连通）。
func checkAngles(angles []float64) ([]float64, bool, error) {
	if len(angles) < 3 {
		return nil, false, fmt.Errorf("角度列至少需要 3 个点")
	}
	seam := false
	out := append([]float64(nil), angles...)
	for i := 1; i < len(out); i++ {
		if out[i] <= out[i-1] {
			return nil, false, fmt.Errorf("角度列必须严格递增（含末角为首角+360 的封口写法）")
		}
	}
	if out[len(out)-1]-out[0] > 360+1e-9 {
		return nil, false, fmt.Errorf("角度列跨度不得超过 360°")
	}
	if math.Abs((out[len(out)-1]-out[0])-360) <= 1e-7 {
		seam = true
	}
	return out, seam, nil
}

func checkFreqs(freqs []float64) ([]float64, error) {
	if len(freqs) < 2 {
		return nil, fmt.Errorf("频率列至少需要 2 个点")
	}
	logs := make([]float64, len(freqs))
	for i, f := range freqs {
		if f <= 0 {
			return nil, fmt.Errorf("频率必须为正数")
		}
		logs[i] = logFreq(f)
		if i > 0 && logs[i] <= logs[i-1] {
			return nil, fmt.Errorf("频率列必须严格递增")
		}
	}
	return logs, nil
}

func checkDiagonal(d string) (string, error) {
	switch d {
	case diagonalBack, diagonalForward:
		return d, nil
	default:
		return "", fmt.Errorf("对角线声明必须是 %q 或 %q", diagonalBack, diagonalForward)
	}
}

func index(i, j, nFreq int) int { return i*nFreq + j }

func buildSpec(g SpecGrid) (*surfaceGrid, error) {
	angles, _, err := checkAngles(g.Angles)
	if err != nil {
		return nil, fmt.Errorf("规格表角度：%w", err)
	}
	logs, err := checkFreqs(g.Freqs)
	if err != nil {
		return nil, fmt.Errorf("规格表频率：%w", err)
	}
	diag, err := checkDiagonal(g.Diagonal)
	if err != nil {
		return nil, err
	}
	n := len(angles) * len(logs)
	if len(g.UpperDB) != n || len(g.LowerDB) != n {
		return nil, fmt.Errorf("规格上下界数据量应为 %d（角度数×频率数）", n)
	}
	for i := range g.UpperDB {
		if g.UpperDB[i] < g.LowerDB[i] {
			return nil, fmt.Errorf("上界不得低于下界（单元 %d）", i)
		}
	}
	return &surfaceGrid{angles: angles, logf: logs, diag: diag, upper: g.UpperDB, lower: g.LowerDB}, nil
}

func buildMeasured(g MeasuredGrid) (*measuredSurface, error) {
	angles, _, err := checkAngles(g.Angles)
	if err != nil {
		return nil, fmt.Errorf("实测角度：%w", err)
	}
	logs, err := checkFreqs(g.Freqs)
	if err != nil {
		return nil, fmt.Errorf("实测频率：%w", err)
	}
	diag, err := checkDiagonal(g.Diagonal)
	if err != nil {
		return nil, err
	}
	n := len(angles) * len(logs)
	if len(g.Values) != n {
		return nil, fmt.Errorf("实测数据量应为 %d（角度数×频率数）", n)
	}
	values := make([]float64, n)
	trusted := make([]bool, n)
	for i, v := range g.Values {
		values[i] = v.ValueDB
		trusted[i] = v.Trusted
	}
	return &measuredSurface{angles: angles, logf: logs, diag: diag, values: values, trusted: trusted}, nil
}
