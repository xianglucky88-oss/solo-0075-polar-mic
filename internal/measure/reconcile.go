package measure

// Joint reconciliation of the horizontal and vertical mountings of one
// microphone.  Each mounting carries its own zero-forward, turning direction,
// finite angle-correction range and the fixed gain-error range of its
// independent electrical reference.  One correction per mounting and one
// gain difference between the two runs must explain every checked frequency
// on the two physical rays the orthogonal planes share: front (0°) and back
// (180°).
//
// Levels are in dB.  A ray level is read only from a direct valid record or
// from two valid neighbours that are adjacent on the physical circle and no
// more than max_gap apart; anything else leaves the ray unevidenced rather
// than guessed.  A band whose feasible corrections leave a covered azimuth
// free to move farther than the coverage limit is undetermined; a band where
// no shared correction exists is a conflict naming the ray and frequency.
// Only signed bands expose coverage, measured from the shared positive axis,
// and only at azimuths that were actually recorded.

import (
	"fmt"
	"math"
	"sort"
)

type ReconcileInput struct {
	FFT              int       `json:"fft"`
	Frequencies      []float64 `json:"frequencies"`
	MinimumCoherence float64   `json:"minimum_coherence"`
	MaxGap           float64   `json:"max_gap"`
	Tolerances       []float64 `json:"tolerances"`
	CoverageLimit    float64   `json:"coverage_limit"`
	Horizontal       Mount     `json:"horizontal"`
	Vertical         Mount     `json:"vertical"`
}

type Mount struct {
	ID       string    `json:"id"`
	Plane    string    `json:"plane"`
	Forward  float64   `json:"forward"`
	Sense    float64   `json:"sense"`
	MinAngle float64   `json:"min_angle"`
	MaxAngle float64   `json:"max_angle"`
	MinGain  float64   `json:"min_gain"`
	MaxGain  float64   `json:"max_gain"`
	Captures []Capture `json:"captures"`
}

const (
	RayFront = "front"
	RayBack  = "back"
)

func rayAngle(ray string) float64 {
	if ray == RayBack {
		return 180
	}
	return 0
}

// circularSpan is the smallest arc that contains the given signed azimuths.
// Pairs that straddle 0° are measured across that crossing, not by a naive
// difference of bounds.
func circularSpan(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	sortedAngles := make([]float64, len(values))
	for i, v := range values {
		sortedAngles[i] = Normalize(v)
	}
	sort.Float64s(sortedAngles)
	largest := 0.0
	for i := range sortedAngles {
		next := sortedAngles[(i+1)%len(sortedAngles)]
		gap := math.Mod(next-sortedAngles[i]+360, 360)
		largest = math.Max(largest, gap)
	}
	return 360 - largest
}

func rayLabel(ray string) string {
	if ray == RayBack {
		return "背轴"
	}
	return "正轴"
}

func ordered(lo, hi float64) (float64, float64) {
	if lo > hi {
		return hi, lo
	}
	return lo, hi
}

