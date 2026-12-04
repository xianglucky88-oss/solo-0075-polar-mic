package measure

import (
	"math"
	"sort"
)

// tieEpsilon 是角宽（度）比较的数值容差。镜像对称合成资料在 PCM/FFT 后仍可能有
// 1e-13 度量级的舍入差；小于该容差的最优总分视为并列方案。
const tieEpsilon = 1e-7

// overlapEpsilon 小于该共同角宽的配对视为没有共同角域，不进入跟踪图。
const overlapEpsilon = 1e-9

// maxOptimalSchemes 限制并列最优方案的重建数量，避免病态对称输入造成组合爆炸。
const maxOptimalSchemes = 64

// LobeEndpoint 描述角段一端的证据状态。
type LobeEndpoint struct {
	// Angle 是相邻有效点线性插值出的真实半功率交点角，归一化到 [0,360)；
	// 端点未证实（角距超限、录音无效或整周无线下边）时为 nil。
	Angle *float64 `json:"angle"`
	// EvidenceAngle 是未证实端所贴的线以上有效采样角；已证实端为 nil。
	EvidenceAngle *float64 `json:"evidence_angle"`
	// SampleAngle 是该端相邻的线以上采样角，便于复核。
	SampleAngle float64 `json:"sample_angle"`
	Confirmed   bool    `json:"confirmed"`
	// Reason 在 Confirmed=false 时给出原因：gap（相邻角距超限）、
	// invalid（录音无效/缺测）或 circle（整周均在线以上，无交点）。
	Reason string `json:"reason,omitempty"`
}

// Lobe 是统一半功率线以上的一个连通角段（瓣）。
type Lobe struct {
	ID           int          `json:"id"`
	PeakAngle    float64      `json:"peak_angle"`
	PeakDB       float64      `json:"peak_db"`
	ThresholdDB  float64      `json:"threshold_db"`
	CrossZero    bool         `json:"cross_zero"`
	Start        LobeEndpoint `json:"start"` // 沿角度增大方向进入角段的一端
	End          LobeEndpoint `json:"end"`   // 沿角度增大方向离开角段的一端
	Width        *float64     `json:"width"` // 仅两端都被真实交点夹出时给出
	SampleAngles []float64    `json:"sample_angles"`

	// arcStart/arcWidth 是该瓣圆弧区间（起点归一化到 [0,360)，宽度沿角度增大方向），
	// 供跨频带重叠计算，不参与 JSON 序列化。
	arcStart float64
	arcWidth float64
}

// LobePair 是相邻频带之间的一个瓣延续配对。
type LobePair struct {
	A           int     `json:"band_a_lobe"`
	B           int     `json:"band_b_lobe"`
	CommonWidth float64 `json:"common_width"`
	// Status 为 confirmed（已证实延续）或 pending（并列最优中的争议配对，待查）。
	Status string `json:"status"`
}

// LobeScheme 是一个完整的一对一延续方案。
type LobeScheme struct {
	Total float64    `json:"total"`
	Pairs []LobePair `json:"pairs"`
}

// Track 是一对相邻频带的瓣跟踪结果。
type Track struct {
	BandA int `json:"band_a"`
	BandB int `json:"band_b"`
	// Unique 表示最大共同角宽方案是否唯一。false 时 Pairs 只保留所有最优方案
	// 共有的延续，争议配对放在 Disputed，全部最优方案放在 Schemes 待查。
	Unique    bool         `json:"unique"`
	BestTotal float64      `json:"best_total"`
	Pairs     []LobePair   `json:"pairs"`
	Disputed  []LobePair   `json:"disputed"`
	Schemes   []LobeScheme `json:"schemes"`
	Capped    bool         `json:"capped,omitempty"`
}

// forwardGap 返回圆环上从 a 沿角度增大方向到 b 的角距，结果在 [0,360)。
func forwardGap(a, b float64) float64 {
	return math.Mod(b-a+360, 360)
}

