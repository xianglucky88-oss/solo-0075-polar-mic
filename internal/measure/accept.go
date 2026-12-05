package measure

import (
	"fmt"
	"math"
	"math/cmplx"
)

// 窄陷验收：以每站静音块标定的平稳高斯白噪声底噪为证据，对同频整圈的
// 同步参考幅度与被测拾音真幅度作联合置信判断，并计入 16-bit 录音量化误差。
//
// 状态约定：
//
//	measured            参考与拾音均可信分辨，给出测得幅度与相位
//	pickup_unresolved   参考达标但拾音无法与底噪分开，只给拾音幅度上界，不报零或相位
//	not_excited         参考幅度置信上界仍低于工单最低幅度
//	review              削顶、静音证据不足或参考区间跨过最低幅度门槛，留待查
//	incoherent          可靠激发但通不过原相干筛查，不进入极图测得点
const (
	statusMeasured         = "measured"
	statusPickupUnresolved = "pickup_unresolved"
	statusNotExcited       = "not_excited"
	statusReview           = "review"
	statusIncoherent       = "incoherent"
)

// 每个静音/激发块至少要能提供两个独立分析窗，否则证据不足。
const minimumBlockWindows = 2

// quantRMS 是满量程归一化后 16-bit PCM 均匀量化噪声的标准差（每样本）。
var quantRMS = 1 / (32768 * math.Sqrt(12))

type blockStats struct {
	windows int
	cross   complex128
	in, out float64
}

type channelEvidence struct {
	noise          float64 // 静音块估计的噪声标准差（含量化下限）
	noiseUpper     float64 // 噪声标准差置信上界
	amplitude      Interval
	resolved       bool
	silenceWindows int
}

func toDB(linear float64) float64 {
	if linear <= 0 {
		return math.Inf(-1)
	}
	return 20 * math.Log10(linear)
}

// validateAcceptance 校验工单结构；录音级别的块越界逐站判定为待查而非整单失败。
func validateAcceptance(input Input) error {
	acc := input.Acceptance
	if acc == nil {
		return nil
	}
	if len(acc.Orders) < 1 {
		return fmt.Errorf("窄陷验收至少需要一个频点工单")
	}
	check := func(blocks []Block) error {
		if len(blocks) == 0 {
			return fmt.Errorf("窄陷验收需要静音块与稳定激发块")
		}
		length := 0
		for i, b := range blocks {
			if b.Start < 0 || b.Length < input.FFT {
				return fmt.Errorf("块起点或长度非法")
			}
			if i == 0 {
				length = b.Length
			} else if b.Length != length {
				return fmt.Errorf("每站块必须等长")
			}
			if i > 0 && b.Start < blocks[i-1].Start+blocks[i-1].Length {
				return fmt.Errorf("块不得重叠")
			}
		}
		return nil
	}
	if err := check(acc.SilenceBlocks); err != nil {
		return err
	}
	if err := check(acc.ExcitationBlocks); err != nil {
		return err
	}
	if overlaps(acc.SilenceBlocks, acc.ExcitationBlocks) {
		return fmt.Errorf("静音块与激发块不得相互重叠")
	}
	previous := 0.0
	for i, order := range acc.Orders {
		if order.Frequency < 20 || order.Frequency > 40000 {
			return fmt.Errorf("窄陷频点超出 20 至 40000 Hz")
		}
		if i > 0 && order.Frequency <= previous {
			return fmt.Errorf("窄陷频点必须严格递增")
		}
		previous = order.Frequency
		if order.MinimumAmplitude <= 0 {
			return fmt.Errorf("参考最低幅度必须为正")
		}
		if order.RequiredDecayDB <= 0 {
			return fmt.Errorf("要求确认的衰减必须为正")
		}
		if order.Confidence <= 0 || order.Confidence >= 1 {
			return fmt.Errorf("置信度应位于 0 到 1 之间")
		}
		if len(order.SilenceBlocks) != 0 || len(order.ExcitationBlocks) != 0 {
			if err := check(order.SilenceBlocks); err != nil {
				return err
			}
			if err := check(order.ExcitationBlocks); err != nil {
				return err
			}
			if overlaps(order.SilenceBlocks, order.ExcitationBlocks) {
				return fmt.Errorf("静音块与激发块不得相互重叠")
			}
		}
	}
	return nil
}

