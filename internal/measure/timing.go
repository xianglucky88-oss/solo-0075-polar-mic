package measure

import (
	"math"
	"sort"
)

const timingEpsilon = 1e-9

// timingBand 汇总单个频点在各站的参考相位证据。
type timingBand struct {
	freq    float64
	phases  map[int]float64 // 站索引 -> 参考相位（度，-180..180）
	present map[int]bool
}

// timingAudit 在全部校核频率上解算各站相对 0° 首站的时间差。
// grid 为按角度排序的站（首站角度为 0），bands 与输入频率一一对应。
func timingAudit(spec TimingSpec, grid []direction, rate int, fftSize int, bands []Band, closing *Recording) TimingReport {
	report := TimingReport{Verdict: "pass"}

	evidence := collectTimingEvidence(bands, len(grid))
	usableFrequencies := make([]float64, 0, len(evidence))
	for _, band := range evidence {
		usableFrequencies = append(usableFrequencies, band.freq)
	}

	// 起始标记：0° 首站必须在每个校核频率上都有参考相位证据。
	_, openingMissing := stationFrequencyEvidence(evidence, 0)
	if len(openingMissing) > 0 {
		report.Verdict = "conflict"
		report.Conflicts = append(report.Conflicts, TimingConflict{
			Kind:        "start_marker",
			Stations:    []float64{0},
			Frequencies: openingMissing,
			Detail:      "0° 首站起始标记缺少参考相位证据，无法建立全圈时间基准",
		})
	}

	// 角段覆盖：相邻站角距超过最大跨角即断开；被断开区间记为未覆盖。
	segments, gaps := coverageSegments(grid, evidence, spec.MaxGapDeg)
	report.Gaps = gaps
	if len(gaps) > 0 {
		report.Verdict = elevateVerdict(report.Verdict, "uncovered")
	}

	stations := make([]TimingStation, len(grid))
	for si := range grid {
		stations[si] = TimingStation{Angle: grid[si].angle, Status: "no_evidence"}
	}

	// 在每个连续覆盖段内解算时间差；段必须包含 0° 首站才可给出相对首站的解。
	for _, segment := range segments {
		solveSegment(spec, evidence, usableFrequencies, rate, fftSize, segment, stations)
	}

	// 多解判定：可行解释之间使某站时间差相差超过工单延迟容差。
	for si := range stations {
		if stations[si].Status == "multi_solution" {
			report.Verdict = elevateVerdict(report.Verdict, "multi_solution")
		}
	}

	// 相邻站延迟差核对（仅在同一覆盖段、两站均有唯一解时进行）。
	adjacentConflicts := checkAdjacent(spec, grid, segments, stations, evidence)
	report.Conflicts = append(report.Conflicts, adjacentConflicts...)
	if len(adjacentConflicts) > 0 {
		report.Verdict = elevateVerdict(report.Verdict, "conflict")
	}

	report.Stations = stations

	// 零度首末同位核对。
	if cl := checkClosing(spec, evidence, rate, fftSize, closing, usableFrequencies); cl != nil {
		report.Closing = cl
		if cl.Status == "conflict" {
			report.Verdict = elevateVerdict(report.Verdict, "conflict")
			report.Conflicts = append(report.Conflicts, TimingConflict{
				Kind:        "zero_endpoint",
				Stations:    []float64{0},
				Frequencies: cl.Frequencies,
				Detail:      "回到 0° 的收尾录音与开头起始标记不一致",
			})
		}
	}

	return report
}

// collectTimingEvidence 从各频带读取每个站的参考相位。
func collectTimingEvidence(bands []Band, stationCount int) []timingBand {
	out := make([]timingBand, 0, len(bands))
	for _, band := range bands {
		tb := timingBand{freq: band.Requested, phases: map[int]float64{}, present: map[int]bool{}}
		for si, reading := range band.Points {
			if si >= stationCount || reading.RefPhase == nil {
				continue
			}
			tb.phases[si] = *reading.RefPhase
			tb.present[si] = true
		}
		out = append(out, tb)
	}
	return out
}

// stationFrequencyEvidence 返回某站有证据的频率与缺证据的频率。
func stationFrequencyEvidence(evidence []timingBand, station int) (present []float64, missing []float64) {
	for _, band := range evidence {
		if band.present[station] {
			present = append(present, band.freq)
		} else {
			missing = append(missing, band.freq)
		}
	}
	return present, missing
}

