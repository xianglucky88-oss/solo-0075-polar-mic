package webkit

import (
	"net/http"

	"local/polar-mic/web"
)

type Routes struct {
	Path      string
	BodyLimit int64
	Sample    func() any
	Work      http.HandlerFunc
	Checks    map[string]Check
	Extra     []Route
}

// Route is an additional production endpoint beside the primary one.
type Route struct {
	Path      string
	BodyLimit int64
	Sample    func() any
	Work      http.HandlerFunc
}

func makeHandler(routes Routes) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web.Assets))
	mux.HandleFunc("GET "+routes.Path+"/sample", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, routes.Sample())
	})
	mux.HandleFunc("POST "+routes.Path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, routes.BodyLimit)
		routes.Work(w, r)
	})
	for _, extra := range routes.Extra {
		route := extra
		if route.Sample != nil {
			mux.HandleFunc("GET "+route.Path+"/sample", func(w http.ResponseWriter, r *http.Request) {
				JSON(w, http.StatusOK, route.Sample())
			})
		}
		mux.HandleFunc("POST "+route.Path, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, route.BodyLimit)
			route.Work(w, r)
		})
	}
	return securityHeaders(mux)
}
