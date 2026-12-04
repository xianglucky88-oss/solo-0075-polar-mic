package measure

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

const acceptanceSchema = "polar-directivity-acceptance/v1"

// Verdict vocabulary.
const (
	VerdictPass     = "pass"
	VerdictFail     = "fail"
	VerdictPending  = "pending"
	VerdictConflict = "conflict"

	ReasonAxisUnavailable  = "axis_unavailable"
	ReasonThresholdCrossed = "threshold_crossed"
	ReasonInsufficient     = "insufficient_evidence"
	ReasonInconsistent     = "inconsistent_evidence"
	ReasonRangeAbove       = "whole_range_above_threshold"
	ReasonRangeBelow       = "whole_range_below_threshold"
)

// AcceptanceReport is the per-work-order directivity acceptance result. It is
// self-contained: the sheet definitions, reviewer disable record and every
// band conclusion are retained so a successor can recompute the judgment.
type AcceptanceReport struct {
	Schema         string           `json:"schema"`
	WorkOrder      WorkOrder        `json:"work_order"`
	DisabledSweeps []string         `json:"disabled_sweeps,omitempty"`
	DisableLog     []DisableEvent   `json:"disable_log,omitempty"`
	Bands          []BandAcceptance `json:"bands"`
	Sheets         []SheetReport    `json:"sheets"`
	Warnings       []string         `json:"warnings,omitempty"`
}

// SheetReport echoes one sweep sheet together with its matching/use state and
// the axial-reference-converted cumulative range.
type SheetReport struct {
	SweepSheet
	BandIndex     *int         `json:"band_index"`
	State         string       `json:"state"` // used | disabled | frequency_mismatch
	ArcLength     float64      `json:"arc_length"`
	CrossesZero   bool         `json:"crosses_zero"`
	Pieces        [][2]float64 `json:"pieces,omitempty"`
	NormalizedMin *float64     `json:"normalized_min,omitempty"`
	NormalizedMax *float64     `json:"normalized_max,omitempty"`
}

// StationState keeps every planned or recorded station, including missing and
// failed ones, for the polar plot and the recomputation record.
type StationState struct {
	Angle      float64  `json:"angle"`
	Source     string   `json:"source"` // capture | planned
	Status     string   `json:"status"`
	Credible   bool     `json:"credible"`
	GainDB     *float64 `json:"gain_db,omitempty"`
	RelativeDB *float64 `json:"relative_db,omitempty"`
}

// Conflict names the evidence items that cannot hold simultaneously.
type Conflict struct {
	Kind          string     `json:"kind"` // fixed_points | sheet_vs_fixed | sheets
	Message       string     `json:"message"`
	SheetIDs      []string   `json:"sheet_ids,omitempty"`
	StationAngles []float64  `json:"station_angles,omitempty"`
	PairConflicts [][]string `json:"pair_conflicts,omitempty"`
}

// BandAcceptance is the planar pointing factor result for one frequency band.
// The factor is D = P_axis / mean_circle(P) = 360 / integral(q) with
// q(theta) = P(theta)/P_axis the axial-normalized linear power curve.
type BandAcceptance struct {
	Requested      float64        `json:"requested"`
	Actual         float64        `json:"actual"`
	AxisAvailable  bool           `json:"axis_available"`
	AxisPower      *float64       `json:"axis_power,omitempty"`
	Conclusion     string         `json:"conclusion"`
	Reason         string         `json:"reason"`
	Message        string         `json:"message,omitempty"`
	Gate           float64        `json:"gate"`
	FactorDecimals int            `json:"factor_decimals"`
	FactorMin      *float64       `json:"factor_min,omitempty"` // outward-rounded report range
	FactorMax      *float64       `json:"factor_max,omitempty"`
	ProvenMin      *float64       `json:"proven_min,omitempty"` // tight LP bounds, full precision
	ProvenMax      *float64       `json:"proven_max,omitempty"`
	IntegralMin    *float64       `json:"integral_min,omitempty"` // q·deg
	IntegralMax    *float64       `json:"integral_max,omitempty"`
	SheetIDs       []string       `json:"sheet_ids"`
	UsedSheetIDs   []string       `json:"used_sheet_ids"`
	Stations       []StationState `json:"stations"`
	Conflicts      []Conflict     `json:"conflicts,omitempty"`
}