func angleDistance(a, b float64) float64 {
	d := math.Mod(math.Abs(a-b), 360)
	if d > 180 {
		d = 360 - d
	}
	return d
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

type Interval struct {
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
}

func fp(v float64) *float64 { return &v }

func bounded(lo, hi float64) *Interval {
	return &Interval{Min: fp(lo), Max: fp(hi)}
}

type RaySide struct {
	Covered    bool     `json:"covered"`
	Missing    bool     `json:"missing"`
	Unstable   bool     `json:"unstable,omitempty"`
	LevelDB    *float64 `json:"level_db"`
	LevelMinDB *float64 `json:"level_min_db,omitempty"`
	LevelMaxDB *float64 `json:"level_max_db,omitempty"`
	Bracket    *float64 `json:"bracket_deg,omitempty"`
}

type RayEvidence struct {
	Ray           string   `json:"ray"`
	Angle         float64  `json:"angle"`
	Status        string   `json:"status"` // proven / partial / unevidenced / unstable
	Horizontal    RaySide  `json:"horizontal"`
	Vertical      RaySide  `json:"vertical"`
	Difference    *float64 `json:"difference_db"`
	DifferenceMin *float64 `json:"difference_min_db,omitempty"`
	DifferenceMax *float64 `json:"difference_max_db,omitempty"`
}

// CoveragePoint is one actually recorded azimuth on a signed band, measured
// from the shared positive axis.  Directions between the two sections that
// were never recorded receive no value.
type CoveragePoint struct {
	Mount         string  `json:"mount"`
	Plane         string  `json:"plane"`
	Nominal       float64 `json:"nominal_deg"`
	Angle         float64 `json:"angle_deg"`
	AngleMin      float64 `json:"angle_min_deg"`
	AngleMax      float64 `json:"angle_max_deg"`
	RelativeDB    float64 `json:"relative_db"`
	RelativeMinDB float64 `json:"relative_min_db"`
	RelativeMaxDB float64 `json:"relative_max_db"`
	Ray           string  `json:"ray,omitempty"`
	Capture       int     `json:"capture"`
}

type BandReconcile struct {
	Frequency float64         `json:"frequency"`
	Status    string          `json:"status"`
	Reason    string          `json:"reason,omitempty"`
	AxisDB    *float64        `json:"axis_db"`
	GainDiff  *float64        `json:"gain_difference_db"`
	GainMinDB *float64        `json:"gain_min_db,omitempty"`
	GainMaxDB *float64        `json:"gain_max_db,omitempty"`
	Front     RayEvidence     `json:"front"`
	Back      RayEvidence     `json:"back"`
	Coverage  []CoveragePoint `json:"coverage"`
}

type Conflict struct {
	Frequency float64 `json:"frequency"`
	Ray       string  `json:"ray"`
	Kind      string  `json:"kind"`
	Detail    string  `json:"detail"`
}

type MountSummary struct {
	ID       string   `json:"id"`
	Plane    string   `json:"plane"`
	Forward  float64  `json:"forward"`
	Sense    float64  `json:"sense"`
	MinAngle float64  `json:"min_angle"`
	MaxAngle float64  `json:"max_angle"`
	MinGain  float64  `json:"min_gain"`
	MaxGain  float64  `json:"max_gain"`
	Captures []string `json:"captures"`
}

type ReconcileReport struct {
	Frequencies      []float64       `json:"frequencies"`
	MaxGap           float64         `json:"max_gap"`
	Tolerances       []float64       `json:"tolerances"`
	CoverageLimit    float64         `json:"coverage_limit"`
	Status           string          `json:"status"`
	SolutionFamilies int             `json:"solution_families"`
	Candidates       int             `json:"candidates"`
	GainDifference   *Interval       `json:"gain_difference"`
	CorrectionH      *Interval       `json:"correction_horizontal"`
	CorrectionV      *Interval       `json:"correction_vertical"`
	ChosenH          *float64        `json:"chosen_correction_horizontal"`
	ChosenV          *float64        `json:"chosen_correction_vertical"`
	ChosenGain       *float64        `json:"chosen_gain_difference"`
	Bands            []BandReconcile `json:"bands"`
	Conflicts        []Conflict      `json:"conflicts,omitempty"`
	Mounts           []MountSummary  `json:"mounts"`
}

type sample struct {
	nominal float64
	base    float64
	gain    *float64
	capture int
}

type bandTable struct {
	points []sample
}

type rayReading struct {
	covered    bool
	level      float64
	bracketing float64
}

func tableFor(m Mount, levels map[float64]*float64, captures map[float64]int) bandTable {
	points := make([]sample, 0, len(levels))
	for nominal, gain := range levels {
		points = append(points, sample{nominal: nominal, base: Normalize(m.Sense * nominal), gain: gain, capture: captures[nominal]})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].base < points[j].base })
	return bandTable{points: points}
}

// rayAt linearly interpolates a mounting's dB level on a shared ray.  Only a
// direct valid record or a pair of valid adjacent physical samples may take
// part, and the pair may not straddle more than maxGap.  A missing sample on
// either side leaves the ray unevidenced rather than guessed.
func rayAt(m Mount, table bandTable, correction float64, ray string, maxGap float64) rayReading {
	if len(table.points) == 0 {
		return rayReading{}
	}
	shift := Normalize(correction - m.Sense*m.Forward)
	target := rayAngle(ray)
	for _, p := range table.points {
		if angleDistance(Normalize(p.base+shift), target) < 1e-7 {
			if p.gain == nil {
				return rayReading{}
			}
			return rayReading{covered: true, level: *p.gain}
		}
	}
	for i := range table.points {
		a := table.points[i]
		b := table.points[(i+1)%len(table.points)]
		pa := Normalize(a.base + shift)
		pb := Normalize(b.base + shift)
		span := math.Mod(pb-pa+360, 360)
		if span <= 0 || span > maxGap || a.gain == nil || b.gain == nil {
			continue
		}
		offset := math.Mod(target-pa+360, 360)
		if offset <= span+1e-9 {
			value := *a.gain
			if offset > 0 && offset < span {
				value += (*b.gain - *a.gain) * offset / span
			}
			return rayReading{covered: true, level: value, bracketing: span}
		}
	}
	return rayReading{}
}

type mountData struct {
	mount    Mount
	levels   []map[float64]*float64
	captures []map[float64]int
	tables   []bandTable
}

