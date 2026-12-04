package webkit

import (
	"fmt"
	"net/http"

	"local/polar-mic/web"
)

type Routes struct {
	Path        string
	BodyLimit   int64
	Sample      func() any
	SampleCases map[string]func() any
	Work        http.HandlerFunc
	Checks      map[string]Check
}

func makeHandler(routes Routes) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web.Assets))
	mux.HandleFunc("GET "+routes.Path+"/sample", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, routes.Sample())
	})
	if len(routes.SampleCases) > 0 {
		mux.HandleFunc("GET "+routes.Path+"/sample/{case}", func(w http.ResponseWriter, r *http.Request) {
			produce, ok := routes.SampleCases[r.PathValue("case")]
			if !ok {
				Problem(w, http.StatusNotFound, fmt.Errorf("未知内置资料：%q", r.PathValue("case")))
				return
			}
			JSON(w, http.StatusOK, produce())
		})
	}
	mux.HandleFunc("POST "+routes.Path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, routes.BodyLimit)
		routes.Work(w, r)
	})
	return securityHeaders(mux)
}
