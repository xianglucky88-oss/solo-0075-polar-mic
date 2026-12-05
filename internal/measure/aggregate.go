package measure

import (
	"math"
	"math/cmplx"
)

type takeEstimate struct {
	index     int
	name      string
	status    string
	gain      *float64
	rawPhase  *float64
	phase     *float64
	coherence float64
	windows   int
	clips     int
	delayMS   float64
	dropped   []droppedWindow
	rate      int
}

// aggregateTake turns one take's window sums into a per-take estimate. Windows
// already excluded for full-scale clipping are not part of the sums; the
// surviving windows still have to pass the existing coherence requirement.
func aggregateTake(s statistics, size int, minimum float64) (string, *float64, *float64, float64) {
	if s.windows == 0 {
		return "clipped", nil, nil, 0
	}
	normal := float64(s.windows) * float64(size*size)
	if s.in/normal < 1e-10 {
		return "reference_silent", nil, nil, 0
	}
	if s.out/normal < 1e-12 {
		return "output_silent", nil, nil, 0
	}
	coherence := min(1, square(s.cross)/(s.in*s.out))
	if coherence < minimum || square(s.cross) == 0 {
		return "incoherent", nil, nil, coherence
	}
	h := s.cross / complex(s.in, 0)
	gain := 20 * math.Log10(cmplx.Abs(h))
	phase := phaseOf(h)
	return "measured", &gain, &phase, coherence
}

func wrapped(degrees float64) float64 {
	degrees = math.Mod(degrees+180, 360)
	if degrees < 0 {
		degrees += 360
	}
	return math.Abs(degrees - 180)
}

// compatible reports whether two measured takes agree within the work-order
// phase and amplitude tolerances.
func compatible(a, b *takeEstimate, phaseTolerance, amplitudeTolerance float64) bool {
	return wrapped(*a.phase-*b.phase) <= phaseTolerance && math.Abs(*a.gain-*b.gain) <= amplitudeTolerance
}

type merged struct {
	gain      float64
	phase     float64
	coherence float64
}

// merge weights each accepted take by the number of trusted windows behind it.
func merge(takes []*takeEstimate) merged {
	var vector complex128
	var weight, coherence float64
	for _, t := range takes {
		amplitude := math.Pow(10, *t.gain/20)
		w := float64(t.windows)
		weight += w
		coherence += w * t.coherence
		vector += complex(w*amplitude*math.Cos(*t.phase*math.Pi/180), w*amplitude*math.Sin(*t.phase*math.Pi/180))
	}
	if weight == 0 {
		weight = 1
	}
	h := vector / complex(weight, 0)
	return merged{gain: 20 * math.Log10(cmplx.Abs(h)), phase: phaseOf(h), coherence: coherence / weight}
}

// clique grows the largest mutually compatible set around a starting take.
func clique(takes []*takeEstimate, start int, phaseTolerance, amplitudeTolerance float64) []*takeEstimate {
	set := []*takeEstimate{takes[start]}
	for j := range takes {
		if j == start {
			continue
		}
		agrees := true
		for _, member := range set {
			if !compatible(member, takes[j], phaseTolerance, amplitudeTolerance) {
				agrees = false
				break
			}
		}
		if agrees {
			set = append(set, takes[j])
		}
	}
	return set
}

func support(takes []*takeEstimate) int {
	total := 0
	for _, t := range takes {
		total += t.windows
	}
	return total
}

// settle merges the accepted takes and drops any take whose own reading falls
// outside the work-order tolerances of the combined result.
func settle(takes []*takeEstimate, phaseTolerance, amplitudeTolerance float64) ([]*takeEstimate, merged) {
	accepted := takes
	for {
		combined := merge(accepted)
		kept := make([]*takeEstimate, 0, len(accepted))
		for _, t := range accepted {
			if wrapped(*t.phase-combined.phase) <= phaseTolerance && math.Abs(*t.gain-combined.gain) <= amplitudeTolerance {
				kept = append(kept, t)
			}
		}
		if len(kept) == len(accepted) {
			return accepted, combined
		}
		if len(kept) == 0 {
			return accepted[:1], merge(accepted[:1])
		}
		accepted = kept
	}
}