func loadMount(m Mount, fft int, frequencies []float64, minimum float64) (mountData, error) {
	out := mountData{mount: m}
	out.levels = make([]map[float64]*float64, len(frequencies))
	out.captures = make([]map[float64]int, len(frequencies))
	for i := range frequencies {
		out.levels[i] = map[float64]*float64{}
		out.captures[i] = map[float64]int{}
	}
	rates := map[int]bool{}
	for index, capture := range m.Captures {
		recording, err := DecodeWAV(capture.WAV)
		if err != nil {
			return out, fmt.Errorf("%s %g°：%w", m.ID, capture.Angle, err)
		}
		rates[recording.Rate] = true
		spectra, _, windows, err := analyze(recording, fft, frequencies)
		if err != nil {
			return out, fmt.Errorf("%s %g°：%w", m.ID, capture.Angle, err)
		}
		nominal := Normalize(capture.Angle)
		for i, sum := range spectra {
			row := aggregate(sum, windows, fft, minimum)
			out.captures[i][nominal] = index
			if recording.Clips > 0 || row.Status != "measured" {
				out.levels[i][nominal] = nil
				continue
			}
			value := *row.GainDB
			out.levels[i][nominal] = &value
		}
	}
	if len(rates) > 1 {
		return out, fmt.Errorf("%s的录音须使用同采样率", m.ID)
	}
	out.tables = make([]bandTable, len(frequencies))
	for i := range frequencies {
		out.tables[i] = tableFor(m, out.levels[i], out.captures[i])
	}
	return out, nil
}

func validateReconcile(in ReconcileInput) error {
	if in.FFT < 128 || in.FFT > 4096 || (in.FFT&(in.FFT-1)) != 0 {
		return fmt.Errorf("窗长须为 128 至 4096 的二次幂")
	}
	if in.MinimumCoherence < 0 || in.MinimumCoherence > 1 {
		return fmt.Errorf("相干门限应在 0 到 1 之间")
	}
	if in.MaxGap < 5 || in.MaxGap > 180 {
		return fmt.Errorf("最大插值角距应在 5° 到 180° 之间")
	}
	if len(in.Frequencies) < 1 || len(in.Frequencies) > 12 {
		return fmt.Errorf("需提供 1 至 12 个频点")
	}
	for i, hz := range in.Frequencies {
		if hz < 20 || hz > 40000 || (i > 0 && hz <= in.Frequencies[i-1]) {
			return fmt.Errorf("频点必须严格递增且在 20 至 40000 Hz")
		}
	}
	if len(in.Tolerances) != len(in.Frequencies) {
		return fmt.Errorf("每个频点须给出一个允许声压级差")
	}
	for _, t := range in.Tolerances {
		if t < 0 || t > 20 {
			return fmt.Errorf("允许声压级差应在 0 到 20 dB")
		}
	}
	if in.CoverageLimit <= 0 || in.CoverageLimit > 90 {
		return fmt.Errorf("覆盖边界容许变化应在 0 至 90°")
	}
	if err := validateMount("水平面", in.Horizontal); err != nil {
		return err
	}
	return validateMount("竖直面", in.Vertical)
}

func validateMount(label string, m Mount) error {
	if len(m.Captures) < 3 || len(m.Captures) > 24 {
		return fmt.Errorf("%s需提供 3 至 24 个方位", label)
	}
	if m.Sense != 1 && m.Sense != -1 {
		return fmt.Errorf("%s的旋转朝向须为 1 或 -1", label)
	}
	if m.Forward < -360 || m.Forward > 360 {
		return fmt.Errorf("%s的零标正向超出范围", label)
	}
	lo, hi := ordered(m.MinAngle, m.MaxAngle)
	if lo < -180 || hi > 180 || hi-lo < 0.001 {
		return fmt.Errorf("%s的角度修正范围无效", label)
	}
	gLo, gHi := ordered(m.MinGain, m.MaxGain)
	if gLo < -40 || gHi > 40 || gHi-gLo <= 0 {
		return fmt.Errorf("%s的增益误差范围无效", label)
	}
	seen := map[float64]bool{}
	for _, c := range m.Captures {
		if c.Angle < -360 || c.Angle > 360 {
			return fmt.Errorf("%s的方位必须位于 -360° 到 360°", label)
		}
		n := Normalize(c.Angle)
		if seen[n] {
			return fmt.Errorf("%s的记录角度重复或过近", label)
		}
		seen[n] = true
	}
	return nil
}

func gridValues(lo, hi float64) []float64 {
	steps := int(math.Ceil((hi - lo) / 0.25))
	if steps < 24 {
		steps = 24
	}
	if steps > 400 {
		steps = 400
	}
	values := make([]float64, steps+1)
	for i := range values {
		values[i] = lo + (hi-lo)*float64(i)/float64(steps)
	}
	return values
}

func summary(m Mount) MountSummary {
	var captures []string
	for _, c := range m.Captures {
		captures = append(captures, fmt.Sprintf("%g°", Normalize(c.Angle)))
	}
	return MountSummary{
		ID: m.ID, Plane: m.Plane, Forward: m.Forward, Sense: m.Sense,
		MinAngle: m.MinAngle, MaxAngle: m.MaxAngle, MinGain: m.MinGain, MaxGain: m.MaxGain,
		Captures: captures,
	}
}

