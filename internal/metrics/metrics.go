// Package metrics define las métricas que Prometheus recoge en /metrics.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics agrupa los contadores e histogramas de la aplicación.
type Metrics struct {
	Registry        *prometheus.Registry
	Requests        *prometheus.CounterVec
	RequestDuration *prometheus.HistogramVec
	UploadDuration  *prometheus.HistogramVec
	UploadSize      prometheus.Histogram
	UploadErrors    *prometheus.CounterVec
}

// StatsFunc devuelve cuántos documentos hay y cuántos bytes ocupan.
type StatsFunc func() (count int, bytes int64)

// New registra todas las métricas en un registro propio.
func New(stats StatsFunc) *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	f := promauto.With(reg)

	m := &Metrics{
		Registry: reg,
		Requests: f.NewCounterVec(prometheus.CounterOpts{
			Name: "docs_http_requests_total",
			Help: "Peticiones HTTP por método, ruta y código de respuesta.",
		}, []string{"method", "route", "code"}),

		RequestDuration: f.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "docs_http_request_duration_seconds",
			Help:    "Duración de las peticiones HTTP.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route"}),

		// La métrica clave para medir capacidad: cuánto tarda una subida según el tamaño del archivo.
		UploadDuration: f.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "docs_upload_duration_seconds",
			Help:    "Tiempo de recepción, hash y guardado de un archivo, por rango de tamaño.",
			Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 20, 30, 60},
		}, []string{"size_class"}),

		UploadSize: f.NewHistogram(prometheus.HistogramOpts{
			Name:    "docs_upload_size_bytes",
			Help:    "Tamaño de los archivos subidos.",
			Buckets: prometheus.ExponentialBuckets(1024, 4, 10), // 1 KB … 256 MB
		}),

		UploadErrors: f.NewCounterVec(prometheus.CounterOpts{
			Name: "docs_upload_errors_total",
			Help: "Subidas fallidas por motivo.",
		}, []string{"reason"}),
	}

	f.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "docs_documents_stored",
		Help: "Documentos almacenados actualmente.",
	}, func() float64 { c, _ := stats(); return float64(c) })

	f.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "docs_storage_bytes",
		Help: "Bytes ocupados por los documentos.",
	}, func() float64 { _, b := stats(); return float64(b) })

	return m
}

// SizeClass agrupa los tamaños en rangos para comparar latencias en Grafana.
func SizeClass(bytes int64) string {
	const mb = 1 << 20
	switch {
	case bytes < 1*mb:
		return "menos_1MB"
	case bytes < 10*mb:
		return "1_10MB"
	case bytes < 50*mb:
		return "10_50MB"
	default:
		return "mas_50MB"
	}
}
