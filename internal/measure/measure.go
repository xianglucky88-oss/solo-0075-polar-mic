package measure

import "fmt"

func Analyze(input Input) (Report, error) {
	var report Report
	if err := validate(input); err != nil {
		return report, err
	}
	grid, err := order(input)
	if err != nil {
		return report, err
	}
	report.MaxGap = input.MaxGap
	dual := len(input.Excitations) > 0
	if dual {
		for _, e := range input.Excitations {
			report.Bands = append(report.Bands, Band{Name: e.Name, Requested: e.Target, Actual: e.Target, Points: make([]Reading, 0, len(grid))})
		}
	} else {
		for _, f := range input.Frequencies {
			report.Bands = append(report.Bands, Band{Requested: f, Points: make([]Reading, 0, len(grid))})
		}
	}
	freqSum := make([]float64, len(report.Bands))
	freqWindows := make([]int, len(report.Bands))
	for _, d := range grid {
		recording, err := DecodeWAV(input.Captures[d.index].WAV)
		if err != nil {
			return Report{}, fmt.Errorf("%g°：%w", d.angle, err)
		}
		if report.Rate != 0 && report.Rate != recording.Rate {
			return Report{}, fmt.Errorf("所有录音须使用同一采样率")
		}
		report.Rate = recording.Rate
		if dual {
			results, err := track(recording, input.FFT, input.Excitations)
			if err != nil {
				return Report{}, fmt.Errorf("%g°：%w", d.angle, err)
			}
			for k := range results {
				result := results[k]
				row := Reading{Status: "untracked"}
				if result.windows >= 2 {
					row = aggregate(result.sum, result.windows, input.FFT, input.MinimumCoherence)
				}
				row.Review = result.review
				if recording.Clips > 0 {
					row = Reading{Status: "clipped"}
				}
				row.Angle, row.Clips, row.Windows = d.angle, recording.Clips, result.windows
				report.Bands[k].Points = append(report.Bands[k].Points, row)
				freqSum[k] += result.sumFreq
				freqWindows[k] += result.windows
			}
			continue
		}
		spectra, actual, windows, err := analyze(recording, input.FFT, input.Frequencies)
		if err != nil {
			return Report{}, fmt.Errorf("%g°：%w", d.angle, err)
		}
		for i, sum := range spectra {
			row := aggregate(sum, windows, input.FFT, input.MinimumCoherence)
			if recording.Clips > 0 {
				row = Reading{Status: "clipped"}
			}
			row.Angle, row.Clips, row.Windows = d.angle, recording.Clips, windows
			report.Bands[i].Actual = actual[i]
			report.Bands[i].Points = append(report.Bands[i].Points, row)
		}
	}
	for i := range report.Bands {
		if dual && freqWindows[i] > 0 {
			report.Bands[i].Actual = freqSum[i] / float64(freqWindows[i])
		}
		calibrate(&report.Bands[i])
		metrics(&report.Bands[i], input.MaxGap)
	}
	return report, nil
}