type item struct {
	band int
	ray  string
}

type cell struct {
	ch, cv float64
	gLo    float64
	gHi    float64
}

type solver struct {
	in          ReconcileInput
	left, right mountData
	hGrid       []float64
	vGrid       []float64
	cols        int
	items       []item
	diffs       []float64
	coveredItem []bool
	gLo, gHi    float64
}

func (s *solver) prepare() {
	s.cols = len(s.vGrid)
	s.items = make([]item, 0, 2*len(s.in.Frequencies))
	for band := range s.in.Frequencies {
		s.items = append(s.items, item{band: band, ray: RayFront}, item{band: band, ray: RayBack})
	}
	n := len(s.hGrid) * len(s.vGrid)
	s.diffs = make([]float64, n*len(s.items))
	s.coveredItem = make([]bool, n*len(s.items))
	for i, ch := range s.hGrid {
		for j, cv := range s.vGrid {
			k := i*s.cols + j
			for t, it := range s.items {
				h := rayAt(s.left.mount, s.left.tables[it.band], ch, it.ray, s.in.MaxGap)
				v := rayAt(s.right.mount, s.right.tables[it.band], cv, it.ray, s.in.MaxGap)
				if !h.covered || !v.covered {
					continue
				}
				index := k*len(s.items) + t
				s.diffs[index] = h.level - v.level
				s.coveredItem[index] = true
			}
		}
	}
}

// feasible marks the cells whose shared gain difference explains every
// supplied item; it also returns the per-cell gain interval.
func (s *solver) feasible(indices []int) (set []bool, gLo, gHi []float64, count int) {
	n := len(s.hGrid) * len(s.vGrid)
	set = make([]bool, n)
	gLo = make([]float64, n)
	gHi = make([]float64, n)
	for k := 0; k < n; k++ {
		lo, hi := s.gLo, s.gHi
		ok := true
		for _, t := range indices {
			index := k*len(s.items) + t
			if !s.coveredItem[index] {
				continue
			}
			tol := s.in.Tolerances[s.items[t].band]
			lo = math.Max(lo, s.diffs[index]-tol)
			hi = math.Min(hi, s.diffs[index]+tol)
			if lo > hi+1e-12 {
				ok = false
				break
			}
		}
		if ok {
			set[k] = true
			gLo[k], gHi[k] = lo, hi
			count++
		}
	}
	return
}

func allIndices(n int) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	return idx
}

func anyOf(set []bool) bool {
	for _, ok := range set {
		if ok {
			return true
		}
	}
	return false
}

func (s *solver) families(set []bool) int {
	stamp := make([]int, len(set))
	family := 0
	for k := range set {
		if !set[k] || stamp[k] != 0 {
			continue
		}
		family++
		stack := []int{k}
		stamp[k] = family
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			i, j := cur/s.cols, cur%s.cols
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				ni, nj := i+d[0], j+d[1]
				if ni < 0 || nj < 0 || ni >= len(s.hGrid) || nj >= len(s.vGrid) {
					continue
				}
				nk := ni*s.cols + nj
				if set[nk] && stamp[nk] == 0 {
					stamp[nk] = family
					stack = append(stack, nk)
				}
			}
		}
	}
	return family
}

func (s *solver) cell(k int) cell {
	return cell{ch: s.hGrid[k/s.cols], cv: s.vGrid[k%s.cols]}
}

func (s *solver) correctionRanges(set []bool) (hLo, hHi, vLo, vHi float64, ok bool) {
	hLo, vLo = math.Inf(1), math.Inf(1)
	hHi, vHi = math.Inf(-1), math.Inf(-1)
	for k, on := range set {
		if !on {
			continue
		}
		c := s.cell(k)
		hLo, hHi = math.Min(hLo, c.ch), math.Max(hHi, c.ch)
		vLo, vHi = math.Min(vLo, c.cv), math.Max(vHi, c.cv)
		ok = true
	}
	return
}

// steady selects the feasible cell whose signed azimuths move least, and
// among equal cells the one nearest the middle of the correction ranges.

type sideStat struct {
	solutions int
	covered   int
	has       bool
	min       float64
	max       float64
	bracket   float64
}

func (st *sideStat) add(r rayReading, level float64) {
	st.solutions++
	if !r.covered {
		return
	}
	st.covered++
	if !st.has {
		st.has, st.min, st.max, st.bracket = true, level, level, r.bracketing
		return
	}
	st.min = math.Min(st.min, level)
	st.max = math.Max(st.max, level)
	st.bracket = math.Max(st.bracket, r.bracketing)
}

