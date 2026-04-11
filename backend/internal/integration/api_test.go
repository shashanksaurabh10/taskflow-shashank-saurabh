package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"taskflow/backend/internal/api"
	"taskflow/backend/internal/db"
	"taskflow/backend/internal/handlers"
	"taskflow/backend/internal/middleware"
	"taskflow/backend/internal/store"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run integration tests (e.g. postgres://taskflow:taskflow@localhost:5432/taskflow?sslmode=disable)")
	}
	return dsn
}

// testMigrationsDir resolves backend/migrations regardless of test working directory.
func testMigrationsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "migrations"))
}

func newTestRouter(t *testing.T, dsn string) http.Handler {
	t.Helper()
	t.Setenv("MIGRATIONS_PATH", testMigrationsDir(t))
	if err := db.RunMigrations(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := t.Context()
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	st := store.New(pool)
	secret := []byte("test-secret-key-for-integration-tests-32bytes")
	authH := &handlers.Auth{Store: st, JWTSecret: secret}
	projH := &handlers.Projects{Store: st}
	taskH := &handlers.Tasks{Store: st}

	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.Recoverer)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		api.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Route("/auth", func(r chi.Router) {
		r.Post("/register", authH.Register)
		r.Post("/login", authH.Login)
	})
	r.Group(func(r chi.Router) {
		r.Use(middleware.JWT(secret))
		r.Get("/projects", projH.List)
		r.Post("/projects", projH.Create)
		r.Get("/projects/{projectID}/stats", projH.Stats)
		r.Get("/projects/{projectID}/tasks", taskH.ListByProject)
		r.Post("/projects/{projectID}/tasks", taskH.Create)
		r.Get("/projects/{projectID}", projH.Get)
		r.Patch("/projects/{projectID}", projH.Patch)
		r.Delete("/projects/{projectID}", projH.Delete)
		r.Patch("/tasks/{taskID}", taskH.Patch)
		r.Delete("/tasks/{taskID}", taskH.Delete)
	})
	return r
}

func TestHealth(t *testing.T) {
	dsn := testDSN(t)
	h := newTestRouter(t, dsn)
	srv := httptest.NewServer(h)
	defer srv.Close()

	res, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestAuthRegisterLogin(t *testing.T) {
	dsn := testDSN(t)
	h := newTestRouter(t, dsn)
	srv := httptest.NewServer(h)
	defer srv.Close()

	email := "integration-" + time.Now().Format("20060102150405") + "@example.com"
	body := map[string]string{
		"name":     "Integration User",
		"email":    email,
		"password": "password123",
	}
	b, _ := json.Marshal(body)
	res, err := http.Post(srv.URL+"/auth/register", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(res.Body)
		t.Fatalf("register: %d %s", res.StatusCode, data)
	}
	var reg struct {
		Token string `json:"token"`
		User  struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.NewDecoder(res.Body).Decode(&reg); err != nil {
		t.Fatal(err)
	}
	if reg.Token == "" || reg.User.Email != email {
		t.Fatalf("unexpected register response")
	}

	loginBody := map[string]string{"email": email, "password": "password123"}
	lb, _ := json.Marshal(loginBody)
	res2, err := http.Post(srv.URL+"/auth/login", "application/json", bytes.NewReader(lb))
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(res2.Body)
		t.Fatalf("login: %d %s", res2.StatusCode, data)
	}
}

func TestTasksCRUD(t *testing.T) {
	dsn := testDSN(t)
	h := newTestRouter(t, dsn)
	srv := httptest.NewServer(h)
	defer srv.Close()

	email := "tasktest-" + time.Now().Format("20060102150405") + "@example.com"
	reg := map[string]string{"name": "T", "email": email, "password": "password123"}
	rb, _ := json.Marshal(reg)
	res, err := http.Post(srv.URL+"/auth/register", "application/json", bytes.NewReader(rb))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Token string `json:"token"`
	}
	json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	if out.Token == "" {
		t.Fatal("no token")
	}

	client := &http.Client{}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/projects", bytes.NewReader([]byte(`{"name":"P1","description":"d"}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+out.Token)
	pr, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var proj struct {
		ID string `json:"id"`
	}
	json.NewDecoder(pr.Body).Decode(&proj)
	pr.Body.Close()
	if proj.ID == "" {
		t.Fatal("no project id")
	}

	tbody := []byte(`{"title":"T1","priority":"low"}`)
	req2, _ := http.NewRequest(http.MethodPost, srv.URL+"/projects/"+proj.ID+"/tasks", bytes.NewReader(tbody))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+out.Token)
	tr, err := client.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	var task struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	json.NewDecoder(tr.Body).Decode(&task)
	tr.Body.Close()
	if task.ID == "" || task.Status != "todo" {
		t.Fatalf("task: %+v", task)
	}

	patch := []byte(`{"status":"done"}`)
	req3, _ := http.NewRequest(http.MethodPatch, srv.URL+"/tasks/"+task.ID, bytes.NewReader(patch))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Authorization", "Bearer "+out.Token)
	up, err := client.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	var updated struct {
		Status string `json:"status"`
	}
	json.NewDecoder(up.Body).Decode(&updated)
	up.Body.Close()
	if updated.Status != "done" {
		t.Fatalf("want done got %q", updated.Status)
	}
}
