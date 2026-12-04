package measure

import (
	"fmt"
	"math"
	"math/cmplx"
)

// toneHit 记录一窗内某个检测峰在两轨上的复量测。
type toneHit struct {
	bin  int
	freq float64
	mic  complex128
	ref  complex128
}

// pendingWindow 是尚未对全部激励完成归属的分析窗。
type pendingWindow struct {
	start, end, center float64
	tones              []toneHit
	done               [2]bool
}

// appearance 是某激励最近一次出现的位置，漂移锥由此展开。
type appearance struct {
	freq, time float64
	valid      bool
}

// assignment 记录一窗内两路激励各自分到的检测下标，-1 表示停发。
type assignment struct{ det [2]int }

// hypothesis 是停发多解期间一条自洽的归属链。
type hypothesis struct {
	last   [2]appearance
	states []assignment
}

// trackResult 是一路激励在一条录音内的相干累计、可用窗数与回查段。
type trackResult struct {
	sum     tally
	windows int
	sumFreq float64
	review  []Segment
}

// maxHypotheses 限制多解期间的假设链数量；超过后保守地把其余窗全部按多解排除。
const maxHypotheses = 4096

// track 在参考轨上逐窗识别两路窄带激励的实际频率：每个检测必须能唯一归属于
// 某路激励的漂移锥，归属一致的窗才按身份计入对应激励的相干累计，且仅收落在
// 工单目标频率容差内的窗；停发、多解、偏离与干扰段均留作回查。
func track(rec Recording, size int, excitations []Excitation) ([2]trackResult, error) {
	var results [2]trackResult
	step := size / 2
	if len(rec.Ref) < size+2*step {
		return results, fmt.Errorf("录音不足三个分析窗")
	}
	rate := float64(rec.Rate)
	margin := rate / float64(size) // 峰频检测的量化余量
	reach := func(k int, app appearance, t float64) (float64, float64) {
		exc := excitations[k]
		if app.valid {
			d := exc.MaxDrift*(t-app.time) + margin
			return app.freq - d, app.freq + d
		}
		return exc.StartMin - exc.MaxDrift*t - margin, exc.StartMax + exc.MaxDrift*t + margin
	}
	// statesFor 列出一条假设下能解释全部检测的归属；检测不允许悬空。
	statesFor := func(h hypothesis, w pendingWindow) []assignment {
		if len(w.tones) > 2 {
			return nil
		}
		var lo, hi [2]float64
		for k := 0; k < 2; k++ {
			lo[k], hi[k] = reach(k, h.last[k], w.center)
		}
		inside := func(k int, f float64) bool { return f >= lo[k] && f <= hi[k] }
		switch len(w.tones) {
		case 0:
			return []assignment{{det: [2]int{-1, -1}}}
		case 1:
			var out []assignment
			for k := 0; k < 2; k++ {
				if inside(k, w.tones[0].freq) {
					a := assignment{det: [2]int{-1, -1}}
					a.det[k] = 0
					out = append(out, a)
				}
			}
			return out
		default:
			var out []assignment
			if inside(0, w.tones[0].freq) && inside(1, w.tones[1].freq) {
				out = append(out, assignment{det: [2]int{0, 1}})
			}
			if inside(0, w.tones[1].freq) && inside(1, w.tones[0].freq) {
				out = append(out, assignment{det: [2]int{1, 0}})
			}
			return out
		}
	}
	var pending []pendingWindow
	hyps := []hypothesis{{}}
	exhausted := false
	a, b := make([]complex128, size), make([]complex128, size)
	weights := hann(size)
	exclude := func(k int, w pendingWindow, reason string) {
		results[k].review = appendReason(results[k].review, w.start, w.end, reason)
	}
	for start := 0; start+size <= len(rec.Ref); start += step {
		w := pendingWindow{
			start:  float64(start) / rate,
			end:    float64(start+size) / rate,
			center: float64(start+step) / rate,
		}
		if exhausted {
			exclude(0, w, "ambiguous")
			exclude(1, w, "ambiguous")
			continue
		}
		window(rec.Mic[start:start+size], weights, a)
		window(rec.Ref[start:start+size], weights, b)
		fft(a)
		fft(b)
		for _, d := range detectTones(b, rec.Rate, size) {
			w.tones = append(w.tones, toneHit{bin: d.bin, freq: d.freq, mic: a[d.bin], ref: b[d.bin]})
		}
		workable := false
		for _, h := range hyps {
			if len(statesFor(h, w)) > 0 {
				workable = true
				break
			}
		}
		if !workable {
			// 出现两路激励都无法解释的检测：该窗按干扰排除，假设链原样保留。
			exclude(0, w, "interference")
			exclude(1, w, "interference")
			continue
		}
		var branched []hypothesis
		for _, h := range hyps {
			for _, s := range statesFor(h, w) {
				next := hypothesis{last: h.last, states: append(append([]assignment{}, h.states...), s)}
				for k := 0; k < 2; k++ {
					if s.det[k] >= 0 {
						next.last[k] = appearance{freq: w.tones[s.det[k]].freq, time: w.center, valid: true}
					}
				}
				branched = append(branched, next)
			}
		}
		if len(branched) > maxHypotheses {
			exhausted = true
			exclude(0, w, "ambiguous")
			exclude(1, w, "ambiguous")
			continue
		}
		hyps = dedup(branched)
		pending = append(pending, w)
		pending, hyps = confirm(pending, hyps, excitations, &results)
	}
	// 录音结束仍多解的窗不报告对应激励测值。
	for _, w := range pending {
		for k := 0; k < 2; k++ {
			if !w.done[k] {
				exclude(k, w, "ambiguous")
			}
		}
	}
	return results, nil
}