type arcGeometry struct {
	direction   int // +1 angles increase along the traversal, -1 decrease
	length      float64
	crossesZero bool
	pieces      [][2]float64 // arc set clipped into [0,360], sorted
}

type gridSegment struct {
	i, j int
	a, b float64 // unwrapped endpoints; the wrap segment ends at 360
}

type bandEngine struct {
	order     WorkOrder
	axisPower float64 // measured axial linear transfer power
	mq        float64 // per-degree slew limit in axial-normalized q units
	maxGap    float64
	stations  []StationState
	qByNode   map[int]float64
	sheetList []SweepSheet // sheets whose frequency matches this band
	arcs      map[string]arcGeometry
	nodes     []float64
	segments  []gridSegment
	nodeCoefI []float64
}

// Acceptance runs the sweep-assisted planar pointing acceptance for every band
// of the analyzed report. It returns nil when the input carries no work order
// and no sweep sheets, leaving the legacy report unchanged.
func Acceptance(in Input, report *Report) (*AcceptanceReport, error) {
	if in.WorkOrder == nil && len(in.Sweeps) == 0 {
		return nil, nil
	}
	if err := validateAcceptanceInput(in); err != nil {
		return nil, err
	}
	order := *in.WorkOrder
	acc := &AcceptanceReport{
		Schema:         acceptanceSchema,
		WorkOrder:      order,
		DisabledSweeps: append([]string(nil), in.DisabledSweeps...),
		DisableLog:     append([]DisableEvent(nil), in.DisableLog...),
		Sheets:         make([]SheetReport, 0, len(in.Sweeps)),
	}
	disabled := make(map[string]bool, len(in.DisabledSweeps))
	for _, id := range in.DisabledSweeps {
		disabled[id] = true
	}
	arcs := make(map[string]arcGeometry, len(in.Sweeps))
	for _, sheet := range in.Sweeps {
		arc, err := buildArc(sheet)
		if err != nil {
			return nil, err
		}
		arcs[sheet.ID] = arc
	}
	// A sweep belongs to the band whose ACTUAL FFT frequency it measured.
	sheetBand := make(map[string]int, len(in.Sweeps))
	for bi := range report.Bands {
		for _, sheet := range in.Sweeps {
			if freqMatches(sheet.Frequency, report.Bands[bi].Actual) {
				if _, seen := sheetBand[sheet.ID]; !seen {
					sheetBand[sheet.ID] = bi
				}
			}
		}
	}
	for _, sheet := range in.Sweeps {
		arc := arcs[sheet.ID]
		sr := SheetReport{
			SweepSheet:  sheet,
			ArcLength:   arc.length,
			CrossesZero: arc.crossesZero,
			Pieces:      arc.pieces,
		}
		if bi, ok := sheetBand[sheet.ID]; ok {
			bandIndex := bi
			sr.BandIndex = &bandIndex
			if disabled[sheet.ID] {
				sr.State = "disabled"
			} else {
				sr.State = "used"
			}
		} else {
			sr.State = "frequency_mismatch"
			acc.Warnings = append(acc.Warnings, fmt.Sprintf(
				"扫测单 %s 实测频率 %g Hz 与该项目任何频带的实际频率不符，未参与判定", sheet.ID, sheet.Frequency))
		}
		acc.Sheets = append(acc.Sheets, sr)
	}
	for bi := range report.Bands {
		acc.Bands = append(acc.Bands, evaluateBand(in, report, bi, arcs, sheetBand, disabled, acc.Sheets))
	}
	return acc, nil
}

