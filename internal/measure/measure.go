package measure

import (
	"fmt"
	"math"
)

// Analyze turns the captured takes into one reading per direction and band.
//
// Each direction may arrive as several takes. Every take is estimated on its
// own window sums, with windows that touch digital full scale in either channel
// excluded from that window's share. The takes are then rebased onto a common
// reference timing using their independent trigger marks, and only mutually
// compatible takes are combined. A reading whose result would cross a conflict
// between equally supported takes stays in conflict, and the angle
// interpolation will not bridge it.
func Analyze(input Input) (Report, error) {
	input = withDefaults(input)
	var report Report
	if err := validate(input); err != nil {
		return report, err
	}
	grid, err := order(input)
	if err != nil {
		return report, err
	}
	report.MaxGap = input.MaxGap
	report.TimingToleranceMS = input.TimingTolerance
	report.PhaseToleranceDeg = input.PhaseTolerance
	report.AmplitudeToleranceDB = input.AmplitudeTolerance
	for _, f := range input.Frequencies {
		report.Bands = append(report.Bands, Band{Requested: f, Points: make([]Reading, 0, len(grid))})
	}

	total := 0
	for _, d := range grid {
		total += len(d.takes)
	}
	recordings := make([]Recording, total)
	sources := make([]int, total)
	sums := make([][]statistics, total)
	actual := make([][]float64, total)
	dropped := make([][]droppedWindow, total)
	delays := make([]float64, total)
	position := 0
	for _, d := range grid {
		for _, source := range d.takes {
			recording, err := DecodeWAV(input.Captures[source].WAV)
			if err != nil {
				return Report{}, fmt.Errorf("%g°：%w", d.angle, err)
			}
			if report.Rate != 0 && report.Rate != recording.Rate {
				return Report{}, fmt.Errorf("所有录音须使用同一采样率")
			}
			report.Rate = recording.Rate
			recordings[position], sources[position] = recording, source
			sums[position], actual[position], dropped[position], err =
				analyze(recording, input.FFT, input.Frequencies)
			if err != nil {
				return Report{}, fmt.Errorf("%g°：%w", d.angle, err)
			}
			delays[position] = triggerDelay(input.Captures[source])
			position++
		}
	}

	for band := range report.Bands {
		report.Bands[band].Actual = actual[0][band]
		position = 0
		for _, d := range grid {
			var takes []takeEstimate
			for range d.takes {
				recording, source := recordings[position], sources[position]
				take := takeEstimate{
					index: source, name: input.Captures[source].Take,
					delayMS: delays[position], windows: sums[position][band].windows,
					clips: recording.Clips, rate: recording.Rate,
					dropped: dropped[position],
				}
				take.status, take.gain, take.phase, take.coherence =
					aggregateTake(sums[position][band], input.FFT, input.MinimumCoherence)
				if take.phase != nil {
					raw := *take.phase
					take.rawPhase = &raw
					phase := rebase(raw, actual[position][band], take.delayMS)
					take.phase = &phase
				}
				if math.Abs(take.delayMS) > input.TimingTolerance {
					take.status = "timing_out_of_tolerance"
				}
				takes = append(takes, take)
				position++
			}
			row := aggregate(takes, input.PhaseTolerance, input.AmplitudeTolerance)
			row.Angle = d.angle
			report.Bands[band].Points = append(report.Bands[band].Points, row)
		}
	}
	for i := range report.Bands {
		calibrate(&report.Bands[i])
		metrics(&report.Bands[i], input.MaxGap)
	}
	return report, nil
}

// triggerDelay returns the extra delay of the reference channel relative to
// the microphone channel, in milliseconds, derived from the independent trigger
// marks. Without marks no fixed delay is assumed.
func triggerDelay(capture Capture) float64 {
	if capture.Trigger == nil {
		return 0
	}
	return capture.Trigger.RefMS - capture.Trigger.MicMS
}
