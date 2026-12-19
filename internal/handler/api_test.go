package handler

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/KoIvRo/backend/internal/domain"
	"github.com/KoIvRo/backend/internal/repository"
)

type testClasses struct {
	classes map[int]domain.Class
	next    int
}

func (r *testClasses) Create(_ context.Context, c domain.Class) (domain.Class, error) {
	r.next++
	c.ID = r.next
	r.classes[c.ID] = c
	return c, nil
}
func (r *testClasses) List(context.Context, repository.ListOptions) ([]domain.Class, error) {
	return nil, nil
}
func (r *testClasses) GetByID(_ context.Context, id int) (domain.Class, error) {
	c, ok := r.classes[id]
	if !ok {
		return c, repository.ErrNotFound
	}
	return c, nil
}
func (r *testClasses) Update(_ context.Context, id int, c domain.Class) (domain.Class, error) {
	if _, ok := r.classes[id]; !ok {
		return c, repository.ErrNotFound
	}
	c.ID = id
	r.classes[id] = c
	return c, nil
}
func (r *testClasses) Delete(_ context.Context, id int) error {
	if _, ok := r.classes[id]; !ok {
		return repository.ErrNotFound
	}
	delete(r.classes, id)
	return nil
}
func (r *testClasses) MostAttended(context.Context) ([]domain.ClassStats, error) {
	return []domain.ClassStats{}, nil
}

func TestAPIUnauthorizedCreate401(t *testing.T) {
	classes := &testClasses{classes: map[int]domain.Class{}}
	api := New(classes, classes, nil, quietLogger())
	mux := http.NewServeMux()
	auth := NewAuth(nil, "test-secret", 0)
	mux.HandleFunc("POST /api/classes", auth.Required(api.CreateClass))
	create := httptest.NewRequest(http.MethodPost, "/api/classes", nil)
	createResponse := httptest.NewRecorder()
	mux.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusUnauthorized {
		t.Fatalf("create status=%d, want 401", createResponse.Code)
	}
	if got := createResponse.Header().Get("WWW-Authenticate"); got != "" {
		t.Fatalf("login challenge header should be absent, got %q", got)
	}
}

func TestAPIMissingClass404(t *testing.T) {
	classes := &testClasses{classes: map[int]domain.Class{}}
	api := New(classes, classes, nil, quietLogger())
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/classes/{id}", api.GetClass)
	missing := httptest.NewRequest(http.MethodGet, "/api/classes/999999", nil)
	missingResponse := httptest.NewRecorder()
	mux.ServeHTTP(missingResponse, missing)
	if missingResponse.Code != http.StatusNotFound {
		t.Fatalf("missing status=%d, want 404", missingResponse.Code)
	}
}

func TestAPICreateClass201(t *testing.T) {
	classes := &testClasses{classes: map[int]domain.Class{}}
	api := New(classes, classes, nil, quietLogger())
	request := httptest.NewRequest(http.MethodPost, "/api/classes", nil)
	request = request.WithContext(context.WithValue(request.Context(), userKey{}, repository.User{ID: 1, Role: "admin"}))
	request.Body = io.NopCloser(bytes.NewBufferString(`{"name":"Йога","trainer":"Анна","starts_at":"2026-10-01T10:00:00Z","capacity":5}`))
	response := httptest.NewRecorder()
	api.CreateClass(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d: %s", response.Code, response.Body.String())
	}
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
