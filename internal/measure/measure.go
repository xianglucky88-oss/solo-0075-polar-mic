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
	for _, f := range input.Frequencies {
		report.Bands = append(report.Bands, Band{Requested: f, Points: make([]Reading, 0, len(grid))})
	}
	recordings := make([]Recording, len(grid))
	for idx, d := range grid {
		recording, err := DecodeWAV(input.Captures[d.index].WAV)
		if err != nil {
			return Report{}, fmt.Errorf("%g°：%w", d.angle, err)
		}
		if report.Rate != 0 && report.Rate != recording.Rate {
			return Report{}, fmt.Errorf("所有录音须使用同一采样率")
		}
		report.Rate = recording.Rate
		recordings[idx] = recording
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
		calibrate(&report.Bands[i])
		metrics(&report.Bands[i], input.MaxGap)
	}
	if err := runAcceptance(input, grid, recordings, report.Bands); err != nil {
		return Report{}, err
	}
	return report, nil
}