func (st *sideStat) side() RaySide {
	out := RaySide{
		Covered:  st.covered == st.solutions && st.solutions > 0,
		Missing:  st.covered == 0,
		Unstable: st.covered > 0 && st.covered < st.solutions,
	}
	if !st.has {
		return out
	}
	lo, hi := st.min, st.max
	mid := (lo + hi) / 2
	out.LevelMinDB, out.LevelMaxDB, out.LevelDB = fp(lo), fp(hi), fp(mid)
	if st.bracket > 0 {
		out.Bracket = fp(st.bracket)
	}
	return out
}

type mountPoint struct {
	mount    string
	plane    string
	nominal  float64
	capture  int
	relMin   float64
	relMax   float64
	angleMin float64
	angleMax float64
	has      bool
}

func (p *mountPoint) add(rel, angle float64) {
	if !p.has {
		p.has = true
		p.relMin, p.relMax, p.angleMin, p.angleMax = rel, rel, angle, angle
		return
	}
	p.relMin, p.relMax = math.Min(p.relMin, rel), math.Max(p.relMax, rel)
	p.angleMin, p.angleMax = math.Min(p.angleMin, angle), math.Max(p.angleMax, angle)
}

type bandStat struct {
	rays        [2][2]sideStat
	diffs       [2]sideStat
	edges       [2][2]float64
	points      [2]map[float64]*mountPoint
	solutions   int
	left, right mountData
}

func newBandStat(left, right mountData) *bandStat {
	st := &bandStat{left: left, right: right}
	for m := 0; m < 2; m++ {
		st.edges[m] = [2]float64{math.Inf(1), math.Inf(-1)}
		st.points[m] = map[float64]*mountPoint{}
	}
	return st
}