// aggregate joins the takes of one angle and band. Only mutually compatible
// measured takes contribute, and the combination has to stay within the
// work-order phase and amplitude tolerances of every accepted take. A second
// group backed by the same number of trusted windows that disagrees with the
// combination leaves the reading in conflict instead of picking a side.
func aggregate(takes []takeEstimate, phaseTolerance, amplitudeTolerance float64) Reading {
	reading := Reading{Takes: make([]Take, len(takes))}
	var measured []*takeEstimate
	bestStatus, bestCoherence, total, clips := "", 0.0, 0, 0
	for i := range takes {
		t := &takes[i]
		reading.Takes[i] = takeRecord(t)
		total += t.windows
		clips += t.clips
		if t.status == "measured" {
			measured = append(measured, t)
			continue
		}
		if t.coherence > bestCoherence {
			bestCoherence = t.coherence
		}
		if bestStatus == "" || statusRank(t.status) > statusRank(bestStatus) {
			bestStatus = t.status
		}
	}
	if len(measured) == 0 {
		reading.Status = bestStatus
		reading.Coherence = bestCoherence
		reading.Windows = total
		reading.Clips = clips
		return reading
	}

	accepted := bestClique(measured, phaseTolerance, amplitudeTolerance)
	accepted, combined := settle(accepted, phaseTolerance, amplitudeTolerance)
	acceptedSupport := support(accepted)
	for i := range reading.Takes {
		for _, t := range accepted {
			if t.index == reading.Takes[i].Index {
				reading.Takes[i].Accepted = true
			}
		}
	}

	for _, t := range measured {
		if contains(accepted, t) {
			continue
		}
		group := clique(measured, indexOf(measured, t), phaseTolerance, amplitudeTolerance)
		group, alternative := settle(group, phaseTolerance, amplitudeTolerance)
		clash := wrapped(alternative.phase-combined.phase) > phaseTolerance ||
			math.Abs(alternative.gain-combined.gain) > amplitudeTolerance
		if !clash || support(group) != acceptedSupport {
			continue
		}
		reading.Status = "conflict"
		reading.Coherence = combined.coherence
		reading.Windows = acceptedSupport + support(group)
		reading.Clips = clips
		return reading
	}

	reading.Status = "measured"
	reading.GainDB = &combined.gain
	reading.Phase = &combined.phase
	reading.Coherence = combined.coherence
	reading.Windows = acceptedSupport
	reading.Clips = clips
	return reading
}

// bestClique returns the mutually compatible set with the most supporting
// windows; ties keep the earliest take as the anchor.
func bestClique(takes []*takeEstimate, phaseTolerance, amplitudeTolerance float64) []*takeEstimate {
	var best []*takeEstimate
	bestSupport := -1
	for i := range takes {
		candidate := clique(takes, i, phaseTolerance, amplitudeTolerance)
		if windows := support(candidate); windows > bestSupport {
			best, bestSupport = candidate, windows
		}
	}
	return best
}

func contains(takes []*takeEstimate, target *takeEstimate) bool {
	for _, t := range takes {
		if t == target {
			return true
		}
	}
	return false
}

func indexOf(takes []*takeEstimate, target *takeEstimate) int {
	for i, t := range takes {
		if t == target {
			return i
		}
	}
	return 0
}

func statusRank(status string) int {
	switch status {
	case "timing_out_of_tolerance":
		return 4
	case "incoherent":
		return 3
	case "output_silent":
		return 2
	case "reference_silent":
		return 1
	default:
		return 0
	}
}

func takeRecord(t *takeEstimate) Take {
	record := Take{
		Index: t.index, Name: t.name, Status: t.status, GainDB: t.gain,
		RawPhase: t.rawPhase, Phase: t.phase, Coherence: t.coherence,
		Windows: t.windows, Clips: t.clips, DelayMS: t.delayMS,
	}
	if len(t.dropped) > 0 {
		record.Dropped = make([]DroppedWindow, len(t.dropped))
		for i, window := range t.dropped {
			record.Dropped[i] = DroppedWindow{
				Start: window.start, Samples: window.samples,
				StartMS: float64(window.start) * 1000 / float64(t.rate),
				Reason:  window.reason,
			}
		}
	}
	return record
}
