package measure

// decayConfirmed 判断某测得台位是否可信达到工单要求的相对衰减（dB，正数）。
// 仅当同频零轴参考通过、该台位传递幅度有可信正下界，且相对电平的置信上界
// 仍不高于 -requiredDB 时才能确认；上界台位、未激发与待查台位一律不确认。
func decayConfirmed(point *NullPoint, requiredDecayDB float64) bool {
	if point == nil || point.Status != statusMeasured || point.RelativeDB == nil {
		return false
	}
	if point.Transfer == nil || point.Transfer.Lower <= 0 {
		return false
	}
	return point.RelativeDB.Upper <= -requiredDecayDB
}

// NullDecay 是单台位相对衰减的签发结论。
type NullDecay struct {
	Angle       float64 `json:"angle"`
	Confirmed   bool    `json:"confirmed"`
	WorstCaseDB float64 `json:"worst_case_db"`
}

// decaySignOff 仅在零轴可信下界成立时逐台位核对衰减；零轴未通过则全部留空。
func decaySignOff(band *NullBand) []NullDecay {
	out := make([]NullDecay, 0, len(band.Points))
	if !band.AxisPass {
		return out
	}
	for i := range band.Points {
		p := &band.Points[i]
		if p.RelativeDB == nil {
			continue
		}
		out = append(out, NullDecay{
			Angle:       p.Angle,
			Confirmed:   decayConfirmed(p, band.RequiredDecayDB),
			WorstCaseDB: p.RelativeDB.Upper,
		})
	}
	return out
}
