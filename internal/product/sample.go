package product

import (
	"local/polar-mic/internal/measure"
	"math"
)

const (
	rate   = 16000
	frames = 1536
)

// profile returns the microphone amplitude factor of the synthetic turntable
// recording for one angle and frequency band. The 1 kHz band is deliberately
// broad so that its half-power crossing lies between 135° and 180°.
func profile(angle float64, band int) float64 {
	shape := 0.56 + 0.44*math.Cos(angle*math.Pi/180)
	switch band {
	case 1:
		return 0.84 + 0.16*math.Cos(angle*math.Pi/180)
	case 2:
		return shape * shape
	}
	return shape
}

// synth builds one microphone/reference pair. values holds the microphone
// amplitude factor per band at this angle; delaySamples shifts only the
// reference channel, modelling a separately triggered reference lead.
func synth(values [3]float64, delaySamples int, bandGain [3]float64) (mic, ref []float64) {
	mic, ref = make([]float64, frames), make([]float64, frames)
	amplitudes := [3]float64{0.22, 0.19, 0.18}
	frequencies := [3]float64{500, 1000, 2000}
	for i := range mic {
		t := 2 * math.Pi * float64(i) / rate
		delayed := 2 * math.Pi * float64(i-delaySamples) / rate
		for band := range amplitudes {
			ref[i] += amplitudes[band] * math.Sin(frequencies[band]*delayed)
			mic[i] += bandGain[band] * amplitudes[band] * values[band] * math.Sin(frequencies[band]*t)
		}
	}
	return mic, ref
}

func tone(angle float64, delaySamples int, bandGain [3]float64) (mic, ref []float64) {
	return synth([3]float64{profile(angle, 0), profile(angle, 1), profile(angle, 2)}, delaySamples, bandGain)
}

func sample() measure.Input {
	input := measure.Input{FFT: 512, Frequencies: []float64{500, 1000, 2000}, MinimumCoherence: 0.85, MaxGap: 55}
	for angle := 0; angle < 360; angle += 45 {
		mic, ref := tone(float64(angle), 0, [3]float64{1, 1, 1})
		input.Captures = append(input.Captures, measure.Capture{Angle: float64(angle), Take: "主测", WAV: measure.EncodeWAV(rate, mic, ref)})
	}
	return input
}

// take synthesises one named take. A span sets part of the reference channel to
// digital full scale, leaving only the windows outside the span usable.
func take(angle float64, name string, values [3]float64, delaySamples int, bandGain [3]float64, spans ...[2]int) measure.Capture {
	mic, ref := synth(values, delaySamples, bandGain)
	for _, span := range spans {
		for i := span[0]; i < span[1] && i < len(ref); i++ {
			ref[i] = 1
		}
	}
	capture := measure.Capture{Angle: angle, Take: name, WAV: measure.EncodeWAV(rate, mic, ref)}
	if delaySamples != 0 {
		capture.Trigger = &measure.Trigger{MicMS: 0, RefMS: 1000 * float64(delaySamples) / rate}
	}
	return capture
}

// demo is the built-in project: a clean turntable sweep plus the control takes
// exercised by the workflow checks.
//
//   - 0°: one take whose reference clips only in the middle windows and one
//     clean take, so the valid windows complement each other.
//   - 270°: one clean take and one take recorded through a changed trigger
//     lead, adding a fixed 0.125 ms between the two channels.
//   - 180°: two clean takes whose 1 kHz levels differ beyond the work-order
//     amplitude tolerance, leaving that band in conflict.
func demo() measure.Input {
	input := sample()
	values := [3]float64{1, 1, 1}
	// Reference clipped over samples 768..1024, i.e. only the middle windows.
	clipped := take(0, "中段削顶", values, 0, [3]float64{1, 1, 1}, [2]int{768, 1024})
	delayed := take(270, "换触发线", [3]float64{profile(270, 0), profile(270, 1), profile(270, 2)}, 2, [3]float64{1, 1, 1})
	rear := take(180, "后方复测", [3]float64{profile(180, 0), profile(180, 1), profile(180, 2)}, 0, [3]float64{1, 0.7, 1})
	input.Captures = append(input.Captures, clipped, delayed, rear)
	return input
}
