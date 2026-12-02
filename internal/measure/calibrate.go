package measure

func calibrate(band *Band) {
	band.AxisDB = band.Points[0].GainDB
	if band.AxisDB == nil {
		return
	}
	for i := range band.Points {
		if gain := band.Points[i].GainDB; gain != nil {
			relative := *gain - *band.AxisDB
			band.Points[i].RelativeDB = &relative
		}
	}
}
