// Package httpapi exposes the REST API over net/http.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TPACKTER/go-backend/internal/auth"
	"github.com/TPACKTER/go-backend/internal/task"
	"github.com/google/uuid"
)

// Pinger reports whether a dependency (the database) is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Server struct {
	tasks task.Store
	db    Pinger
	log   *slog.Logger
}

// NewServer wires the routes. /healthz is public; every /tasks route passes
// through requireAuth, which must put the user ID in the request context.
func NewServer(tasks task.Store, db Pinger, requireAuth func(http.Handler) http.Handler, log *slog.Logger) http.Handler {
	s := &Server{tasks: tasks, db: db, log: log}

	protected := http.NewServeMux()
	protected.HandleFunc("GET /tasks", s.listTasks)
	protected.HandleFunc("POST /tasks", s.createTask)
	protected.HandleFunc("GET /tasks/{id}", s.getTask)
	protected.HandleFunc("PATCH /tasks/{id}", s.updateTask)
	protected.HandleFunc("DELETE /tasks/{id}", s.deleteTask)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.Handle("/", requireAuth(protected))

	return s.logRequests(mux)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unreachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.tasks.List(r.Context(), user(r))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	t, err := s.tasks.Get(r.Context(), user(r), id)
	s.respond(w, http.StatusOK, t, err)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string `json:"title"`
	}
	if !decode(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" || len(title) > 200 {
		writeError(w, http.StatusBadRequest, "title must be 1-200 characters")
		return
	}
	t, err := s.tasks.Create(r.Context(), user(r), title)
	s.respond(w, http.StatusCreated, t, err)
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var body struct {
		Done *bool `json:"done"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Done == nil {
		writeError(w, http.StatusBadRequest, "done is required")
		return
	}
	t, err := s.tasks.SetDone(r.Context(), user(r), id, *body.Done)
	s.respond(w, http.StatusOK, t, err)
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := s.tasks.Delete(r.Context(), user(r), id); err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// respond writes v with the given status, or maps err to an error response.
func (s *Server) respond(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case errors.Is(err, task.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		s.internalError(w, err)
	default:
		writeJSON(w, status, v)
	}
}

func (s *Server) internalError(w http.ResponseWriter, err error) {
	s.log.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start))
	})
}

// user returns the authenticated user. Routes reach it only through
// requireAuth, so a missing user is a wiring bug, not a client error.
func user(r *http.Request) uuid.UUID {
	id, ok := auth.UserID(r.Context())
	if !ok {
		panic("httpapi: handler reached without authenticated user")
	}
	return id
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

const maxBodyBytes = 1 << 20

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