func (st *bandStat) observe(s *solver, ch, cv, gain float64, band int) {
	st.solutions++
	hf := rayAt(s.left.mount, s.left.tables[band], ch, RayFront, s.in.MaxGap)
	vf := rayAt(s.right.mount, s.right.tables[band], cv, RayFront, s.in.MaxGap)
	hb := rayAt(s.left.mount, s.left.tables[band], ch, RayBack, s.in.MaxGap)
	vb := rayAt(s.right.mount, s.right.tables[band], cv, RayBack, s.in.MaxGap)
	st.rays[0][0].add(hf, hf.level)
	st.rays[0][1].add(vf, vf.level+gain)
	st.rays[1][0].add(hb, hb.level)
	st.rays[1][1].add(vb, vb.level+gain)
	if hf.covered && vf.covered {
		st.diffs[0].add(rayReading{covered: true}, hf.level-vf.level)
	}
	if hb.covered && vb.covered {
		st.diffs[1].add(rayReading{covered: true}, hb.level-vb.level)
	}
	var axis float64
	switch {
	case hf.covered:
		axis = hf.level
	case vf.covered:
		axis = vf.level + gain
	default:
		return
	}
	for m, data := range []mountData{s.left, s.right} {
		shift, extra := ch, 0.0
		if m == 1 {
			shift, extra = cv, gain
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for nominal, value := range data.levels[band] {
			if value == nil {
				continue
			}
			angle := signed(Normalize(data.mount.Sense*(nominal-data.mount.Forward) + shift))
			lo, hi = math.Min(lo, angle), math.Max(hi, angle)
			rel := *value + extra - axis
			p := st.points[m][nominal]
			if p == nil {
				p = &mountPoint{mount: data.mount.ID, plane: data.mount.Plane, nominal: nominal, capture: data.captures[band][nominal]}
				st.points[m][nominal] = p
			}
			p.add(rel, angle)
		}
		if !math.IsInf(lo, 1) {
			st.edges[m][0] = math.Min(st.edges[m][0], lo)
			st.edges[m][1] = math.Max(st.edges[m][1], hi)
		}
	}
}

func buildRay(st *bandStat, ray int) RayEvidence {
	ev := RayEvidence{Ray: RayFront, Angle: 0}
	if ray == 1 {
		ev = RayEvidence{Ray: RayBack, Angle: 180}
	}
	ev.Horizontal = st.rays[ray][0].side()
	ev.Vertical = st.rays[ray][1].side()
	switch {
	case ev.Horizontal.Unstable || ev.Vertical.Unstable:
		ev.Status = "unstable"
	case ev.Horizontal.Covered && ev.Vertical.Covered:
		ev.Status = "proven"
	case ev.Horizontal.Covered || ev.Vertical.Covered:
		ev.Status = "partial" // one plane has no record at this ray
	default:
		ev.Status = "unevidenced"
	}
	if ev.Horizontal.LevelDB != nil && ev.Vertical.LevelDB != nil {
		ev.Difference = fp(*ev.Horizontal.LevelDB - *ev.Vertical.LevelDB)
	}
	if d := st.diffs[ray]; d.has {
		ev.DifferenceMin = fp(d.min)
		ev.DifferenceMax = fp(d.max)
	}
	return ev
}

// coverage lists only actually recorded azimuths.  Each is placed under the
// representative corrections and its level is expressed against the shared
// positive-axis reading, so the two planes share one origin.  Directions
// between the two sections that were never recorded get no value here.
// coverage lists only actually recorded azimuths.  Each is placed under the
// representative corrections and its level is expressed against the shared
// positive-axis reading, so both planes share one origin.  Directions
// between the two sections that were never recorded get no value here.
func (st *bandStat) coverage(band int, ch, cv, gain, axis float64) []CoveragePoint {
	var out []CoveragePoint
	for m, data := range []mountData{st.left, st.right} {
		correction, extra := ch, 0.0
		if m == 1 {
			correction, extra = cv, gain
		}
		for nominal, value := range data.levels[band] {
			if value == nil {
				continue
			}
			angle := signed(Normalize(data.mount.Sense*(nominal-data.mount.Forward) + correction))
			rel := *value + extra - axis
			p := st.points[m][nominal]
			cp := CoveragePoint{
				Mount: data.mount.ID, Plane: data.mount.Plane, Nominal: nominal, Capture: data.captures[band][nominal],
				Angle: angle, AngleMin: angle, AngleMax: angle,
				RelativeDB: rel, RelativeMinDB: rel, RelativeMaxDB: rel,
			}
			if p != nil && p.has {
				cp.AngleMin, cp.AngleMax = p.angleMin, p.angleMax
				cp.RelativeMinDB, cp.RelativeMaxDB = p.relMin, p.relMax
			}
			if angleDistance(angle, 0) < 1e-6 {
				cp.Ray = RayFront
			}
			if angleDistance(angle, 180) < 1e-6 {
				cp.Ray = RayBack
			}
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Mount != out[j].Mount {
			return out[i].Mount < out[j].Mount
		}
		return out[i].Angle < out[j].Angle
	})
	return out
}

func (s *solver) residual(band int, ray string) (best float64, atCh, atCv float64, ok bool) {
	best = math.Inf(1)
	for k := range s.hGrid {
		for j := range s.vGrid {
			ch, cv := s.hGrid[k], s.vGrid[j]
			h := rayAt(s.left.mount, s.left.tables[band], ch, ray, s.in.MaxGap)
			v := rayAt(s.right.mount, s.right.tables[band], cv, ray, s.in.MaxGap)
			if !h.covered || !v.covered {
				continue
			}
			d := math.Abs(h.level - v.level)
			if d < best {
				best, atCh, atCv, ok = d, ch, cv, true
			}
		}
	}
	return
}

// attribute names the ray and band where the two planes genuinely disagree.
func attribute(s *solver) []Conflict {
	all := make([]item, 0, 2*len(s.in.Frequencies))
	for band := range s.in.Frequencies {
		all = append(all, item{band: band, ray: RayFront}, item{band: band, ray: RayBack})
	}
	indices := func(items []item) []int {
		idx := make([]int, len(items))
		for i, it := range items {
			idx[i] = 2 * it.band
			if it.ray == RayBack {
				idx[i] = 2*it.band + 1
			}
		}
		return idx
	}
	lo, hi := s.gainRangeStatic()
	width := hi - lo
	var out []Conflict
	// A band that cannot be explained even by itself is a direct contradiction.
	for band := range s.in.Frequencies {
		one := indices([]item{{band: band, ray: RayFront}, {band: band, ray: RayBack}})
		set, _, _, _ := s.feasible(one)
		if anyOf(set) {
			continue
		}
		ray := s.worstRay(band)
		res, ch, cv, _ := s.residual(band, ray)
		out = append(out, Conflict{
			Frequency: s.in.Frequencies[band],
			Ray:       rayLabel(ray),
			Kind:      "band_contradiction",
			Detail: fmt.Sprintf("%g Hz 的%s：最佳两面差 %.2f dB，超过允许声压级差 %.2f dB 与增益差范围 %.2f dB 之和（最接近的修正为水平 %.2f°、竖直 %.2f°）",
				s.in.Frequencies[band], rayLabel(ray), res, s.in.Tolerances[band], width, ch, cv),
		})
	}
	if len(out) > 0 {
		return out
	}
	// Every band alone is explainable; the contradiction is in the shared
	// correction.  Each band whose removal restores the joint set is named.
	for band := range s.in.Frequencies {
		kept := indices(without(all, band))
		set, _, _, _ := s.feasible(kept)
		if !anyOf(set) {
			continue
		}
		ray := s.worstRay(band)
		res, ch, cv, _ := s.residual(band, ray)
		out = append(out, Conflict{
			Frequency: s.in.Frequencies[band],
			Ray:       rayLabel(ray),
			Kind:      "joint_contradiction",
			Detail: fmt.Sprintf("%g Hz 的%s：去掉该频点后其余频点可共用修正与增益差；此频点仍留下 %.2f dB 的两面差，与共用修正冲突（最接近的修正为水平 %.2f°、竖直 %.2f°）",
				s.in.Frequencies[band], rayLabel(ray), res, ch, cv),
		})
	}
	if len(out) > 0 {
		return out
	}
	ray := s.worstRay(0)
	return []Conflict{{
		Frequency: s.in.Frequencies[0],
		Ray:       rayLabel(ray),
		Kind:      "joint_contradiction",
		Detail:    "各频单独可对齐，但同一装夹修正与共用增益差无法覆盖全部校核频率",
	}}
}

func Reconcile(in ReconcileInput) (ReconcileReport, error) {
	if err := validateReconcile(in); err != nil {
		return ReconcileReport{}, err
	}
	report := ReconcileReport{
		Frequencies:   in.Frequencies,
		Tolerances:    in.Tolerances,
		MaxGap:        in.MaxGap,
		CoverageLimit: in.CoverageLimit,
		Mounts:        []MountSummary{summary(in.Horizontal), summary(in.Vertical)},
	}
	left, err := loadMount(in.Horizontal, in.FFT, in.Frequencies, in.MinimumCoherence)
	if err != nil {
		return ReconcileReport{}, err
	}
	right, err := loadMount(in.Vertical, in.FFT, in.Frequencies, in.MinimumCoherence)
	if err != nil {
		return ReconcileReport{}, err
	}
	hLo, hHi := ordered(in.Horizontal.MinAngle, in.Horizontal.MaxAngle)
	vLo, vHi := ordered(in.Vertical.MinAngle, in.Vertical.MaxAngle)
	s := &solver{in: in, left: left, right: right, hGrid: gridValues(hLo, hHi), vGrid: gridValues(vLo, vHi)}
	s.gLo, s.gHi = s.gainRangeStatic()
	s.prepare()

	for band := range in.Frequencies {
		report.Bands = append(report.Bands, BandReconcile{Frequency: in.Frequencies[band], Coverage: []CoveragePoint{}})
	}

	set, cellLo, cellHi, count := s.feasible(allIndices(len(s.items)))
	report.Candidates = count
	report.SolutionFamilies = s.families(set)

	if !anyOf(set) {
		report.Status = "conflict"
		report.Conflicts = attribute(s)
		bands := make([]*bandStat, len(in.Frequencies))
		for band := range bands {
			bands[band] = newBandStat(left, right)
		}
		for band := range bands {
			best, ch, cv, _ := s.residual(band, RayFront)
			_ = best
			bands[band].observe(s, ch, cv, (s.gLo+s.gHi)/2, band)
		}
		for i := range report.Bands {
			entry := &report.Bands[i]
			entry.Status = "conflict"
			entry.Front = buildRay(bands[i], 0)
			entry.Back = buildRay(bands[i], 1)
			entry.Reason = "单一装夹修正与共用增益差无法同时解释全部校核频率"
			entry.Coverage = nil
		}
		return report, nil
	}

	if hR, hRh, vR, vRh, ok := s.correctionRanges(set); ok {
		report.CorrectionH = bounded(hR, hRh)
		report.CorrectionV = bounded(vR, vRh)
	}
	gl, gh := math.Inf(1), math.Inf(-1)
	for k, on := range set {
		if !on {
			continue
		}
		gl, gh = math.Min(gl, cellLo[k]), math.Max(gh, cellHi[k])
	}
	report.GainDifference = bounded(gl, gh)

	// The representative corrections are the ones whose measured azimuths
	// move least; the signed verdict never depends on that single choice.
	chosen, chv, chosenGain, _ := s.steady(set, cellLo, cellHi)
	report.ChosenH = fp(chosen)
	report.ChosenV = fp(chv)
	report.ChosenGain = fp(chosenGain)

	stats := make([]*bandStat, len(in.Frequencies))
	for band := range stats {
		stats[band] = newBandStat(left, right)
	}
	for k, on := range set {
		if !on {
			continue
		}
		c := s.cell(k)
		gain := (cellLo[k] + cellHi[k]) / 2
		for band := range stats {
			stats[band].observe(s, c.ch, c.cv, gain, band)
		}
	}

	report.Status = "proven"
	for band := range in.Frequencies {
		entry := &report.Bands[band]
		entry.Front = buildRay(stats[band], 0)
		entry.Back = buildRay(stats[band], 1)
		axis := axisOf(stats[band], band, chosenGain, chosen, chv, in.MaxGap)
		if axis == nil {
			entry.Status = "insufficient"
			entry.Reason = "缺少共有正轴基准，不出覆盖面"
			report.Status = lesserStatus(report.Status, entry.Status)
			continue
		}
		entry.AxisDB = axis
		entry.GainDiff = fp(chosenGain)
		entry.GainMinDB, entry.GainMaxDB = fp(gl), fp(gh)
		entry.Coverage = stats[band].coverage(band, chosen, chv, chosenGain, *axis)
		entry.Status = judge(in, stats[band], entry)
		if entry.Status != "proven" {
			report.Status = lesserStatus(report.Status, entry.Status)
			entry.Coverage = nil
		}
	}
	return report, nil
}

func lesserStatus(current, next string) string {
	rank := map[string]int{"proven": 0, "undetermined": 1, "insufficient": 2, "conflict": 3}
	if rank[next] > rank[current] {
		return next
	}
	return current
}

func (s *solver) gainRangeStatic() (float64, float64) {
	lo := s.in.Horizontal.MinGain - s.in.Vertical.MaxGain
	hi := s.in.Horizontal.MaxGain - s.in.Vertical.MinGain
	if lo > hi {
		lo, hi = hi, lo
	}
	return lo, hi
}

// axisOf fixes the shared positive-axis reading at the representative
// correction: the horizontally measured front level, or the vertically
// measured one lifted by the shared gain difference.
func axisOf(st *bandStat, band int, gain, ch, cv, maxGap float64) *float64 {
	h := rayAt(st.left.mount, st.left.tables[band], ch, RayFront, maxGap)
	if h.covered {
		return fp(h.level)
	}
	v := rayAt(st.right.mount, st.right.tables[band], cv, RayFront, maxGap)
	if v.covered {
		return fp(v.level + gain)
	}
	return nil
}

func (s *solver) steady(set []bool, cellLo, cellHi []float64) (ch, cv, gain float64, ok bool) {
	hMid := (s.hGrid[0] + s.hGrid[len(s.hGrid)-1]) / 2
	vMid := (s.vGrid[0] + s.vGrid[len(s.vGrid)-1]) / 2
	spread := func(c cell) float64 {
		var angles []float64
		for m, data := range []mountData{s.left, s.right} {
			shift := c.ch
			if m == 1 {
				shift = c.cv
			}
			for nominal := range data.levels[0] {
				angles = append(angles, signed(Normalize(data.mount.Sense*(nominal-data.mount.Forward)+shift)))
			}
		}
		if len(angles) == 0 {
			return math.Inf(1)
		}
		return circularSpan(angles)
	}
	bestSpread, bestDist := math.Inf(1), math.Inf(1)
	for k, on := range set {
		if !on {
			continue
		}
		c := s.cell(k)
		sp := spread(c)
		d := math.Abs(c.ch-hMid) + math.Abs(c.cv-vMid)
		if sp < bestSpread-1e-9 || (math.Abs(sp-bestSpread) <= 1e-9 && d < bestDist) {
			bestSpread, bestDist = sp, d
			ch, cv, gain, ok = c.ch, c.cv, (cellLo[k]+cellHi[k])/2, true
		}
	}
	return
}

// judge decides one band.  A signed band needs both planes to meet on a
// shared ray.  A band whose feasible corrections move a signed azimuth by
// more than the coverage limit is undetermined.  A band with no ray evidence
// is only marked as missing.  An explicit contradiction is already handled
// before any band is judged.
func judge(in ReconcileInput, st *bandStat, entry *BandReconcile) string {
	unstable := false
	for r := 0; r < 2; r++ {
		for m := 0; m < 2; m++ {
			if st.rays[r][m].covered > 0 && st.rays[r][m].covered < st.rays[r][m].solutions {
				unstable = true
			}
		}
	}
	covered := 0
	for _, ev := range []RayEvidence{entry.Front, entry.Back} {
		if ev.Horizontal.Covered {
			covered++
		}
		if ev.Vertical.Covered {
			covered++
		}
	}
	if covered == 0 {
		entry.Reason = "两条共有射线都没有有效记录，覆盖只标缺证"
		return "insufficient"
	}
	if unstable {
		entry.Reason = "不同可行修正下射线证据不恒定"
		return "undetermined"
	}
	moved := 0.0
	for m := 0; m < 2; m++ {
		for _, p := range st.points[m] {
			moved = math.Max(moved, circularSpan([]float64{p.angleMin, p.angleMax}))
		}
	}
	if moved > in.CoverageLimit+1e-9 {
		entry.Reason = fmt.Sprintf("多组可行修正使已测方位移动 %g°，超过容许 %g°", round1(moved), in.CoverageLimit)
		return "undetermined"
	}

	aligned := false
	for _, ev := range []RayEvidence{entry.Front, entry.Back} {
		if ev.Status == "proven" {
			aligned = true
		}
	}
	if !aligned {
		entry.Reason = "没有一条共有射线由两面同时覆盖，覆盖只标缺证"
		return "insufficient"
	}
	return "proven"
}

func without(items []item, band int) []item {
	out := make([]item, 0, len(items))
	for _, it := range items {
		if it.band == band {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (s *solver) worstRay(band int) string {
	worst, least := RayFront, math.Inf(-1)
	for _, ray := range []string{RayFront, RayBack} {
		if best, _, _, ok := s.residual(band, ray); ok && best > least {
			least, worst = best, ray
		}
	}
	return worst
}
