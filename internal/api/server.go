// Package api expone el CRUD de documentos por HTTP.
package api

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/3dwinc4astro/gestor_archivos/internal/metrics"
	"github.com/3dwinc4astro/gestor_archivos/internal/storage"
)

//go:embed ui.html
var uiHTML []byte

// Server une el almacenamiento, las métricas y las rutas HTTP.
type Server struct {
	store    *storage.Store
	metrics  *metrics.Metrics
	maxBytes int64
	log      *slog.Logger
}

// New crea el servidor. maxBytes es el tamaño máximo permitido por subida.
func New(store *storage.Store, m *metrics.Metrics, maxBytes int64, log *slog.Logger) *Server {
	return &Server{store: store, metrics: m, maxBytes: maxBytes, log: log}
}

// Routes registra todas las rutas, cada una medida con su patrón como etiqueta.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, h http.HandlerFunc) {
		mux.Handle(pattern, s.instrument(pattern, h))
	}

	handle("GET /{$}", s.ui)
	handle("GET /healthz", s.healthz)
	handle("GET /readyz", s.readyz)
	mux.Handle("GET /metrics", promhttp.HandlerFor(s.metrics.Registry, promhttp.HandlerOpts{}))

	handle("POST /api/documents", s.create)
	handle("GET /api/documents", s.list)
	handle("GET /api/documents/{id}", s.get)
	handle("GET /api/documents/{id}/download", s.download)
	handle("PUT /api/documents/{id}", s.update)
	handle("DELETE /api/documents/{id}", s.delete)
	return mux
}

func (s *Server) ui(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(uiHTML)
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, _ *http.Request) {
	if err := s.store.Ready(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "almacenamiento no disponible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// create recibe multipart/form-data con el campo "file".
func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	doc, ok := s.receiveUpload(w, r, func(name, ct string, body io.Reader) (storage.Document, error) {
		return s.store.Create(name, ct, body)
	})
	if ok {
		writeJSON(w, http.StatusCreated, doc)
	}
}

// update reemplaza el archivo de un documento existente.
func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	doc, ok := s.receiveUpload(w, r, func(name, ct string, body io.Reader) (storage.Document, error) {
		return s.store.Replace(id, name, ct, body)
	})
	if ok {
		writeJSON(w, http.StatusOK, doc)
	}
}

type saveFunc func(name, contentType string, body io.Reader) (storage.Document, error)

// receiveUpload lee el multipart en streaming, mide el tiempo y registra las métricas de subida.
func (s *Server) receiveUpload(w http.ResponseWriter, r *http.Request, save saveFunc) (storage.Document, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.maxBytes)

	part, err := filePart(r)
	if err != nil {
		s.uploadFailed(w, err)
		return storage.Document{}, false
	}
	defer part.Close()

	start := time.Now()
	doc, err := save(part.FileName(), contentType(part), part)
	if err != nil {
		s.uploadFailed(w, err)
		return storage.Document{}, false
	}
	elapsed := time.Since(start)

	s.metrics.UploadDuration.WithLabelValues(metrics.SizeClass(doc.Size)).Observe(elapsed.Seconds())
	s.metrics.UploadSize.Observe(float64(doc.Size))
	s.log.Info("documento guardado", "id", doc.ID, "bytes", doc.Size, "segundos", elapsed.Seconds())
	return doc, true
}

var errNoFile = errors.New(`falta el campo "file" en el formulario`)

func filePart(r *http.Request) (*multipart.Part, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, errNoFile
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errNoFile
			}
			return nil, err
		}
		if part.FormName() == "file" && part.FileName() != "" {
			return part, nil
		}
		_ = part.Close()
	}
}

func (s *Server) uploadFailed(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		s.metrics.UploadErrors.WithLabelValues("too_large").Inc()
		writeError(w, http.StatusRequestEntityTooLarge,
			"el archivo supera el máximo de "+strconv.FormatInt(s.maxBytes>>20, 10)+" MB")
	case errors.Is(err, errNoFile):
		s.metrics.UploadErrors.WithLabelValues("no_file").Inc()
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, storage.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		s.metrics.UploadErrors.WithLabelValues("internal").Inc()
		s.log.Error("error guardando archivo", "error", err)
		writeError(w, http.StatusInternalServerError, "no se pudo guardar el archivo")
	}
}

func (s *Server) list(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.List())
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	doc, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	f, doc, err := s.store.Open(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		s.log.Error("error abriendo archivo", "error", err)
		writeError(w, http.StatusInternalServerError, "no se pudo leer el archivo")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", doc.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": doc.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, doc.Name, doc.UpdatedAt, f)
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(r.PathValue("id")); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		s.log.Error("error borrando", "error", err)
		writeError(w, http.StatusInternalServerError, "no se pudo borrar")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// contentType usa el tipo que envía el navegador o, si no hay, el de la extensión.
func contentType(p *multipart.Part) string {
	ct := p.Header.Get("Content-Type")
	if ct == "" || ct == "application/octet-stream" {
		if byExt := mime.TypeByExtension(filepath.Ext(p.FileName())); byExt != "" {
			return byExt
		}
		return "application/octet-stream"
	}
	return ct
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
