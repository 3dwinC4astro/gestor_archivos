package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3dwinc4astro/gestor_archivos/internal/metrics"
	"github.com/3dwinc4astro/gestor_archivos/internal/storage"
)

func newTestServer(t *testing.T, maxBytes int64) http.Handler {
	t.Helper()
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := metrics.New(store.Stats)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(store, m, maxBytes, log).Routes()
}

func multipartBody(t *testing.T, field, filename, content string) (*bytes.Buffer, string) {
	t.Helper()
	buf := &bytes.Buffer{}
	w := multipart.NewWriter(buf)
	fw, err := w.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte(content))
	_ = w.Close()
	return buf, w.FormDataContentType()
}

func do(t *testing.T, h http.Handler, method, path string, body io.Reader, ct string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func upload(t *testing.T, h http.Handler, name, content string) storage.Document {
	t.Helper()
	body, ct := multipartBody(t, "file", name, content)
	rec := do(t, h, http.MethodPost, "/api/documents", body, ct)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body)
	}
	var doc storage.Document
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestCRUDFlow(t *testing.T) {
	h := newTestServer(t, 1<<20)

	doc := upload(t, h, "notas.txt", "contenido de prueba")
	if doc.Name != "notas.txt" || doc.Size != 19 {
		t.Fatalf("doc = %+v", doc)
	}

	// Listar
	rec := do(t, h, http.MethodGet, "/api/documents", nil, "")
	var list []storage.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 1 {
		t.Fatalf("list = %d elementos", len(list))
	}

	// Descargar
	rec = do(t, h, http.MethodGet, "/api/documents/"+doc.ID+"/download", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "contenido de prueba" {
		t.Fatalf("download = %d %q", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "notas.txt") {
		t.Errorf("Content-Disposition = %q", rec.Header().Get("Content-Disposition"))
	}

	// Actualizar
	body, ct := multipartBody(t, "file", "notas-v2.txt", "nueva versión")
	rec = do(t, h, http.MethodPut, "/api/documents/"+doc.ID, body, ct)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "notas-v2.txt") {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}

	// Borrar
	rec = do(t, h, http.MethodDelete, "/api/documents/"+doc.ID, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d", rec.Code)
	}
	rec = do(t, h, http.MethodGet, "/api/documents/"+doc.ID, nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET después de borrar = %d", rec.Code)
	}
}

func TestUploadTooLarge(t *testing.T) {
	h := newTestServer(t, 1024)
	body, ct := multipartBody(t, "file", "grande.bin", strings.Repeat("x", 4096))
	rec := do(t, h, http.MethodPost, "/api/documents", body, ct)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("code = %d, se esperaba 413", rec.Code)
	}
}

func TestUploadWithoutFile(t *testing.T) {
	h := newTestServer(t, 1<<20)
	body, ct := multipartBody(t, "otro", "a.txt", "x")
	rec := do(t, h, http.MethodPost, "/api/documents", body, ct)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, se esperaba 400", rec.Code)
	}
	rec = do(t, h, http.MethodPost, "/api/documents", strings.NewReader("{}"), "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code JSON = %d, se esperaba 400", rec.Code)
	}
}

func TestNotFoundAndHealth(t *testing.T) {
	h := newTestServer(t, 1<<20)
	for _, path := range []string{"/api/documents/noexiste", "/api/documents/noexiste/download"} {
		if rec := do(t, h, http.MethodGet, path, nil, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d", path, rec.Code)
		}
	}
	body, ct := multipartBody(t, "file", "a.txt", "x")
	if rec := do(t, h, http.MethodPut, "/api/documents/noexiste", body, ct); rec.Code != http.StatusNotFound {
		t.Errorf("PUT inexistente = %d", rec.Code)
	}
	for _, path := range []string{"/healthz", "/readyz", "/"} {
		if rec := do(t, h, http.MethodGet, path, nil, ""); rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d", path, rec.Code)
		}
	}
}

func TestMetricsEndpoint(t *testing.T) {
	h := newTestServer(t, 1<<20)
	upload(t, h, "a.txt", "hola")

	rec := do(t, h, http.MethodGet, "/metrics", nil, "")
	out := rec.Body.String()
	for _, want := range []string{
		"docs_upload_duration_seconds",
		"docs_documents_stored 1",
		`docs_http_requests_total{code="201",method="POST",route="/api/documents"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("/metrics no contiene %q", want)
		}
	}
}

func TestSizeClass(t *testing.T) {
	cases := map[int64]string{
		10:        "menos_1MB",
		2 << 20:   "1_10MB",
		20 << 20:  "10_50MB",
		200 << 20: "mas_50MB",
	}
	for size, want := range cases {
		if got := metrics.SizeClass(size); got != want {
			t.Errorf("SizeClass(%d) = %s, se esperaba %s", size, got, want)
		}
	}
}