func blocksFor(order NullOrder, fallback *Acceptance) (silence, excitation []Block) {
	if len(order.SilenceBlocks) > 0 {
		return order.SilenceBlocks, order.ExcitationBlocks
	}
	return fallback.SilenceBlocks, fallback.ExcitationBlocks
}

// overlaps 判断两组半开区间 [Start, Start+Length) 是否存在交集。
func overlaps(a, b []Block) bool {
	for _, x := range a {
		for _, y := range b {
			if x.Start < y.Start+y.Length && y.Start < x.Start+x.Length {
				return true
			}
		}
	}
	return false
}

func blocksFit(blocks []Block, total, size int) bool {
	windows := 0
	for _, b := range blocks {
		if b.Start < 0 || b.Start+b.Length > total || b.Length < size {
			return false
		}
		windows += (b.Length - size/2) / (size / 2)
	}
	return windows >= minimumBlockWindows
}

func collectBlock(rec Recording, block Block, size, bin int, weights []float64) blockStats {
	step := size / 2
	a, b := make([]complex128, size), make([]complex128, size)
	var stats blockStats
	for start := block.Start; start+size <= block.Start+block.Length; start += step {
		window(rec.Mic[start:start+size], weights, a)
		window(rec.Ref[start:start+size], weights, b)
		fft(a)
		fft(b)
		m, r := a[bin], b[bin]
		stats.cross += m * cmplx.Conj(r)
		stats.out += square(m)
		stats.in += square(r)
		stats.windows++
	}
	return stats
}

// effectiveDoF 返回 50% 重叠 Hann 窗下单频点周期图求和的等效自由度。
// 蒙特卡洛标定（见 calib_test.go）：均值对应每窗一个复自由度，重叠相关使
// 方差略高于独立卡方，等效自由度约为 0.969·2k；单窗时退化为 2。
func effectiveDoF(windows int) float64 {
	if windows <= 1 {
		return 2
	}
	return 0.969 * 2 * float64(windows)
}

// estimateChannel 用静音块标定底噪，再由激发块给出正弦真幅度的双侧置信区间。
// 无法与底噪分辨时区间下界为零，仅上界有效；上界已计入量化误差。
//
// 记 W2=Σw_n²、W1=Σw_n。白噪声方差 σ² 下加窗单频点总能量 S 的均值为
// k·σ²W2，且 S/(σ²W2) ≈ χ²(ν)，ν 为重叠校正后的等效自由度。
// 同相正弦 A·sin 的单窗 DFT 系数幅度为 A·W1/2，非中心参数
// λ = k(A·W1)²/(4σ²W2)。
func estimateChannel(energy float64, silence blockStats, exciteWindows, size int, confidence float64) channelEvidence {
	w2 := hannSumSquares(size)
	w1 := hannSum(size)
	kSilence := float64(silence.windows)
	nuSilence := effectiveDoF(silence.windows)
	alpha := (1 - confidence) / 2
	// S/(σ²W2) ~ χ²(ν)：静音块能量对噪声方差作双侧置信区间。
	lo := silence.in / (w2 * chi2Quantile(1-alpha, nuSilence))
	hi := silence.in / (w2 * chi2Quantile(alpha, nuSilence))
	estimate := silence.in / (w2 * kSilence)
	// 量化误差是确定性下限：真实模拟底噪不可能低于量化噪声。
	quantVar := quantRMS * quantRMS
	lo = math.Max(lo, quantVar)
	hi = math.Max(hi, quantVar)
	ev := channelEvidence{
		noise:          math.Max(math.Sqrt(estimate), quantRMS),
		noiseUpper:     math.Sqrt(hi),
		silenceWindows: silence.windows,
	}
	// 用噪声上界归一化，保证整圈联合判断保守。
	nuExcite := effectiveDoF(exciteWindows)
	kExcite := float64(exciteWindows)
	t := energy / (w2 * hi)
	// 激发统计量 ~ 非中心卡方(ν, λ)，反解 λ 双侧区间：
	// λ 越大累积概率越低，故 1-α 分位对应下界、α 分位对应上界。
	lambdaLow := noncentralityQuantile(t, nuExcite, 1-alpha)
	lambdaHigh := noncentralityQuantile(t, nuExcite, alpha)
	// 由 λ = k(A·W1)²/(4σ²W2) 解出 A = (2/W1)·sqrt(σ²W2λ/k)。
	gain := 4 * hi * w2 / (kExcite * w1 * w1)
	ampHigh := math.Sqrt(lambdaHigh * gain)
	ampLow := 0.0
	if lambdaLow > 0 {
		ampLow = math.Sqrt(lambdaLow * gain)
	}
	// 量化误差计入幅度上界（幅度域相加，保守）。
	ev.amplitude = Interval{Lower: ampLow, Upper: ampHigh + quantRMS}
	ev.resolved = ampLow > 0
	return ev
}

