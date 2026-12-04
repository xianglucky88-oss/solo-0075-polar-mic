// Package envelope 对照器件的角度-频率容差包络做验收判定。
//
// 规格（上下界）与实测都给出在各自的圆周角度 × 对数频率网格上；
// 每个表格单元按声明的对角线拆成两个三角形，三角形内做分段线性插读。
// 实测单元只有四个顶点都可信、且四条边的角距与频距都未超工单门限时，
// 单元内部才算有证据。最终在合同要求的角频矩形范围内：
//   - 已确认高出上界 / 低过下界 / 未测三类区域分开统计；
//   - 同侧越界只把连续区域（仅点相触不合并，过零度要合并）面积达到
//     合同门槛的判为不合格；
//   - 每个未测区都当成可能与相邻的同侧越界区接通，接通后可能凑够门槛
//     时改判“待测”；只有证据覆盖区内结论充分才签合格。
package envelope

// SpecGrid 是规格圆周表：角度按圆周处理，最后一个角度可等于首角 +360。
// Diagonal 声明每个单元的对角走向，由网格统一声明：
// "back" 表示连接“左下-右上”（\），"forward" 表示“左上-右下”（/）。
type SpecGrid struct {
	Angles   []float64 `json:"angles"`
	Freqs    []float64 `json:"frequencies"`
	Diagonal string    `json:"diagonal"`
	UpperDB  []float64 `json:"upper_db"`
	LowerDB  []float64 `json:"lower_db"`
}

// MeasuredValue 是一个实测格点；Trusted 为 false 时该顶点不可信，
// 相邻单元不能把它当作有效证据。
type MeasuredValue struct {
	ValueDB float64 `json:"value_db"`
	Trusted bool    `json:"trusted"`
}

// MeasuredGrid 是实测角频格，网格断点可与规格表不同，对角线规则一致。
type MeasuredGrid struct {
	Angles   []float64       `json:"angles"`
	Freqs    []float64       `json:"frequencies"`
	Diagonal string          `json:"diagonal"`
	Values   []MeasuredValue `json:"values"`
}

// Input 是一次验收工单。
type Input struct {
	Spec            SpecGrid     `json:"spec"`
	Measured        MeasuredGrid `json:"measured"`
	Contract        Contract     `json:"contract"`
	MaxAngleGap     float64      `json:"max_angle_gap_deg"`
	MaxLogFreqGap   float64      `json:"max_log_freq_gap"`
	RasterAnglePx   int          `json:"raster_angle_px,omitempty"`
	RasterLogFreqPx int          `json:"raster_log_freq_px,omitempty"`
}

// Contract 是合同要求的角频范围与越界面积门槛。
// 面积单位为“度 × 自然对数频率”，与坐标计算保持一致。
type Contract struct {
	AngleMin      float64 `json:"angle_min_deg"`
	AngleMax      float64 `json:"angle_max_deg"`
	FreqMin       float64 `json:"freq_min_hz"`
	FreqMax       float64 `json:"freq_max_hz"`
	AreaThreshold float64 `json:"area_threshold"`
}

// Region 是一个连通区域的统计结果。
type Region struct {
	Kind        string  `json:"kind"` // "above" 高出上界 / "below" 低过下界 / "unmeasured" 未测
	Area        float64 `json:"area"`
	AreaReaches bool    `json:"area_reaches_threshold"`
	AngleMin    float64 `json:"angle_min_deg"`
	AngleMax    float64 `json:"angle_max_deg"`
	FreqMin     float64 `json:"freq_min_hz"`
	FreqMax     float64 `json:"freq_max_hz"`
	CrossesZero bool    `json:"crosses_zero"`
	// 跨零度连通域的两瓣角度范围；不跨零度时为空。
	WrapLobes     [][2]float64 `json:"wrap_lobes_deg,omitempty"`
	TouchesAbove  bool         `json:"touch_above,omitempty"`
	TouchesBelow  bool         `json:"touch_below,omitempty"`
	CombinedAbove float64      `json:"combined_above_area,omitempty"`
	CombinedBelow float64      `json:"combined_below_area,omitempty"`
}

// Report 是验收结论。
type Report struct {
	Verdict   string   `json:"verdict"` // pass 合格 / fail 不合格 / pending 待测
	Reason    string   `json:"reason"`
	Unit      string   `json:"area_unit"`
	Threshold float64  `json:"area_threshold"`
	Regions   []Region `json:"regions"`
	Coverage  struct {
		ContractArea   float64 `json:"contract_area"`
		CoveredArea    float64 `json:"covered_area"`
		UnmeasuredArea float64 `json:"unmeasured_area"`
	} `json:"coverage"`
	Raster struct {
		AngleCells   int     `json:"angle_cells"`
		LogFreqCells int     `json:"log_freq_cells"`
		AngleStepDeg float64 `json:"angle_step_deg"`
		LogFreqStep  float64 `json:"log_freq_step"`
	} `json:"raster"`
}
