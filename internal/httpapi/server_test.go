package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TPACKTER/go-backend/internal/task"
)

// fakeStore is an in-memory task.Store used to test handlers without a database.
type fakeStore struct {
	tasks  map[int64]task.Task
	nextID int64
}

func newFakeStore() *fakeStore { return &fakeStore{tasks: map[int64]task.Task{}, nextID: 1} }

func (f *fakeStore) List(context.Context) ([]task.Task, error) {
	out := []task.Task{}
	for id := int64(1); id < f.nextID; id++ {
		if t, ok := f.tasks[id]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) Get(_ context.Context, id int64) (task.Task, error) {
	t, ok := f.tasks[id]
	if !ok {
		return task.Task{}, task.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) Create(_ context.Context, title string) (task.Task, error) {
	t := task.Task{ID: f.nextID, Title: title}
	f.tasks[t.ID] = t
	f.nextID++
	return t, nil
}

func (f *fakeStore) SetDone(_ context.Context, id int64, done bool) (task.Task, error) {
	t, ok := f.tasks[id]
	if !ok {
		return task.Task{}, task.ErrNotFound
	}
	t.Done = done
	f.tasks[id] = t
	return t, nil
}

func (f *fakeStore) Delete(_ context.Context, id int64) error {
	if _, ok := f.tasks[id]; !ok {
		return task.ErrNotFound
	}
	delete(f.tasks, id)
	return nil
}

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

func newTestServer() http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(newFakeStore(), okPinger{}, log)
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTaskLifecycle(t *testing.T) {
	h := newTestServer()

	rec := do(t, h, "POST", "/tasks", `{"title":"learn Go"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d, body %s", rec.Code, rec.Body)
	}
	var created task.Task
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Title != "learn Go" || created.Done {
		t.Fatalf("unexpected task: %+v", created)
	}

	rec = do(t, h, "PATCH", "/tasks/1", `{"done":true}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"done":true`) {
		t.Fatalf("update: got %d, body %s", rec.Code, rec.Body)
	}

	if rec = do(t, h, "DELETE", "/tasks/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: got %d", rec.Code)
	}
	if rec = do(t, h, "GET", "/tasks/1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete: got %d", rec.Code)
	}
}

func TestBadRequests(t *testing.T) {
	h := newTestServer()

	tests := []struct {
		name, method, path, body string
	}{
		{"empty title", "POST", "/tasks", `{"title":"  "}`},
		{"invalid json", "POST", "/tasks", `{`},
		{"unknown field", "POST", "/tasks", `{"title":"x","extra":1}`},
		{"bad id", "GET", "/tasks/abc", ""},
		{"missing done", "PATCH", "/tasks/1", `{}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if rec := do(t, h, tc.method, tc.path, tc.body); rec.Code != http.StatusBadRequest {
				t.Errorf("got %d, want 400 (body %s)", rec.Code, rec.Body)
			}
		})
	}
}