func hannSumSquares(size int) float64 {
	// Σ w_n²，其中 w_n = 0.5-0.5cos(2πn/N)。
	return float64(size) * 3 / 8
}

func hannSum(size int) float64 {
	return float64(size) / 2
}

// analyzeNullPoint 生成单站单频点证据与验收状态。
func analyzeNullPoint(rec Recording, angle, hz, minimum, confidence, minCoherence float64, size, bin int, silence, excitation []Block, weights []float64) NullPoint {
	point := NullPoint{Angle: angle, Status: statusReview}
	if rec.Clips > 0 {
		point.Status = statusReview
		point.Reasons = append(point.Reasons, "削顶")
		return point
	}
	if !blocksFit(silence, len(rec.Ref), size) || !blocksFit(excitation, len(rec.Ref), size) {
		point.Status = statusReview
		point.Reasons = append(point.Reasons, "静音或激发证据不足")
		return point
	}
	var silent, active blockStats
	for _, b := range silence {
		s := collectBlock(rec, b, size, bin, weights)
		silent.windows += s.windows
		silent.in += s.in
		silent.out += s.out
		silent.cross += s.cross
	}
	for _, b := range excitation {
		s := collectBlock(rec, b, size, bin, weights)
		active.windows += s.windows
		active.in += s.in
		active.out += s.out
		active.cross += s.cross
	}
	ref := estimateChannel(active.in, blockStats{windows: silent.windows, in: silent.in}, active.windows, size, confidence)
	mic := estimateChannel(active.out, blockStats{windows: silent.windows, in: silent.out}, active.windows, size, confidence)
	point.NoiseMic, point.NoiseRef = mic.noise, ref.noise
	point.SilenceWindows, point.ExcitationWindows = silent.windows, active.windows
	point.Reference = &Interval{Lower: ref.amplitude.Lower, Upper: ref.amplitude.Upper}
	point.Coherence = min(1, square(active.cross)/(active.in*active.out))

	// 参考未激发判定：仅当参考幅度的置信上界仍低于最低幅度。
	if ref.amplitude.Upper < minimum {
		point.Status = statusNotExcited
		point.Reasons = append(point.Reasons, "参考未激发")
		point.Pickup = &Interval{Lower: 0, Upper: mic.amplitude.Upper}
		return point
	}
	// 参考区间跨过门槛：无法确认激发是否正常，留待查。
	if ref.amplitude.Lower < minimum {
		point.Status = statusReview
		point.Reasons = append(point.Reasons, "参考幅度跨最低幅度门槛")
		point.Pickup = &Interval{Lower: mic.amplitude.Lower, Upper: mic.amplitude.Upper}
		return point
	}
	point.Pickup = &Interval{Lower: mic.amplitude.Lower, Upper: mic.amplitude.Upper}
	// 拾音无法与底噪分开：只给幅度上界，不报零或相位。
	if !mic.resolved {
		point.Status = statusPickupUnresolved
		point.Reasons = append(point.Reasons, "拾音不高于底噪，仅给上界")
		return point
	}
	// 可靠且可分辨的响应仍须通过原相干筛查。
	if point.Coherence < minCoherence || square(active.cross) == 0 {
		point.Status = statusIncoherent
		point.Reasons = append(point.Reasons, "相干筛查未通过")
		return point
	}
	// 传递幅度 H = A_mic / A_ref，作区间除法（分母下界已为正）。
	transfer := Interval{
		Lower: mic.amplitude.Lower / ref.amplitude.Upper,
		Upper: mic.amplitude.Upper / ref.amplitude.Lower,
	}
	point.Transfer = &transfer
	h := active.cross / complex(active.in, 0)
	phase := math.Atan2(imag(h), real(h)) * 180 / math.Pi
	point.Phase = &phase
	point.Status = statusMeasured
	return point
}