// segmentLobes 按本频最强可信采样建立统一半功率线，识别线以上的各个连通角段，
// 并对跨 0° 的同一段做圆环合并。
func segmentLobes(points []Reading, maxGap float64) []Lobe {
	n := len(points)
	lobes := make([]Lobe, 0)
	if n == 0 {
		return lobes
	}
	valid := make([]bool, n)
	levels := make([]float64, n)
	peak := math.Inf(-1)
	for i, point := range points {
		if point.GainDB != nil {
			valid[i] = true
			levels[i] = *point.GainDB
			if levels[i] > peak {
				peak = levels[i]
			}
		}
	}
	if math.IsInf(peak, -1) {
		return lobes
	}
	threshold := peak + halfPower
	above := make([]bool, n)
	allAbove := true
	for i := range above {
		above[i] = valid[i] && levels[i] > threshold
		if !above[i] {
			allAbove = false
		}
	}

	if allAbove {
		lobes = append(lobes, fullCircleLobe(points, levels, threshold))
		sortLobes(lobes)
		return lobes
	}

	// 在圆环上枚举极大的连续 above 采样序列。序列按角度增大方向排列，
	// 天然覆盖跨越 360°/0° 接缝的同一段（后缀 + 前缀自动合并）。
	for i := 0; i < n; i++ {
		if !above[i] {
			continue
		}
		prev := (i - 1 + n) % n
		if above[prev] {
			continue // 不是环上一段的起点
		}
		seq := make([]int, 0)
		k := i
		for above[k] {
			seq = append(seq, k)
			k = (k + 1) % n
			if k == i {
				break
			}
		}
		if lobe, ok := buildLobe(points, valid, levels, threshold, maxGap, seq); ok {
			lobes = append(lobes, lobe)
		}
	}
	sortLobes(lobes)
	return lobes
}

func sortLobes(lobes []Lobe) {
	sort.Slice(lobes, func(i, j int) bool { return lobes[i].PeakAngle < lobes[j].PeakAngle })
	for i := range lobes {
		lobes[i].ID = i
	}
}

func fullCircleLobe(points []Reading, levels []float64, threshold float64) Lobe {
	peakIndex := 0
	for i := 1; i < len(points); i++ {
		if levels[i] > levels[peakIndex] {
			peakIndex = i
		}
	}
	evidence := points[0].Angle
	lobe := Lobe{
		PeakAngle:    points[peakIndex].Angle,
		PeakDB:       levels[peakIndex],
		ThresholdDB:  threshold,
		CrossZero:    true,
		Start:        LobeEndpoint{SampleAngle: points[0].Angle, EvidenceAngle: &evidence, Reason: "circle"},
		End:          LobeEndpoint{SampleAngle: points[len(points)-1].Angle, EvidenceAngle: &evidence, Reason: "circle"},
		SampleAngles: make([]float64, 0, len(points)),
		arcStart:     0,
		arcWidth:     360,
	}
	for _, point := range points {
		lobe.SampleAngles = append(lobe.SampleAngles, point.Angle)
	}
	return lobe
}

// crossingCoordinate 在一条相邻边上按 dB 线性插值求阈值交点的展开坐标。
func crossingCoordinate(xA, yA, xB, yB, threshold float64) float64 {
	if yB == yA {
		return (xA + xB) / 2
	}
	f := (threshold - yA) / (yB - yA)
	f = math.Max(0, math.Min(1, f))
	return xA + f*(xB-xA)
}

// endpointOnEdge 判定一个段端的证据。inside 是角段内的线以上采样，outside 是环上
// 相邻的段外采样；xInside/xOutside 是二者在该段展开坐标系中的角度坐标。
// 返回端点描述与该端用于圆弧区间的边界坐标：已证实为插值交点，未证实为段内
// 最外采样坐标（保守界）。
func endpointOnEdge(points []Reading, valid []bool, levels []float64, threshold, maxGap float64,
	inside, outside int, xInside, xOutside float64) (LobeEndpoint, float64) {
	insideAngle := points[inside].Angle
	endpoint := LobeEndpoint{SampleAngle: insideAngle}
	span := math.Abs(xOutside - xInside)
	if !valid[inside] || !valid[outside] {
		evidence := insideAngle
		endpoint.EvidenceAngle = &evidence
		endpoint.Reason = "invalid"
		return endpoint, xInside
	}
	if span > maxGap {
		evidence := insideAngle
		endpoint.EvidenceAngle = &evidence
		endpoint.Reason = "gap"
		return endpoint, xInside
	}
	cross := crossingCoordinate(xOutside, levels[outside], xInside, levels[inside], threshold)
	angle := Normalize(cross)
	endpoint.Angle = &angle
	endpoint.Confirmed = true
	return endpoint, cross
}

