package product

import (
	"math"

	"local/polar-mic/internal/envelope"
)

// 固定的样本频率列（Hz）：对数频率等距，便于面积手算。
var sampleFreqs = []float64{100, 1000, 10000}

// sampleLogSpan 是 100→10000 的对数频率跨度，整频段条带面积按它计算。
func sampleLogSpan() float64 { return math.Log(10000.0 / 100.0) }

// grid 描述一个频率无关样本网格的构造参数。
type grid struct {
	angles    []float64
	diagonal  string
	upperAt   func(angle float64) float64
	lowerAt   func(angle float64) float64
	measureAt func(angle float64) float64
	trustedAt func(angle float64) bool
}

func buildSpec(g grid) envelope.SpecGrid {
	nA, nF := len(g.angles), len(sampleFreqs)
	upper, lower := make([]float64, nA*nF), make([]float64, nA*nF)
	for i, a := range g.angles {
		for j := range sampleFreqs {
			// 与频率无关的分段常数表面，仍按相同的三角形规则插读。
			upper[i*nF+j] = g.upperAt(a)
			lower[i*nF+j] = g.lowerAt(a)
		}
	}
	return envelope.SpecGrid{Angles: g.angles, Freqs: sampleFreqs, Diagonal: g.diagonal, UpperDB: upper, LowerDB: lower}
}

func buildMeasured(g grid) envelope.MeasuredGrid {
	nA, nF := len(g.angles), len(sampleFreqs)
	values := make([]envelope.MeasuredValue, nA*nF)
	for i, a := range g.angles {
		for j := range sampleFreqs {
			values[i*nF+j] = envelope.MeasuredValue{ValueDB: g.measureAt(a), Trusted: g.trustedAt(a)}
		}
	}
	return envelope.MeasuredGrid{Angles: g.angles, Freqs: sampleFreqs, Diagonal: g.diagonal, Values: values}
}

func constant(v float64) func(float64) float64 { return func(float64) float64 { return v } }
func allTrusted(float64) bool                  { return true }

// AcceptanceSample 导出内置复查样本，供离线核对与外部集成使用。
func AcceptanceSample(scene string) envelope.Input { return acceptanceSample(scene) }

