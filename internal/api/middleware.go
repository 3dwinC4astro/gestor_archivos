package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// statusRecorder guarda el código de respuesta para la métrica.
type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

// instrument cuenta peticiones y mide su duración usando el patrón de la ruta
// (por ejemplo "/api/documents/{id}"), no la URL real, para no crear miles de series.
func (s *Server) instrument(pattern string, next http.HandlerFunc) http.Handler {
	method, route, found := strings.Cut(pattern, " ")
	if !found {
		route = method
		method = "ANY"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		start := time.Now()
		next(rec, r)
		s.metrics.Requests.WithLabelValues(method, route, strconv.Itoa(rec.code)).Inc()
		s.metrics.RequestDuration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
	})
}