func buildLobe(points []Reading, valid []bool, levels []float64, threshold, maxGap float64, seq []int) (Lobe, bool) {
	if len(seq) == 0 {
		return Lobe{}, false
	}
	// 沿序列累计角距，建立该段自己的展开坐标：跨零段会自然出现 L<0<R 或 L<360<R。
	coord := make([]float64, len(seq))
	coord[0] = points[seq[0]].Angle
	for k := 1; k < len(seq); k++ {
		coord[k] = coord[k-1] + forwardGap(points[seq[k-1]].Angle, points[seq[k]].Angle)
	}

	first := seq[0]
	last := seq[len(seq)-1]
	prev := (first - 1 + len(points)) % len(points)
	next := (last + 1) % len(points)

	// 进入端：环上顺序 prev -> first（first 为段内端）。
	inGap := forwardGap(points[prev].Angle, points[first].Angle)
	xFirst := coord[0]
	xPrev := xFirst - inGap
	start, lo := endpointOnEdge(points, valid, levels, threshold, maxGap, first, prev, xFirst, xPrev)

	// 离开端：环上顺序 last -> next（last 为段内端）。
	outGap := forwardGap(points[last].Angle, points[next].Angle)
	xLast := coord[len(coord)-1]
	xNext := xLast + outGap
	end, hi := endpointOnEdge(points, valid, levels, threshold, maxGap, last, next, xLast, xNext)

	peakIndex := seq[0]
	for _, idx := range seq[1:] {
		if levels[idx] > levels[peakIndex] {
			peakIndex = idx
		}
	}
	lobe := Lobe{
		PeakAngle:    points[peakIndex].Angle,
		PeakDB:       levels[peakIndex],
		ThresholdDB:  threshold,
		Start:        start,
		End:          end,
		SampleAngles: make([]float64, 0, len(seq)),
	}
	for _, idx := range seq {
		lobe.SampleAngles = append(lobe.SampleAngles, points[idx].Angle)
	}
	if start.Confirmed && end.Confirmed {
		width := hi - lo
		if width > 0 && width <= 360+tieEpsilon {
			width = math.Min(width, 360)
			lobe.Width = &width
		}
	}
	// 圆弧区间（归一化起点 + 沿增大方向的弧宽），未证实端以最外 above 采样为保守界。
	lobe.arcStart = Normalize(lo)
	lobe.arcWidth = math.Max(0, hi-lo)
	for k := -2; k <= 3; k++ {
		seam := float64(k) * 360
		if lo < seam && seam < hi {
			lobe.CrossZero = true
			break
		}
	}
	return lobe, true
}

// arcOverlap 计算两条圆环弧（起点归一化到 [0,360)，宽度为沿角度增大方向的弧长）
// 的共同角宽。
func arcOverlap(startA, widthA, startB, widthB float64) float64 {
	if widthA <= 0 || widthB <= 0 {
		return 0
	}
	endA := startA + widthA
	common := 0.0
	for shift := -2; shift <= 2; shift++ {
		start := startB + float64(shift)*360
		end := start + widthB
		lo := math.Max(startA, start)
		hi := math.Min(endA, end)
		if hi > lo {
			common += hi - lo
		}
	}
	return common
}

// trackBands 对每一对相邻频带做瓣跟踪。
func trackBands(bands []Band) []Track {
	tracks := make([]Track, 0, max(0, len(bands)-1))
	for i := 0; i+1 < len(bands); i++ {
		tracks = append(tracks, trackPair(i, i+1, bands[i].Lobes, bands[i+1].Lobes))
	}
	return tracks
}