// acceptanceSample 返回内置复查样本。
//
// breakpoint：规格断点（45° 处上界台阶 2→4）落在实测单元（30°→60°）内部；
// 实测整片高出上界但面积未达门槛，与紧邻的缺口未测区接通后可达门槛 → 待测。
// seam：高出区跨过零度，零度两侧的两瓣必须合并为一个连续区，合并后达标 → 不合格。
// corner：左高（高出上界）右低（低过下界）两块越界仅在一个角点斜向相触，
// 不同侧且不共边，4-邻接下不合并，各自不达标且全覆盖 → 合格。
// below：低过下界区独立成片且面积达标 → 不合格，与高出上界通道分开统计。
// clean：全覆盖且全部在界内 → 合格。
func acceptanceSample(scene string) envelope.Input {
	base := func() envelope.Input {
		return envelope.Input{
			MaxAngleGap:   30.5,
			MaxLogFreqGap: math.Log(100) + 0.01,
			Contract: envelope.Contract{
				AngleMin: 0, AngleMax: 360,
				FreqMin: 100, FreqMax: 10000,
			},
			RasterAnglePx:   360,
			RasterLogFreqPx: 120,
		}
	}
	switch scene {
	case "breakpoint":
		in := base()
		// 门槛：实测越界区约 90° 宽不达标，与 270° 未测区接通后 360° 达标。
		in.Contract.AreaThreshold = 180 * sampleLogSpan()
		// 规格表在 45° 有断点：上界由 2 台阶到 4；实测网格没有 45° 列，
		// 断点必然落在实测 30°→60° 单元内部。360° 行与 0° 行保持圆周一致。
		in.Spec = buildSpec(grid{
			angles:   []float64{0, 45, 90, 180, 270, 360},
			diagonal: envelope.DiagonalBack,
			upperAt: func(a float64) float64 {
				if a > 0 && a >= 45 && a < 360 {
					return 4
				}
				return 2
			},
			lowerAt: constant(-8),
		})
		// 60°→330° 角距 270° 超限：中间整片成为未测区，与两侧越界区边相邻。
		in.Measured = buildMeasured(grid{
			angles:    []float64{0, 30, 60, 330, 360},
			diagonal:  envelope.DiagonalBack,
			measureAt: constant(5), // 高于断点两侧的全部上界
			trustedAt: allTrusted,
		})
		return in
	case "seam":
		in := base()
		// 30° 等距网格全覆盖（相邻角距不超过工单门限 30.5°）。
		// 单瓣约 15° 宽不达标，跨零度合并约 30° 后达标。
		in.Contract.AreaThreshold = 25 * sampleLogSpan()
		seamAngles := []float64{0, 30, 60, 90, 120, 150, 180, 210, 240, 270, 300, 330, 360}
		in.Spec = buildSpec(grid{
			angles:   seamAngles,
			diagonal: envelope.DiagonalForward,
			upperAt:  constant(2),
			lowerAt:  constant(-8),
		})
		// 0°/360° 与 330° 高出，向 30°/300° 方向回落到界内，
		// 两瓣只在零度处相接，必须靠圆周回绕才合并；其余角度全部在界内。
		in.Measured = buildMeasured(grid{
			angles:   seamAngles,
			diagonal: envelope.DiagonalForward,
			measureAt: func(a float64) float64 {
				switch a {
				case 0, 330, 360:
					return 5
				default:
					return 0
				}
			},
			trustedAt: allTrusted,
		})
		return in
	case "corner":
		in := base()
		in.Contract.AreaThreshold = 200
		cornerAngles := []float64{0, 30, 60, 90, 120, 150, 180, 210, 240, 270, 300, 330, 360}
		// 对称规格：上界 +2、下界 -2。
		in.Spec = buildSpec(grid{
			angles:   cornerAngles,
			diagonal: envelope.DiagonalBack,
			upperAt:  constant(2),
			lowerAt:  constant(-2),
		})
		// 左高右低、仅角点接触：
		//   高出区由 (30°,100Hz)=+5 产生，收缩在单元 (0→30°)×(100→1000Hz)；
		//   低过区由 (60°,1000Hz)=-5 产生，收缩在对角单元 (30→60°)×(1000→10000Hz)。
		// 两个单元在角度、频率方向都错开，只共享角点 (30°,1000Hz)；
		// 全部顶点可信，因此没有未测区。4-邻接下两域既不同侧也不共边，
		// 不得合并，各自面积都达不到门槛 → 合格。
		nA, nF := len(cornerAngles), len(sampleFreqs)
		values := make([]envelope.MeasuredValue, nA*nF)
		for i, a := range cornerAngles {
			for j := range sampleFreqs {
				v := 0.0
				switch {
				case a == 30 && j == 0:
					v = 5
				case a == 60 && j == 1:
					v = -5
				}
				values[i*nF+j] = envelope.MeasuredValue{ValueDB: v, Trusted: true}
			}
		}
		in.Measured = envelope.MeasuredGrid{
			Angles: cornerAngles, Freqs: sampleFreqs, Diagonal: envelope.DiagonalBack, Values: values,
		}
		return in
	case "below":
		in := base()
		// 180° 附近约 60° 宽的整频段条带低过下界，面积超过门槛 → 不合格。
		// 用 30° 等距网格保证全覆盖，不被角距门限切断。
		in.Contract.AreaThreshold = 30 * sampleLogSpan()
		belowAngles := []float64{0, 30, 60, 90, 120, 150, 180, 210, 240, 270, 300, 330, 360}
		in.Spec = buildSpec(grid{
			angles:   belowAngles,
			diagonal: envelope.DiagonalForward,
			upperAt:  constant(8),
			lowerAt:  constant(-2),
		})
		in.Measured = buildMeasured(grid{
			angles:   belowAngles,
			diagonal: envelope.DiagonalForward,
			measureAt: func(a float64) float64 {
				if a >= 150 && a <= 210 {
					return -5
				}
				return 0
			},
			trustedAt: allTrusted,
		})
		return in
	default:
		in := base()
		in.MaxAngleGap = 60.5
		in.Contract.AreaThreshold = 30 * sampleLogSpan()
		in.Spec = buildSpec(grid{
			angles:   []float64{0, 60, 120, 180, 240, 300, 360},
			diagonal: envelope.DiagonalBack,
			upperAt:  constant(2),
			lowerAt:  constant(-2),
		})
		in.Measured = buildMeasured(grid{
			angles:    []float64{0, 60, 120, 180, 240, 300, 360},
			diagonal:  envelope.DiagonalBack,
			measureAt: constant(0),
			trustedAt: allTrusted,
		})
		return in
	}
}
