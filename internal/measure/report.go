package measure

type Reading struct {
	Angle      float64  `json:"angle"`
	Status     string   `json:"status"`
	GainDB     *float64 `json:"gain_db"`
	RelativeDB *float64 `json:"relative_db"`
	Phase      *float64 `json:"phase"`
	Coherence  float64  `json:"coherence"`
	Windows    int      `json:"windows"`
	Clips      int      `json:"clips"`
}
type Width struct {
	Left  *float64 `json:"left"`
	Right *float64 `json:"right"`
	Total *float64 `json:"total"`
}
type Band struct {
	Requested float64   `json:"requested"`
	Actual    float64   `json:"actual"`
	AxisDB    *float64  `json:"axis_db"`
	FrontBack *float64  `json:"front_back"`
	Width     Width     `json:"width"`
	Points    []Reading `json:"points"`
}
type Report struct {
	Rate       int               `json:"rate"`
	Bands      []Band            `json:"bands"`
	MaxGap     float64           `json:"max_gap"`
	Acceptance *AcceptanceReport `json:"acceptance,omitempty"`
}
