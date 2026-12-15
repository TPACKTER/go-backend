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
	"time"

	"github.com/TPACKTER/go-backend/internal/auth"
	"github.com/TPACKTER/go-backend/internal/task"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// fakeStore is an in-memory task.Store used to test handlers without a database.
type fakeStore struct {
	tasks  map[int64]task.Task
	owners map[int64]uuid.UUID
	nextID int64
}

func newFakeStore() *fakeStore {
	return &fakeStore{tasks: map[int64]task.Task{}, owners: map[int64]uuid.UUID{}, nextID: 1}
}

func (f *fakeStore) List(_ context.Context, userID uuid.UUID) ([]task.Task, error) {
	out := []task.Task{}
	for id := int64(1); id < f.nextID; id++ {
		if t, ok := f.tasks[id]; ok && f.owners[id] == userID {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) Get(_ context.Context, userID uuid.UUID, id int64) (task.Task, error) {
	t, ok := f.tasks[id]
	if !ok || f.owners[id] != userID {
		return task.Task{}, task.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) Create(_ context.Context, userID uuid.UUID, title string) (task.Task, error) {
	t := task.Task{ID: f.nextID, Title: title}
	f.tasks[t.ID] = t
	f.owners[t.ID] = userID
	f.nextID++
	return t, nil
}

func (f *fakeStore) SetDone(ctx context.Context, userID uuid.UUID, id int64, done bool) (task.Task, error) {
	t, err := f.Get(ctx, userID, id)
	if err != nil {
		return task.Task{}, err
	}
	t.Done = done
	f.tasks[id] = t
	return t, nil
}

func (f *fakeStore) Delete(ctx context.Context, userID uuid.UUID, id int64) error {
	if _, err := f.Get(ctx, userID, id); err != nil {
		return err
	}
	delete(f.tasks, id)
	return nil
}

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

const testSecret = "test-secret"

var (
	alice = uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000001")
	bob   = uuid.MustParse("bbbbbbbb-0000-0000-0000-000000000002")
)

// newTestServer uses the real auth middleware with a test secret, so these
// tests cover routing, auth and handlers together.
func newTestServer() http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(newFakeStore(), okPinger{}, auth.NewSecretVerifier(testSecret).Middleware, log)
}

func tokenFor(t *testing.T, user uuid.UUID) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   user.String(),
		Audience:  jwt.ClaimStrings{"authenticated"},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// do sends a request as the given user; uuid.Nil sends no token.
func do(t *testing.T, h http.Handler, user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != uuid.Nil {
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTaskLifecycle(t *testing.T) {
	h := newTestServer()

	rec := do(t, h, alice, "POST", "/tasks", `{"title":"learn Go"}`)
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

	rec = do(t, h, alice, "PATCH", "/tasks/1", `{"done":true}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"done":true`) {
		t.Fatalf("update: got %d, body %s", rec.Code, rec.Body)
	}

	if rec = do(t, h, alice, "DELETE", "/tasks/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: got %d", rec.Code)
	}
	if rec = do(t, h, alice, "GET", "/tasks/1", ""); rec.Code != http.StatusNotFound {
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
			if rec := do(t, h, alice, tc.method, tc.path, tc.body); rec.Code != http.StatusBadRequest {
				t.Errorf("got %d, want 400 (body %s)", rec.Code, rec.Body)
			}
		})
	}
}

func TestAuthRequired(t *testing.T) {
	h := newTestServer()

	if rec := do(t, h, uuid.Nil, "GET", "/tasks", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /tasks without token: got %d, want 401", rec.Code)
	}
	if rec := do(t, h, uuid.Nil, "GET", "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("GET /healthz without token: got %d, want 200", rec.Code)
	}
}

func TestUsersCannotSeeEachOthersTasks(t *testing.T) {
	h := newTestServer()

	if rec := do(t, h, alice, "POST", "/tasks", `{"title":"alice's task"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d", rec.Code)
	}

	if rec := do(t, h, bob, "GET", "/tasks", ""); rec.Body.String() != "[]\n" {
		t.Errorf("bob's list = %s, want empty", rec.Body)
	}
	for _, method := range []string{"GET", "PATCH", "DELETE"} {
		if rec := do(t, h, bob, method, "/tasks/1", `{"done":true}`); rec.Code != http.StatusNotFound {
			t.Errorf("bob %s /tasks/1: got %d, want 404", method, rec.Code)
		}
	}
	if rec := do(t, h, alice, "GET", "/tasks/1", ""); !strings.Contains(rec.Body.String(), `"done":false`) {
		t.Errorf("alice's task changed: %s", rec.Body)
	}
}