// trackPair 在两个相邻频带的瓣集合之间求总共同角宽最大的一对一延续方案。
func trackPair(bandA, bandB int, a, b []Lobe) Track {
	track := Track{
		BandA:    bandA,
		BandB:    bandB,
		Pairs:    []LobePair{},
		Disputed: []LobePair{},
		Schemes:  []LobeScheme{},
	}
	na, nb := len(a), len(b)
	if na == 0 || nb == 0 {
		track.Unique = true
		return track
	}
	weights := make([][]float64, na)
	for i := range a {
		weights[i] = make([]float64, nb)
		for j := range b {
			w := arcOverlap(a[i].arcStart, a[i].arcWidth, b[j].arcStart, b[j].arcWidth)
			if w < overlapEpsilon {
				w = 0
			}
			weights[i][j] = w
		}
	}

	// DP：dp[i][mask] 表示处理 A 的第 i..na-1 个瓣、B 中 mask 已被占用时的最优总分。
	maskCount := 1 << nb
	dp := make([][]float64, na+1)
	for i := range dp {
		dp[i] = make([]float64, maskCount)
	}
	for i := na - 1; i >= 0; i-- {
		for mask := 0; mask < maskCount; mask++ {
			best := dp[i+1][mask] // A 的第 i 瓣不延续
			for j := 0; j < nb; j++ {
				if mask&(1<<j) != 0 || weights[i][j] == 0 {
					continue
				}
				candidate := weights[i][j] + dp[i+1][mask|(1<<j)]
				if candidate > best {
					best = candidate
				}
			}
			dp[i][mask] = best
		}
	}
	track.BestTotal = dp[0][0]

	// 沿 DP 最优决策重建全部（最多 maxOptimalSchemes 个）最优方案。
	schemes := make([]LobeScheme, 0)
	current := make([]LobePair, 0, min(na, nb))
	var reconstruct func(i, mask int, total float64)
	reconstruct = func(i, mask int, total float64) {
		if len(schemes) >= maxOptimalSchemes {
			track.Capped = true
			return
		}
		if i == na {
			pairs := append([]LobePair(nil), current...)
			schemes = append(schemes, LobeScheme{Total: total, Pairs: pairs})
			return
		}
		target := dp[i][mask]
		if math.Abs(dp[i+1][mask]-target) <= tieEpsilon {
			reconstruct(i+1, mask, total)
		}
		for j := 0; j < nb; j++ {
			if mask&(1<<j) != 0 || weights[i][j] == 0 {
				continue
			}
			candidate := weights[i][j] + dp[i+1][mask|(1<<j)]
			if math.Abs(candidate-target) > tieEpsilon {
				continue
			}
			current = append(current, LobePair{A: i, B: j, CommonWidth: weights[i][j], Status: "confirmed"})
			reconstruct(i+1, mask|(1<<j), total+weights[i][j])
			current = current[:len(current)-1]
		}
	}
	reconstruct(0, 0, 0)
	track.Schemes = schemes

	if len(schemes) == 1 && !track.Capped {
		track.Unique = true
		track.Pairs = schemes[0].Pairs
		for i := range track.Pairs {
			track.Pairs[i].Status = "confirmed"
		}
		return track
	}

	// 非唯一最大方案：统计每条配对出现在多少个最优方案中。
	type edgeKey struct{ a, b int }
	counts := make(map[edgeKey]int)
	widths := make(map[edgeKey]float64)
	for _, scheme := range schemes {
		for _, pair := range scheme.Pairs {
			key := edgeKey{pair.A, pair.B}
			counts[key]++
			widths[key] = pair.CommonWidth
		}
	}
	keys := make([]edgeKey, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].a != keys[j].a {
			return keys[i].a < keys[j].a
		}
		return keys[i].b < keys[j].b
	})
	for _, key := range keys {
		pair := LobePair{A: key.a, B: key.b, CommonWidth: widths[key]}
		if !track.Capped && counts[key] == len(schemes) {
			pair.Status = "confirmed"
			track.Pairs = append(track.Pairs, pair)
		} else {
			pair.Status = "pending"
			track.Disputed = append(track.Disputed, pair)
		}
	}
	return track
}