// acceptBand 对一个请求频点作整圈联合验收。
func acceptBand(input Input, order NullOrder, grid []direction, recordings []Recording, size int) NullBand {
	bin := int(math.Round(order.Frequency * float64(size) / float64(recordings[0].Rate)))
	actual := float64(bin*recordings[0].Rate) / float64(size)
	out := NullBand{
		Requested:        order.Frequency,
		Actual:           actual,
		MinimumAmplitude: order.MinimumAmplitude,
		RequiredDecayDB:  order.RequiredDecayDB,
		Confidence:       order.Confidence,
		Points:           make([]NullPoint, 0, len(grid)),
	}
	weights := hann(size)
	silence, excitation := blocksFor(order, input.Acceptance)
	for i, d := range grid {
		point := analyzeNullPoint(recordings[i], d.angle, order.Frequency, order.MinimumAmplitude,
			order.Confidence, input.MinimumCoherence, size, bin, silence, excitation, weights)
		out.Points = append(out.Points, point)
	}
	// 同频零轴参考：0° 台位必须是可靠、可分辨且相干通过的测得点，才允许归一化签发。
	axis := &out.Points[0]
	axisPass := axis.Status == statusMeasured
	out.AxisPass = axisPass
	if axisPass {
		axisLevel := axis.Transfer
		for i := range out.Points {
			p := &out.Points[i]
			if p.Transfer == nil {
				continue
			}
			rel := Interval{
				Lower: p.Transfer.Lower / axisLevel.Upper,
				Upper: p.Transfer.Upper / axisLevel.Lower,
			}
			p.RelativeDB = &Interval{
				Lower: toDB(rel.Lower),
				Upper: toDB(rel.Upper),
			}
		}
	}
	out.HalfPowerLeft, out.HalfPowerRight = halfPowerIntervals(out.Points, input.MaxGap)
	out.Decay = decaySignOff(&out)
	return out
}

// runAcceptance 逐频点执行窄陷验收，结果挂到对应 Band。
func runAcceptance(input Input, grid []direction, recordings []Recording, bands []Band) error {
	if input.Acceptance == nil {
		return nil
	}
	byFreq := make(map[float64]int, len(bands))
	for i, b := range bands {
		byFreq[b.Requested] = i
	}
	seen := make(map[float64]bool, len(input.Acceptance.Orders))
	for _, order := range input.Acceptance.Orders {
		if seen[order.Frequency] {
			return fmt.Errorf("窄陷频点 %g 重复", order.Frequency)
		}
		seen[order.Frequency] = true
		index, ok := byFreq[order.Frequency]
		if !ok {
			return fmt.Errorf("窄陷频点 %g 不在测量频点列表中", order.Frequency)
		}
		null := acceptBand(input, order, grid, recordings, input.FFT)
		bands[index].Null = &null
	}
	return nil
}