func validateAcceptanceInput(in Input) error {
	if in.WorkOrder == nil {
		return fmt.Errorf("提供扫测单时必须同时提供工单 work_order（门槛、因子精度、每度最大变化）")
	}
	wo := in.WorkOrder
	if !finite(wo.Threshold) || wo.Threshold <= 0 {
		return fmt.Errorf("工单因子门槛 threshold 须为正数")
	}
	if wo.FactorDecimals < 0 || wo.FactorDecimals > 6 {
		return fmt.Errorf("工单因子精度 factor_decimals 须在 0 到 6 之间")
	}
	if !finite(wo.MaxChangePerDegree) || wo.MaxChangePerDegree <= 0 {
		return fmt.Errorf("工单每度最大变化 max_change_per_degree 须为正数（线性传递功率/度）")
	}
	if len(wo.PlannedStations) > 120 {
		return fmt.Errorf("工单计划方位最多 120 个（事件网格求解规模限制）")
	}
	for _, a := range wo.PlannedStations {
		if !finite(a) || a < -360 || a > 360 {
			return fmt.Errorf("工单计划方位须位于 -360° 到 360°：%g", a)
		}
	}
	if len(in.Sweeps) > 32 {
		return fmt.Errorf("扫测单最多 32 张（联合约束求解规模限制）")
	}
	seen := make(map[string]bool, len(in.Sweeps))
	for i, sheet := range in.Sweeps {
		label := sheet.ID
		if strings.TrimSpace(label) == "" {
			label = fmt.Sprintf("第 %d 张", i+1)
		}
		if strings.TrimSpace(sheet.ID) == "" {
			return fmt.Errorf("第 %d 张扫测单缺少 id", i+1)
		}
		if seen[sheet.ID] {
			return fmt.Errorf("扫测单 id 重复：%s", sheet.ID)
		}
		seen[sheet.ID] = true
		if !finite(sheet.Frequency) || sheet.Frequency <= 0 {
			return fmt.Errorf("扫测单 %s 的实测频率无效", sheet.ID)
		}
		if !finite(sheet.StartAngle) || sheet.StartAngle < -360 || sheet.StartAngle > 360 ||
			!finite(sheet.EndAngle) || sheet.EndAngle < -360 || sheet.EndAngle > 360 {
			return fmt.Errorf("扫测单 %s 的起止角须位于 -360° 到 360°", sheet.ID)
		}
		if _, err := sweepDirection(sheet.Direction); err != nil {
			return fmt.Errorf("扫测单 %s：%w", sheet.ID, err)
		}
		if !finite(sheet.CumulativeMin) || !finite(sheet.CumulativeMax) ||
			sheet.CumulativeMin < 0 || sheet.CumulativeMax < sheet.CumulativeMin {
			return fmt.Errorf("扫测单 %s 的累计功率范围须满足 0 ≤ min ≤ max", sheet.ID)
		}
	}
	for _, id := range in.DisabledSweeps {
		if !seen[id] {
			return fmt.Errorf("停用记录引用了不存在的扫测单：%s", id)
		}
	}
	for _, event := range in.DisableLog {
		if !seen[event.SheetID] {
			return fmt.Errorf("停用记录引用了不存在的扫测单：%s", event.SheetID)
		}
		if event.Action != "disable" && event.Action != "enable" {
			return fmt.Errorf("停用记录动作无效：%s", event.Action)
		}
	}
	return nil
}

func sweepDirection(direction string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "inc", "increasing", "increase", "up", "+", "+1", "增大", "递增", "增加", "正向":
		return 1, nil
	case "dec", "decreasing", "decrease", "down", "-", "-1", "减小", "递减", "减少", "反向":
		return -1, nil
	default:
		return 0, fmt.Errorf("转动方向须为 inc（角度增大）或 dec（角度减小），收到 %q", direction)
	}
}

