package product

import (
	"local/polar-mic/internal/measure"
	"local/polar-mic/internal/webkit"
	"net/http"
)

const endpoint = "/api/polar-mic"

func Routes() webkit.Routes {
	return webkit.Routes{
		Path:      endpoint,
		BodyLimit: 20 << 20,
		Sample:    func() any { return sample() },
		SampleCases: map[string]func() any{
			"dual": func() any { return dualInput() },
		},
		Work:   work,
		Checks: checks(),
	}
}
func work(w http.ResponseWriter, r *http.Request) {
	var input measure.Input
	if err := webkit.Decode(r, &input); err != nil {
		webkit.Problem(w, 400, err)
		return
	}
	report, err := measure.Analyze(input)
	if err != nil {
		webkit.Problem(w, 422, err)
		return
	}
	webkit.JSON(w, 200, report)
}
