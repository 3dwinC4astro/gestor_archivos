// Package storage guarda los documentos en disco y su índice de metadatos en un archivo JSON.
package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"
)

// ErrNotFound se devuelve cuando el documento no existe.
var ErrNotFound = errors.New("documento no encontrado")

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

// Document son los metadatos de un archivo subido.
type Document struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Store guarda los archivos en <dir>/files y el índice en <dir>/index.json.
type Store struct {
	dir  string
	mu   sync.RWMutex
	docs map[string]Document
}

// New crea el almacenamiento y carga el índice si ya existe.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o750); err != nil {
		return nil, fmt.Errorf("creando directorio de datos: %w", err)
	}
	s := &Store{dir: dir, docs: map[string]Document{}}

	data, err := os.ReadFile(s.indexPath())
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, fmt.Errorf("leyendo índice: %w", err)
	}
	var list []Document
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("índice corrupto: %w", err)
	}
	for _, d := range list {
		s.docs[d.ID] = d
	}
	return s, nil
}

// Create guarda un archivo nuevo leyendo r en streaming (no lo carga completo en memoria).
func (s *Store) Create(name, contentType string, r io.Reader) (Document, error) {
	id, err := newID()
	if err != nil {
		return Document{}, err
	}
	size, sum, err := s.writeFile(id, r)
	if err != nil {
		return Document{}, err
	}
	now := time.Now().UTC()
	doc := Document{
		ID: id, Name: cleanName(name), ContentType: contentType,
		Size: size, SHA256: sum, CreatedAt: now, UpdatedAt: now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.docs[id] = doc
	if err := s.persist(); err != nil {
		delete(s.docs, id)
		_ = os.Remove(s.filePath(id))
		return Document{}, err
	}
	return doc, nil
}

// Replace sustituye el contenido de un documento existente.
func (s *Store) Replace(id, name, contentType string, r io.Reader) (Document, error) {
	if _, err := s.Get(id); err != nil {
		return Document{}, err
	}
	size, sum, err := s.writeFile(id, r)
	if err != nil {
		return Document{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.docs[id]
	if !ok {
		return Document{}, ErrNotFound
	}
	doc.Name = cleanName(name)
	doc.ContentType = contentType
	doc.Size = size
	doc.SHA256 = sum
	doc.UpdatedAt = time.Now().UTC()
	s.docs[id] = doc
	return doc, s.persist()
}

// Get devuelve los metadatos de un documento.
func (s *Store) Get(id string) (Document, error) {
	if !idPattern.MatchString(id) {
		return Document{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	doc, ok := s.docs[id]
	if !ok {
		return Document{}, ErrNotFound
	}
	return doc, nil
}

// List devuelve todos los documentos, del más reciente al más antiguo.
func (s *Store) List() []Document {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Document, 0, len(s.docs))
	for _, d := range s.docs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// Open abre el archivo para descargarlo. Quien llama debe cerrarlo.
func (s *Store) Open(id string) (*os.File, Document, error) {
	doc, err := s.Get(id)
	if err != nil {
		return nil, Document{}, err
	}
	f, err := os.Open(s.filePath(id))
	if err != nil {
		return nil, Document{}, fmt.Errorf("abriendo archivo: %w", err)
	}
	return f, doc, nil
}

// Delete elimina el documento y su archivo.
func (s *Store) Delete(id string) error {
	if !idPattern.MatchString(id) {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.docs[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.docs, id)
	if err := s.persist(); err != nil {
		s.docs[id] = doc
		return err
	}
	if err := os.Remove(s.filePath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("borrando archivo: %w", err)
	}
	return nil
}

// Stats devuelve cuántos documentos hay y cuántos bytes ocupan.
func (s *Store) Stats() (count int, bytes int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.docs {
		bytes += d.Size
	}
	return len(s.docs), bytes
}

// Ready comprueba que el directorio de datos se puede escribir.
func (s *Store) Ready() error {
	f, err := os.CreateTemp(s.dir, ".ready-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

// writeFile escribe primero a un temporal y lo renombra al final, calculando el SHA-256 en el camino.
func (s *Store) writeFile(id string, r io.Reader) (int64, string, error) {
	tmp, err := os.CreateTemp(filepath.Join(s.dir, "files"), "upload-*")
	if err != nil {
		return 0, "", fmt.Errorf("creando temporal: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, h), r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, "", err
	}
	if err := os.Rename(tmp.Name(), s.filePath(id)); err != nil {
		return 0, "", fmt.Errorf("guardando archivo: %w", err)
	}
	return size, hex.EncodeToString(h.Sum(nil)), nil
}

// persist escribe el índice; quien llama debe tener el lock de escritura.
func (s *Store) persist() error {
	list := make([]Document, 0, len(s.docs))
	for _, d := range s.docs {
		list = append(list, d)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.indexPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o640); err != nil {
		return fmt.Errorf("escribiendo índice: %w", err)
	}
	return os.Rename(tmp, s.indexPath())
}

func (s *Store) indexPath() string         { return filepath.Join(s.dir, "index.json") }
func (s *Store) filePath(id string) string { return filepath.Join(s.dir, "files", id) }

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generando id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// cleanName evita rutas como "../../etc/passwd" en el nombre original.
func cleanName(name string) string {
	n := filepath.Base(filepath.Clean("/" + name))
	if n == "/" || n == "." || n == "" {
		return "sin-nombre"
	}
	return n
}