// coverageSegments 按最大跨角把站划分为连续覆盖段，并产出未覆盖角段。
func coverageSegments(grid []direction, evidence []timingBand, maxGap float64) ([][]int, []TimingGap) {
	var segments [][]int
	var gaps []TimingGap
	current := []int{0}
	for i := 1; i < len(grid); i++ {
		span := grid[i].angle - grid[i-1].angle
		if span > maxGap+timingEpsilon {
			segments = append(segments, current)
			gaps = append(gaps, TimingGap{
				FromAngle: grid[i-1].angle, ToAngle: grid[i].angle, Span: span,
				Reason: "相邻站角距超过最大跨角",
			})
			current = []int{i}
			continue
		}
		current = append(current, i)
	}
	segments = append(segments, current)

	// 段内若某站在所有频率上都无证据，则该站所在位置记为证据缺口，
	// 并把该段在该站处断开。
	var split [][]int
	for _, segment := range segments {
		run := []int{}
		flush := func() {
			if len(run) > 0 {
				split = append(split, run)
				run = nil
			}
		}
		for k, si := range segment {
			_, missing := stationFrequencyEvidence(evidence, si)
			noEvidence := len(missing) == len(evidence)
			if noEvidence {
				flush()
				from := grid[si].angle
				to := from
				if k > 0 {
					from = grid[segment[k-1]].angle
				}
				if k+1 < len(segment) {
					to = grid[segment[k+1]].angle
				}
				gaps = append(gaps, TimingGap{
					FromAngle: from, ToAngle: to, Span: math.Abs(to - from),
					Reason: "该站缺少任何校核频率的相位证据",
				})
				continue
			}
			run = append(run, si)
		}
		flush()
	}
	return split, gaps
}

// solveSegment 在一个连续覆盖段内联合解算各站时间差。
func solveSegment(spec TimingSpec, evidence []timingBand, freqs []float64, rate, fftSize int, segment []int, stations []TimingStation) {
	containsOrigin := false
	for _, si := range segment {
		if si == 0 {
			containsOrigin = true
		}
	}
	if !containsOrigin {
		// 不与 0° 首站连通的段无法给出相对首站的时间差。
		for _, si := range segment {
			stations[si].Status = "disconnected"
		}
		return
	}

	markerWindow := spec.MarkerWindowSec
	if markerWindow <= 0 {
		markerWindow = float64(fftSize) / float64(rate)
	}

	for _, si := range segment {
		present, missing := stationFrequencyEvidence(evidence, si)
		stations[si].Frequencies = present
		stations[si].MissingFreqs = missing

		// 收集每个有证据频率给出的、落在起始标记允许窗口内的候选延迟。
		perFreq := make(map[float64][]float64)
		for bi, band := range evidence {
			if !band.present[si] {
				continue
			}
			delta := wrapDegrees(band.phases[si] - evidence[bi].phases[0])
			candidates := delayCandidates(freqs[bi], delta, spec.PhaseToleranceDeg, markerWindow)
			if len(candidates) == 0 {
				continue
			}
			perFreq[band.freq] = candidates
		}
		if len(perFreq) == 0 {
			stations[si].Status = "no_evidence"
			continue
		}

		clusters := clusterCandidates(perFreq, spec.DelayToleranceSec, markerWindow)
		if len(clusters) == 0 {
			stations[si].Status = "no_evidence"
			continue
		}
		if len(clusters) > 1 {
			// 多组解释在起始标记窗口内均可行。
			values := make([]float64, 0, len(clusters))
			for _, cluster := range clusters {
				values = append(values, cluster.center)
			}
			sort.Float64s(values)
			stations[si].Status = "multi_solution"
			stations[si].Alternatives = values
			stations[si].SpreadSec = values[len(values)-1] - values[0]
			continue
		}

		cluster := clusters[0]
		delay := cluster.center
		stations[si].DelaySec = &delay
		stations[si].SpreadSec = cluster.spread
		stations[si].Status = "measured"
	}
}

// delayCandidates 由单频相位差反推落在标记窗口内的全部延迟候选。
// 相位约定：参考信号延迟 d 时相位滞后 2πfd，即测得相位差为 -2πfd。
func delayCandidates(freq, phaseDeltaDeg, phaseTol, window float64) []float64 {
	period := 1 / freq
	base := -phaseDeltaDeg / 360 * period
	tol := phaseTol / 360 * period
	minK := int(math.Floor((-window/2 - base - tol) / period))
	maxK := int(math.Ceil((window/2-base+tol)/period)) - 1
	var candidates []float64
	for k := minK; k <= maxK; k++ {
		d := base + float64(k)*period
		if d >= -window/2-tol && d <= window/2+tol {
			candidates = append(candidates, d)
		}
	}
	if len(candidates) == 0 {
		// 窗口窄于一个周期且无整周点落入时，取最接近窗口中心的解释。
		k := int(math.Round(-base / period))
		candidates = append(candidates, base+float64(k)*period)
	}
	return candidates
}

type delayCluster struct {
	center float64
	spread float64
}

// clusterCandidates 求所有频率候选的公共交集：能在延迟容差内同时解释
// 每个频率相位的延迟归为一组。单频绕相一圈会产生多个候选，多频交集
// 通常收敛到同一组时间差。
func clusterCandidates(perFreq map[float64][]float64, delayTol, window float64) []delayCluster {
	freqs := make([]float64, 0, len(perFreq))
	for f := range perFreq {
		freqs = append(freqs, f)
	}
	sort.Float64s(freqs)

	var clusters []delayCluster
	seed := perFreq[freqs[0]]
	for _, anchor := range seed {
		supported := []float64{anchor}
		ok := true
		for _, f := range freqs[1:] {
			nearest, distance := nearestCandidate(perFreq[f], anchor)
			if math.Abs(distance) > delayTol+timingEpsilon {
				ok = false
				break
			}
			supported = append(supported, nearest)
		}
		if !ok {
			continue
		}
		center := mean(supported)
		spread := 0.0
		for _, v := range supported {
			spread = math.Max(spread, math.Abs(v-center))
		}
		clusters = append(clusters, delayCluster{center: center, spread: spread})
	}
	return mergeClusters(clusters, delayTol)
}

