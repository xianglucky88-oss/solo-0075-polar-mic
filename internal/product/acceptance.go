package product

import (
	"net/http"

	"local/polar-mic/internal/envelope"
	"local/polar-mic/internal/webkit"
)

const acceptEndpoint = "/api/envelope-acceptance"

func acceptRoutes() webkit.Routes {
	return webkit.Routes{
		Path:      acceptEndpoint,
		BodyLimit: 4 << 20,
		Sample:    func() any { return acceptanceSample("breakpoint") },
		Work:      acceptanceWork,
		Checks:    acceptanceChecks(),
	}
}

func acceptanceWork(w http.ResponseWriter, r *http.Request) {
	var input envelope.Input
	if err := webkit.Decode(r, &input); err != nil {
		webkit.Problem(w, 400, err)
		return
	}
	report, err := envelope.Evaluate(input)
	if err != nil {
		webkit.Problem(w, 422, err)
		return
	}
	webkit.JSON(w, 200, report)
}
