package storage

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s, dir
}

func TestCreateGetAndDownload(t *testing.T) {
	s, _ := newStore(t)

	doc, err := s.Create("informe.txt", "text/plain", strings.NewReader("hola mundo"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.Size != 10 {
		t.Errorf("Size = %d, se esperaba 10", doc.Size)
	}
	// sha256("hola mundo")
	if doc.SHA256 != "0b894166d3336435c800bea36ff21b29eaa801a52f584c006c49289a0dcf6e2f" {
		t.Errorf("SHA256 inesperado: %s", doc.SHA256)
	}

	got, err := s.Get(doc.ID)
	if err != nil || got.Name != "informe.txt" {
		t.Fatalf("Get = %+v, %v", got, err)
	}

	f, _, err := s.Open(doc.ID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	if string(b) != "hola mundo" {
		t.Errorf("contenido = %q", b)
	}
}

func TestNameIsSanitized(t *testing.T) {
	s, _ := newStore(t)
	doc, err := s.Create("../../etc/passwd", "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Name != "passwd" {
		t.Errorf("Name = %q, se esperaba passwd", doc.Name)
	}
}

func TestReplaceAndDelete(t *testing.T) {
	s, _ := newStore(t)
	doc, _ := s.Create("a.txt", "text/plain", strings.NewReader("uno"))

	upd, err := s.Replace(doc.ID, "b.txt", "text/plain", strings.NewReader("dos dos"))
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if upd.Name != "b.txt" || upd.Size != 7 {
		t.Errorf("Replace = %+v", upd)
	}

	if err := s.Delete(doc.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := s.Get(doc.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get después de borrar: %v", err)
	}
	if err := s.Delete(doc.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete repetido: %v", err)
	}
}

func TestInvalidIDs(t *testing.T) {
	s, _ := newStore(t)
	for _, id := range []string{"", "../index.json", "ZZZ", strings.Repeat("a", 31)} {
		if _, err := s.Get(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q) = %v", id, err)
		}
	}
	if _, err := s.Replace("nope", "x", "", strings.NewReader("x")); !errors.Is(err, ErrNotFound) {
		t.Errorf("Replace inexistente: %v", err)
	}
}

func TestIndexSurvivesRestart(t *testing.T) {
	s, dir := newStore(t)
	_, _ = s.Create("a.txt", "text/plain", strings.NewReader("aaa"))
	_, _ = s.Create("b.txt", "text/plain", strings.NewReader("bbbb"))

	s2, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	count, bytes := s2.Stats()
	if count != 2 || bytes != 7 {
		t.Errorf("Stats = %d, %d; se esperaba 2, 7", count, bytes)
	}
	if len(s2.List()) != 2 {
		t.Errorf("List tiene %d elementos", len(s2.List()))
	}
	if err := s2.Ready(); err != nil {
		t.Errorf("Ready: %v", err)
	}
}