func freqMatches(sheetFreq, actual float64) bool {
	scale := math.Max(1, math.Max(math.Abs(sheetFreq), math.Abs(actual)))
	return math.Abs(sheetFreq-actual) <= 1e-6*scale
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func mod360(x float64) float64 {
	r := math.Mod(x, 360)
	if r < 0 {
		r += 360
	}
	return r
}

func angleNear(a, b float64) bool { return math.Abs(Normalize(a)-Normalize(b)) < 1e-7 }

func buildArc(sheet SweepSheet) (arcGeometry, error) {
	dir, err := sweepDirection(sheet.Direction)
	if err != nil {
		return arcGeometry{}, err
	}
	start := Normalize(sheet.StartAngle)
	end := Normalize(sheet.EndAngle)
	var length, lo, hi float64
	if dir > 0 {
		length = mod360(end - start)
		if length == 0 {
			length = 360 // 起止重合按整圈扫测处理
		}
		lo, hi = start, start+length
	} else {
		length = mod360(start - end)
		if length == 0 {
			length = 360
		}
		lo, hi = start-length, start
	}
	var pieces [][2]float64
	for k := -2; k <= 2; k++ {
		p0 := lo + 360*float64(k)
		p1 := hi + 360*float64(k)
		c0 := math.Max(p0, 0)
		c1 := math.Min(p1, 360)
		if c1-c0 > 1e-9 {
			pieces = append(pieces, [2]float64{c0, c1})
		}
	}
	sort.Slice(pieces, func(i, j int) bool { return pieces[i][0] < pieces[j][0] })
	return arcGeometry{
		direction:   dir,
		length:      length,
		crossesZero: len(pieces) > 1,
		pieces:      pieces,
	}, nil
}

func mergeStations(order WorkOrder, band *Band) []StationState {
	stations := make([]StationState, 0, len(band.Points)+len(order.PlannedStations))
	for _, point := range band.Points {
		stations = append(stations, StationState{
			Angle:      Normalize(point.Angle),
			Source:     "capture",
			Status:     point.Status,
			Credible:   point.Status == "measured" && point.GainDB != nil,
			GainDB:     point.GainDB,
			RelativeDB: point.RelativeDB,
		})
	}
	for _, planned := range order.PlannedStations {
		angle := Normalize(planned)
		exists := false
		for i := range stations {
			if angleNear(stations[i].Angle, angle) {
				exists = true
				break
			}
		}
		if !exists {
			stations = append(stations, StationState{
				Angle:  angle,
				Source: "planned",
				Status: "planned_missing",
			})
		}
	}
	sort.Slice(stations, func(i, j int) bool { return stations[i].Angle < stations[j].Angle })
	return stations
}

func axisReading(band *Band) (*Reading, float64, bool) {
	for i := range band.Points {
		point := &band.Points[i]
		if angleNear(point.Angle, 0) && point.Status == "measured" && point.GainDB != nil {
			return point, math.Pow(10, *point.GainDB/10), true
		}
	}
	return nil, 0, false
}

func evaluateBand(in Input, report *Report, bi int, arcs map[string]arcGeometry, sheetBand map[string]int, disabled map[string]bool, sheetReports []SheetReport) BandAcceptance {
	band := &report.Bands[bi]
	order := *in.WorkOrder
	ba := BandAcceptance{
		Requested:      band.Requested,
		Actual:         band.Actual,
		Gate:           order.Threshold,
		FactorDecimals: order.FactorDecimals,
		SheetIDs:       []string{},
		UsedSheetIDs:   []string{},
		Stations:       mergeStations(order, band),
	}
	_, axisPowerValue, axisOK := axisReading(band)
	if !axisOK {
		ba.AxisAvailable = false
		ba.Conclusion = VerdictPending
		ba.Reason = ReasonAxisUnavailable
		ba.Message = "缺少通过现有判据的 0° 轴向定点读数，无法建立轴向功率基准；该频带待查。"
		for _, sheet := range in.Sweeps {
			if bandIndex, ok := sheetBand[sheet.ID]; ok && bandIndex == bi {
				ba.SheetIDs = append(ba.SheetIDs, sheet.ID)
			}
		}
		return ba
	}
	ba.AxisAvailable = true
	ba.AxisPower = &axisPowerValue

	for _, sheet := range in.Sweeps {
		bandIndex, matches := sheetBand[sheet.ID]
		if !matches || bandIndex != bi {
			continue
		}
		ba.SheetIDs = append(ba.SheetIDs, sheet.ID)
		normMin := sheet.CumulativeMin / axisPowerValue
		normMax := sheet.CumulativeMax / axisPowerValue
		for i := range sheetReports {
			if sheetReports[i].ID == sheet.ID {
				sheetReports[i].NormalizedMin = &normMin
				sheetReports[i].NormalizedMax = &normMax
			}
		}
		if !disabled[sheet.ID] {
			ba.UsedSheetIDs = append(ba.UsedSheetIDs, sheet.ID)
		}
	}
	// The engine grid is stable across reviewer disable toggles: it is built
	// from every frequency-matching sheet's endpoints; only active sheets add
	// constraints. This keeps recomputed ranges nested when a sheet is removed.
	allMatching := make([]SweepSheet, 0)
	for _, sheet := range in.Sweeps {
		if bandIndex, matches := sheetBand[sheet.ID]; matches && bandIndex == bi {
			allMatching = append(allMatching, sheet)
		}
	}
	engine := newBandEngine(order, in.MaxGap, ba.Stations, axisPowerValue, allMatching, arcs)
	result, feasible := engine.solve(ba.UsedSheetIDs)
	if !feasible {
		ba.Conclusion = VerdictConflict
		ba.Reason = ReasonInconsistent
		ba.Message = "已证无解：不存在一条同时满足在用扫测单、可信定点、整圈非负与每度最大变化限制的功率曲线。"
		ba.Conflicts = diagnoseConflict(engine, ba.UsedSheetIDs, ba.Stations)
		return ba
	}
	if result.minI <= 0 || !finite(result.minI) || !finite(result.maxI) || result.maxI < result.minI-1e-9 {
		ba.Conclusion = VerdictPending
		ba.Reason = ReasonInsufficient
		ba.Message = "约束不足以给出有限且一致的整圈积分范围；该频带待查。"
		return ba
	}
	dLo := 360 / result.maxI
	dHi := 360 / result.minI
	integralMin, integralMax := result.minI, result.maxI
	provenMin, provenMax := dLo, dHi
	reportedMin := roundToPrecision(dLo, order.FactorDecimals, false)
	reportedMax := roundToPrecision(dHi, order.FactorDecimals, true)
	ba.IntegralMin, ba.IntegralMax = &integralMin, &integralMax
	ba.ProvenMin, ba.ProvenMax = &provenMin, &provenMax
	ba.FactorMin, ba.FactorMax = &reportedMin, &reportedMax
	switch {
	case dLo >= order.Threshold-1e-7:
		ba.Conclusion = VerdictPass
		ba.Reason = ReasonRangeAbove
		ba.Message = fmt.Sprintf("可证明的因子范围下限 %.4f 不低于门槛 %g，整段达标。", dLo, order.Threshold)
	case dHi < order.Threshold-1e-7:
		ba.Conclusion = VerdictFail
		ba.Reason = ReasonRangeBelow
		ba.Message = fmt.Sprintf("可证明的因子范围上限 %.4f 低于门槛 %g，整段未达标。", dHi, order.Threshold)
	default:
		ba.Conclusion = VerdictPending
		ba.Reason = ReasonThresholdCrossed
		ba.Message = fmt.Sprintf("可证明的因子范围 [%.4f, %.4f] 跨过门槛 %g（或证据不足），不能签发。", dLo, dHi, order.Threshold)
	}
	return ba
}

type solveResult struct {
	minI, maxI float64
}

func newBandEngine(order WorkOrder, maxGap float64, stations []StationState, axisPower float64, sheets []SweepSheet, arcs map[string]arcGeometry) *bandEngine {
	e := &bandEngine{
		order:     order,
		axisPower: axisPower,
		mq:        order.MaxChangePerDegree / axisPower,
		maxGap:    maxGap,
		stations:  stations,
		qByNode:   map[int]float64{},
		sheetList: sheets,
		arcs:      arcs,
	}
	rawAngles := make([]float64, 0, len(stations)+2*len(sheets))
	for _, st := range stations {
		rawAngles = append(rawAngles, st.Angle)
	}
	for _, sheet := range sheets {
		rawAngles = append(rawAngles, Normalize(sheet.StartAngle), Normalize(sheet.EndAngle))
	}
	sort.Float64s(rawAngles)
	for _, angle := range rawAngles {
		angle = Normalize(angle)
		if len(e.nodes) == 0 || math.Abs(angle-e.nodes[len(e.nodes)-1]) > 1e-7 {
			e.nodes = append(e.nodes, angle)
		}
	}
	n := len(e.nodes)
	for k := 0; k < n-1; k++ {
		e.segments = append(e.segments, gridSegment{i: k, j: k + 1, a: e.nodes[k], b: e.nodes[k+1]})
	}
	if n > 1 {
		e.segments = append(e.segments, gridSegment{i: n - 1, j: 0, a: e.nodes[n-1], b: 360})
	} else if n == 1 {
		e.segments = append(e.segments, gridSegment{i: 0, j: 0, a: e.nodes[0], b: e.nodes[0] + 360})
	}
	e.nodeCoefI = make([]float64, n)
	for _, seg := range e.segments {
		w := seg.b - seg.a
		e.nodeCoefI[seg.i] += w / 2
		e.nodeCoefI[seg.j] += w / 2
	}
	for _, st := range stations {
		if !st.Credible || st.RelativeDB == nil {
			continue
		}
		if idx, ok := e.nodeIndex(st.Angle); ok {
			e.qByNode[idx] = math.Pow(10, *st.RelativeDB/10)
		}
	}
	return e
}

func (e *bandEngine) nodeIndex(angle float64) (int, bool) {
	best := -1
	bestDist := math.Inf(1)
	for i, node := range e.nodes {
		d := math.Abs(node - Normalize(angle))
		if d < bestDist {
			bestDist, best = d, i
		}
	}
	if best >= 0 && bestDist < 1e-6 {
		return best, true
	}
	return -1, false
}

func (e *bandEngine) qAtAngle(angle float64) (float64, bool) {
	if idx, ok := e.nodeIndex(angle); ok {
		q, known := e.qByNode[idx]
		return q, known
	}
	return 0, false
}

// buildRows constructs the LP rows for the given active sheet ids. The fixed
// point anchors, the interpolation rule and the slew/non-negativity model are
// always present.
func (e *bandEngine) buildRows(active map[string]bool) []lpRow {
	n := len(e.nodes)
	rows := make([]lpRow, 0)
	addEquality := func(node int, value float64) {
		coeff := make([]float64, n)
		coeff[node] = 1
		rows = append(rows, lpRow{coeff: coeff, op: lpEQ, rhs: value})
	}
	// 1) Credible fixed readings anchor the curve exactly.
	for idx, q := range e.qByNode {
		addEquality(idx, q)
	}
	// 2) Linear interpolation between adjacent credible points is allowed only
	//    when the angular distance qualifies AND no planned-missing or failed
	//    station lies strictly on the arc.
	credAngles := make([]float64, 0)
	for _, st := range e.stations {
		if st.Credible {
			credAngles = append(credAngles, st.Angle)
		}
	}
	sort.Float64s(credAngles)
	for pos, a := range credAngles {
		b := credAngles[(pos+1)%len(credAngles)]
		var distance, ua, ub float64
		var onArc func(theta float64) bool
		if b > a {
			distance = b - a
			ua, ub = a, b
			onArc = func(t float64) bool { return t > a+1e-7 && t < b-1e-7 }
		} else {
			distance = 360 - a + b
			ua, ub = a, b+360
			onArc = func(t float64) bool { return t > a+1e-7 || t < b-1e-7 }
		}
		blocked := false
		for _, st := range e.stations {
			if onArc(st.Angle) && !st.Credible {
				blocked = true
				break
			}
		}
		if distance > e.maxGap+1e-9 || blocked {
			continue
		}
		qa, _ := e.qAtAngle(a)
		qb, _ := e.qAtAngle(b)
		for k, theta := range e.nodes {
			var inside bool
			var u float64
			if b > a {
				inside = theta > a+1e-7 && theta < b-1e-7
				u = theta
			} else {
				inside = theta > a+1e-7 || theta < b-1e-7
				if theta < b {
					u = theta + 360
				} else {
					u = theta
				}
			}
			if !inside {
				continue
			}
			qv := qa + (qb-qa)*(u-ua)/(ub-ua)
			addEquality(k, qv)
		}
	}
	// 3) Non-negative node powers are variable bounds (x >= 0 in the LP).
	//    The per-degree slew limit applies to every segment, including the
	//    wrap segment across 0°.
	for _, seg := range e.segments {
		w := seg.b - seg.a
		limit := e.mq * w
		up := make([]float64, n)
		up[seg.i], up[seg.j] = 1, -1
		rows = append(rows, lpRow{coeff: up, op: lpLE, rhs: limit})
		down := make([]float64, n)
		down[seg.i], down[seg.j] = -1, 1
		rows = append(rows, lpRow{coeff: down, op: lpLE, rhs: limit})
	}
	// 4) Each active sweep sheet contributes its arc cumulative range as two
	//    linear (trapezoid, exact for the piecewise-linear curve) constraints.
	for _, sheet := range e.sheetList {
		if !active[sheet.ID] {
			continue
		}
		arc := e.arcs[sheet.ID]
		coeff := make([]float64, n)
		for _, seg := range e.segments {
			w := seg.b - seg.a
			covered := false
			for _, piece := range arc.pieces {
				overlap := math.Min(seg.b, piece[1]) - math.Max(seg.a, piece[0])
				if overlap >= w-1e-9 {
					covered = true
					break
				}
			}
			if covered {
				coeff[seg.i] += w / 2
				coeff[seg.j] += w / 2
			}
		}
		rows = append(rows, lpRow{coeff: append([]float64(nil), coeff...), op: lpLE, rhs: sheet.CumulativeMax / e.axisPower})
		neg := make([]float64, n)
		for i, v := range coeff {
			neg[i] = -v
		}
		rows = append(rows, lpRow{coeff: neg, op: lpLE, rhs: -sheet.CumulativeMin / e.axisPower})
	}
	return rows
}

func (e *bandEngine) solve(activeIDs []string) (solveResult, bool) {
	active := make(map[string]bool, len(activeIDs))
	for _, id := range activeIDs {
		active[id] = true
	}
	rows := e.buildRows(active)
	minI, _, okMin := solveLP(len(e.nodes), rows, e.nodeCoefI)
	if !okMin {
		return solveResult{}, false
	}
	negCoef := make([]float64, len(e.nodeCoefI))
	for i, v := range e.nodeCoefI {
		negCoef[i] = -v
	}
	maxNeg, _, okMax := solveLP(len(e.nodes), rows, negCoef)
	if !okMax {
		return solveResult{}, false
	}
	return solveResult{minI: minI, maxI: -maxNeg}, true
}

func (e *bandEngine) feasible(activeIDs []string) bool {
	_, ok := e.solve(activeIDs)
	return ok
}

// diagnoseConflict localizes the impossibility: fixed points versus the work
// order first, then a sheet against the fixed evidence, then a minimal
// incompatible subset of sheets (with all pairwise conflicts).
func diagnoseConflict(e *bandEngine, activeIDs []string, stations []StationState) []Conflict {
	if !e.feasible(nil) {
		angles := make([]float64, 0)
		for _, st := range stations {
			if st.Credible {
				angles = append(angles, st.Angle)
			}
		}
		sort.Float64s(angles)
		pairs := make([][2]float64, 0)
		for i := 0; i < len(angles); i++ {
			qi, _ := e.qAtAngle(angles[i])
			for j := i + 1; j < len(angles); j++ {
				qj, _ := e.qAtAngle(angles[j])
				d := circularDistance(angles[i], angles[j])
				if math.Abs(qi-qj) > e.mq*d+1e-7 {
					pairs = append(pairs, [2]float64{angles[i], angles[j]})
				}
			}
		}
		return []Conflict{{
			Kind:          "fixed_points",
			StationAngles: angles,
			Message: fmt.Sprintf("可信定点读数与工单每度最大变化 %g（轴向基准换算后 %g/度）不相容；不能同时成立的定点对：%v。",
				e.order.MaxChangePerDegree, e.mq, formatPairs(pairs)),
		}}
	}
	var sheetVsFixed []string
	for _, id := range activeIDs {
		if !e.feasible([]string{id}) {
			sheetVsFixed = append(sheetVsFixed, id)
		}
	}
	if len(sheetVsFixed) > 0 {
		return []Conflict{{
			Kind:     "sheet_vs_fixed",
			SheetIDs: sheetVsFixed,
			Message: fmt.Sprintf("扫测单 %s 单独与可信定点、非负及每度变化限制即无法由同一条功率曲线解释；请核对该单的频率、角弧、方向或累计范围。",
				strings.Join(sheetVsFixed, "、")),
			StationAngles: relatedStations(e, sheetVsFixed, stations),
		}}
	}
	pairConflicts := make([][]string, 0)
	for i := 0; i < len(activeIDs); i++ {
		for j := i + 1; j < len(activeIDs); j++ {
			if !e.feasible([]string{activeIDs[i], activeIDs[j]}) {
				pairConflicts = append(pairConflicts, []string{activeIDs[i], activeIDs[j]})
			}
		}
	}
	core := append([]string(nil), activeIDs...)
	for i := 0; i < len(core); i++ {
		rest := make([]string, 0, len(core)-1)
		for j, id := range core {
			if j != i {
				rest = append(rest, id)
			}
		}
		if !e.feasible(rest) {
			core = append(core[:i], core[i+1:]...)
			i--
		}
	}
	return []Conflict{{
		Kind:          "sheets",
		SheetIDs:      core,
		PairConflicts: pairConflicts,
		StationAngles: relatedStations(e, core, stations),
		Message: fmt.Sprintf("扫测单 %s 各自与定点相容，却不能由同一条功率曲线同时解释（两两冲突：%s）；已证无解，请停用或更正其中测量单。",
			strings.Join(core, "、"), formatStringPairs(pairConflicts)),
	}}
}

func relatedStations(e *bandEngine, ids []string, stations []StationState) []float64 {
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	angles := make([]float64, 0)
	for _, sheet := range e.sheetList {
		if !wanted[sheet.ID] {
			continue
		}
		arc := e.arcs[sheet.ID]
		for _, st := range stations {
			for _, piece := range arc.pieces {
				if st.Angle >= piece[0]-1e-7 && st.Angle <= piece[1]+1e-7 {
					angles = append(angles, st.Angle)
					break
				}
			}
		}
	}
	sort.Float64s(angles)
	unique := angles[:0]
	for _, a := range angles {
		if len(unique) == 0 || math.Abs(unique[len(unique)-1]-a) > 1e-7 {
			unique = append(unique, a)
		}
	}
	return unique
}

func circularDistance(a, b float64) float64 {
	d := math.Abs(Normalize(a) - Normalize(b))
	if d > 180 {
		d = 360 - d
	}
	return d
}

func roundToPrecision(v float64, decimals int, up bool) float64 {
	scale := math.Pow10(decimals)
	if up {
		return math.Ceil(v*scale-1e-9) / scale
	}
	return math.Floor(v*scale+1e-9) / scale
}

func formatPairs(pairs [][2]float64) string {
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, fmt.Sprintf("(%g°,%g°)", p[0], p[1]))
	}
	return strings.Join(parts, "、")
}

func formatStringPairs(pairs [][]string) string {
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, fmt.Sprintf("[%s 与 %s]", p[0], p[1]))
	}
	return strings.Join(parts, "、")
}