func mergeClusters(in []delayCluster, tol float64) []delayCluster {
	sort.Slice(in, func(i, j int) bool { return in[i].center < in[j].center })
	var out []delayCluster
	for _, c := range in {
		if len(out) == 0 || math.Abs(c.center-out[len(out)-1].center) > tol {
			out = append(out, c)
		}
	}
	return out
}

func nearestCandidate(candidates []float64, target float64) (value, distance float64) {
	best := candidates[0]
	for _, c := range candidates[1:] {
		if math.Abs(c-target) < math.Abs(best-target) {
			best = c
		}
	}
	return best, best - target
}

func mean(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// checkAdjacent 核对同一覆盖段内相邻站的延迟差是否在工单容差内。
func checkAdjacent(spec TimingSpec, grid []direction, segments [][]int, stations []TimingStation, evidence []timingBand) []TimingConflict {
	var conflicts []TimingConflict
	for _, segment := range segments {
		for k := 1; k < len(segment); k++ {
			prev, cur := segment[k-1], segment[k]
			if stations[prev].Status != "measured" || stations[cur].Status != "measured" {
				continue
			}
			diff := math.Abs(*stations[cur].DelaySec - *stations[prev].DelaySec)
			if diff > spec.DelayToleranceSec+timingEpsilon {
				var freqs []float64
				for _, band := range evidence {
					if band.present[prev] && band.present[cur] {
						freqs = append(freqs, band.freq)
					}
				}
				conflicts = append(conflicts, TimingConflict{
					Kind:        "adjacent",
					Stations:    []float64{grid[prev].angle, grid[cur].angle},
					Frequencies: freqs,
					Detail:      "相邻站授时延迟差超过工单容差",
				})
			}
		}
	}
	return conflicts
}

// checkClosing 解算收尾录音相对首站起始标记的延迟并做零度同位核对。
func checkClosing(spec TimingSpec, evidence []timingBand, rate, fftSize int, closing *Recording, freqs []float64) *TimingClosing {
	if closing == nil {
		return nil
	}
	spectra, _, windows, err := analyze(*closing, fftSize, freqs)
	if err != nil {
		return &TimingClosing{Status: "no_evidence", Frequencies: freqs}
	}
	closingPhases := map[float64]float64{}
	closingFreqs := []float64{}
	for i, sum := range spectra {
		row := aggregate(sum, windows, fftSize, 0)
		if row.RefPhase == nil {
			continue
		}
		closingPhases[freqs[i]] = *row.RefPhase
		closingFreqs = append(closingFreqs, freqs[i])
	}
	if len(closingFreqs) == 0 {
		return &TimingClosing{Status: "no_evidence", Frequencies: freqs}
	}
	// 首站起始标记缺证据时无法作为零度同位基准。
	originFreqs, originMissing := stationFrequencyEvidence(evidence, 0)
	if len(originMissing) > 0 || len(originFreqs) == 0 {
		return &TimingClosing{Status: "no_evidence", Frequencies: closingFreqs}
	}

	markerWindow := spec.MarkerWindowSec
	if markerWindow <= 0 {
		markerWindow = float64(fftSize) / float64(rate)
	}
	perFreq := map[float64][]float64{}
	for bi, band := range evidence {
		cp, ok := closingPhases[band.freq]
		if !ok {
			continue
		}
		delta := wrapDegrees(cp - band.phases[0])
		perFreq[band.freq] = delayCandidates(freqs[bi], delta, spec.PhaseToleranceDeg, markerWindow)
	}
	clusters := clusterCandidates(perFreq, spec.DelayToleranceSec, markerWindow)
	if len(clusters) != 1 {
		return &TimingClosing{Status: "multi_solution", Frequencies: closingFreqs}
	}
	closingDelay := clusters[0].center
	result := &TimingClosing{
		Status:       "consistent",
		ClosingDelay: &closingDelay,
		Frequencies:  closingFreqs,
	}
	if math.Abs(closingDelay) > spec.DelayToleranceSec+timingEpsilon {
		result.Status = "conflict"
	}
	diff := math.Abs(closingDelay)
	zero := 0.0
	result.OpeningDelay = &zero
	result.Difference = &diff
	return result
}

// wrapDegrees 把角度归一到 (-180,180]。
func wrapDegrees(deg float64) float64 {
	for deg > 180 {
		deg -= 360
	}
	for deg <= -180 {
		deg += 360
	}
	return deg
}

// elevateVerdict 维持结论的严重程度顺序：
// conflict > uncovered > multi_solution > pass。
func elevateVerdict(current, next string) string {
	rank := map[string]int{"pass": 0, "multi_solution": 1, "uncovered": 2, "conflict": 3}
	if rank[next] > rank[current] {
		return next
	}
	return current
}
