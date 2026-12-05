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
		Work:      work,
		Checks:    allChecks(),
		Extra:     []webkit.Route{reconcileRoutes()},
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

func allChecks() map[string]webkit.Check {
	checks := checks()
	for name, check := range reconcileChecks() {
		checks[name] = check
	}
	return checks
}
