package product

import (
	"fmt"
	"math"

	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
	"net/http"
)

const reconcileEndpoint = "/api/polar-mic/reconcile"

func reconcileRoutes() webkit.Route {
	return webkit.Route{
		Path:      reconcileEndpoint,
		BodyLimit: 32 << 20,
		Sample:    func() any { return reconcileSample() },
		Work:      reconcileWork,
	}
}

func reconcileWork(w http.ResponseWriter, r *http.Request) {
	var input measure.ReconcileInput
	if err := webkit.Decode(r, &input); err != nil {
		webkit.Problem(w, 400, err)
		return
	}
	report, err := measure.Reconcile(input)
	if err != nil {
		webkit.Problem(w, 422, err)
		return
	}
	webkit.JSON(w, 200, report)
}

// levelFunc returns the absolute dB level of one band at a physical azimuth.
type levelFunc func(physical float64) float64

func pattern(frequency int) levelFunc {
	return func(physical float64) float64 {
		directivity := 0.56 + 0.44*math.Cos(physical*math.Pi/180)
		var value float64
		switch {
		case frequency < 700:
			value = directivity
		case frequency < 1500:
			value = math.Pow(directivity, 1.5)
		default:
			value = directivity * directivity
		}
		return 20 * math.Log10(value)
	}
}

// flatten ignores the azimuth and supplies a constant band level.
func flatten(level float64) levelFunc {
	return func(float64) float64 { return level }
}

// buildMount renders a turntable run: every nominal reading is rotated by the
// mount's sense and zero-forward, the physical pattern is applied, and the
// independent reference's fixed gain error shifts the whole microphone track.
func buildMount(id, plane string, forward, sense float64, angles []float64, corrections, refGain float64, levels map[int]levelFunc) measure.Mount {
	config := mountConfig{id, plane, forward, sense, angles, corrections, refGain, levels, nil}
	return config.mount()
}

type mountConfig struct {
	id, plane            string
	forward, sense       float64
	angles               []float64
	corrections, refGain float64
	levels               map[int]levelFunc
	mute                 map[float64]map[int]bool
}

func (c mountConfig) mount() measure.Mount {
	m := measure.Mount{
		ID: c.id, Plane: c.plane, Forward: c.forward, Sense: c.sense,
		MinAngle: -1, MaxAngle: 1, MinGain: -1, MaxGain: 1,
	}
	for _, nominal := range c.angles {
		m.Captures = append(m.Captures, measure.Capture{
			Angle: nominal,
			WAV:   runWAV(c.forward, c.sense, nominal, c.corrections, c.refGain, c.levels, c.mute[normalizeAngle(nominal)]),
		})
	}
	return m
}

func runWAV(forward, sense, nominal, correction, refGain float64, levels map[int]levelFunc, mute map[int]bool) []byte {
	const rate = 16000
	frames := 1536
	mic, ref := make([]float64, frames), make([]float64, frames)
	physical := normalizeAngle(sense*(nominal-forward) + correction)
	amp := map[int]float64{}
	for hz, level := range levels {
		amp[hz] = math.Pow(10, level(physical)/20)
	}
	reference := func(hz int, amplitude float64) float64 {
		if mute[hz] {
			return 0
		}
		return amplitude
	}
	for i := range mic {
		t := 2 * math.Pi * float64(i) / rate
		ref[i] = reference(500, 0.22)*math.Sin(500*t) + reference(1000, 0.19)*math.Sin(1000*t) + reference(2000, 0.18)*math.Sin(2000*t)
		mic[i] = (0.22*amp[500]*math.Sin(500*t) + 0.19*amp[1000]*math.Sin(1000*t) + 0.18*amp[2000]*math.Sin(2000*t))
	}
	scale := math.Pow(10, refGain/20)
	for i := range mic {
		mic[i] *= scale
	}
	// Keep every track inside PCM range while preserving the band ratios.
	peak := 0.0
	for i := range mic {
		p := math.Max(math.Abs(mic[i]), math.Abs(ref[i]))
		peak = math.Max(peak, p)
	}
	if peak > 0.9 {
		for i := range mic {
			mic[i] *= 0.9 / peak
			ref[i] *= 0.9 / peak
		}
	}
	return measure.EncodeWAV(rate, mic, ref)
}

