package webkit

import (
	"net/http"

	"local/polar-mic/web"
)

type Routes struct {
	Path        string
	BodyLimit   int64
	Sample      func() any
	SweepSample func() any
	Work        http.HandlerFunc
	Checks      map[string]Check
}

func makeHandler(routes Routes) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web.Assets))
	mux.HandleFunc("GET "+routes.Path+"/sample", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, routes.Sample())
	})
	if routes.SweepSample != nil {
		mux.HandleFunc("GET "+routes.Path+"/sweep-sample", func(w http.ResponseWriter, r *http.Request) {
			JSON(w, http.StatusOK, routes.SweepSample())
		})
	}
	mux.HandleFunc("POST "+routes.Path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, routes.BodyLimit)
		routes.Work(w, r)
	})
	return securityHeaders(mux)
}