// confirm 落定所有假设链归属一致的（窗、激励）：容差内计入相干累计，
// 停发与偏离留作回查；归属仍分歧的窗继续等待后续参考证据。
func confirm(pending []pendingWindow, hyps []hypothesis, excitations []Excitation, results *[2]trackResult) ([]pendingWindow, []hypothesis) {
	i := 0
	for i < len(pending) {
		w := pending[i]
		for k := 0; k < 2; k++ {
			if w.done[k] {
				continue
			}
			det := hyps[0].states[i].det[k]
			agreed := true
			for _, h := range hyps[1:] {
				if h.states[i].det[k] != det {
					agreed = false
					break
				}
			}
			if !agreed {
				continue
			}
			w.done[k] = true
			pending[i].done[k] = true
			if det < 0 {
				results[k].review = appendReason(results[k].review, w.start, w.end, "paused")
				continue
			}
			tone := w.tones[det]
			exc := excitations[k]
			if math.Abs(tone.freq-exc.Target) <= exc.Tolerance {
				results[k].sum.cross += tone.mic * cmplx.Conj(tone.ref)
				results[k].sum.in += square(tone.ref)
				results[k].sum.out += square(tone.mic)
				results[k].windows++
				results[k].sumFreq += tone.freq
			} else {
				results[k].review = appendReason(results[k].review, w.start, w.end, "deviation")
			}
		}
		if w.done[0] && w.done[1] {
			pending = append(pending[:i], pending[i+1:]...)
			for j := range hyps {
				hyps[j].states = append(hyps[j].states[:i], hyps[j].states[i+1:]...)
			}
			continue
		}
		i++
	}
	return pending, hyps
}

// dedup 合并状态完全相同的假设链，已消解的分歧自然收敛。
func dedup(list []hypothesis) []hypothesis {
	out := list[:0]
	for _, h := range list {
		seen := false
		for _, g := range out {
			if sameHyp(h, g) {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, h)
		}
	}
	return out
}

func sameHyp(a, b hypothesis) bool {
	if a.last != b.last || len(a.states) != len(b.states) {
		return false
	}
	for i := range a.states {
		if a.states[i] != b.states[i] {
			return false
		}
	}
	return true
}

// appendReason 记录一段排除窗；相邻且同因的段合并，便于按时间段回查。
func appendReason(list []Segment, start, end float64, reason string) []Segment {
	if n := len(list); n > 0 && list[n-1].Reason == reason && list[n-1].End >= start-1e-9 {
		if list[n-1].End < end {
			list[n-1].End = end
		}
		return list
	}
	return append(list, Segment{Start: start, End: end, Reason: reason})
}