func normalizeAngle(angle float64) float64 {
	angle = math.Mod(angle, 360)
	if angle < 0 {
		angle += 360
	}
	return angle
}

func fullCircle(step int) []float64 {
	var angles []float64
	for a := 0; a < 360; a += step {
		angles = append(angles, float64(a))
	}
	return angles
}

// reconcileSample is the deterministic two-mounting demonstration: the same
// microphone clamped twice, with a hidden zero offset and a fixed reference
// gain error in each run.
func reconcileSample() measure.ReconcileInput {
	levels := map[int]levelFunc{500: pattern(500), 1000: pattern(1000), 2000: pattern(2000)}
	horizontal := buildMount("H1", "horizontal", 0, 1, fullCircle(45), 1.5, 0.0, levels)
	vertical := buildMount("V1", "vertical", 0, 1, fullCircle(45), -1.5, 0.6, levels)
	horizontal.MinAngle, horizontal.MaxAngle = -4, 4
	vertical.MinAngle, vertical.MaxAngle = -4, 4
	horizontal.MinGain, horizontal.MaxGain = -0.5, 0.5
	vertical.MinGain, vertical.MaxGain = -0.5, 0.5
	return measure.ReconcileInput{
		FFT: 512, Frequencies: []float64{500, 1000, 2000},
		MinimumCoherence: 0.85, MaxGap: 50,
		Tolerances: []float64{0.4, 0.4, 0.4}, CoverageLimit: 8,
		Horizontal: horizontal, Vertical: vertical,
	}
}

func reconcileChecks() map[string]webkit.Check {
	checks := map[string]webkit.Check{
		"reconcile": func(p webkit.Probe) error {
			var in measure.ReconcileInput
			var r measure.ReconcileReport
			if e := p.Call("GET", reconcileEndpoint+"/sample", nil, &in, 200); e != nil {
				return e
			}
			if e := p.Call("POST", reconcileEndpoint, in, &r, 200); e != nil {
				return e
			}
			if r.Status != "proven" || r.Candidates == 0 || r.SolutionFamilies < 1 {
				return fmt.Errorf("两装夹未能联合签字：状态 %s", r.Status)
			}
			for _, b := range r.Bands {
				if b.Status != "proven" || len(b.Coverage) == 0 {
					return fmt.Errorf("%g Hz 未能签字：%s", b.Frequency, b.Reason)
				}
			}
			return nil
		},
	}
	for name, check := range extraReconcileChecks() {
		checks[name] = check
	}
	return checks
}

// shareConflict gives the vertical run a band-dependent reference tilt: at
// 1 kHz its level sits 0.45 dB below the horizontal run, at 500 Hz the two
// runs agree.  Each single band can be aligned by choosing a gain difference
// inside the (wide) permitted range, but no one shared gain difference fits
// both bands within the allowed 0.2 dB, so the two cannot be signed together.
func shareConflict() measure.ReconcileInput {
	levelsH := map[int]levelFunc{500: flatten(0), 1000: flatten(0), 2000: flatten(0)}
	levelsV := map[int]levelFunc{500: flatten(0), 1000: flatten(-0.45), 2000: flatten(0)}
	h := buildMount("H2", "horizontal", 0, 1, fullCircle(45), 0, 0, levelsH)
	v := buildMount("V2", "vertical", 0, 1, fullCircle(45), 0, 0, levelsV)
	for _, m := range []*measure.Mount{&h, &v} {
		m.MinAngle, m.MaxAngle = -4, 4
		m.MinGain, m.MaxGain = -0.5, 0.5
	}
	return measure.ReconcileInput{
		FFT: 512, Frequencies: []float64{500, 1000},
		MinimumCoherence: 0.85, MaxGap: 50,
		Tolerances: []float64{0.2, 0.2}, CoverageLimit: 8,
		Horizontal: h, Vertical: v,
	}
}

// backGap drops the vertical captures that would bracket the back ray while
// leaving the front ray fully measured.  The back ray must be reported as
// unevidenced, not filled in.
func backGap() measure.ReconcileInput {
	in := reconcileSample()
	var kept []measure.Capture
	for _, c := range in.Vertical.Captures {
		angle := normalizeAngle(c.Angle)
		if angle >= 135 && angle <= 225 {
			continue
		}
		kept = append(kept, c)
	}
	in.Vertical.Captures = kept
	return in
}
