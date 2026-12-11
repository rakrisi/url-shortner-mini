package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"urlshortener/internal/auth"
	"urlshortener/internal/store"
)

const testPassword = "secret"

func newTestHandler(t *testing.T) (*http.ServeMux, *store.Store) {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "links.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	webDir := t.TempDir()
	for _, name := range []string{"app.html", "login.html"} {
		if err := os.WriteFile(filepath.Join(webDir, name), []byte("<!doctype html><title>"+name+"</title>"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	app := New(st, auth.New(testPassword, "test-secret"), "http://localhost:8080", webDir)
	return app.Routes(), st
}

func login(t *testing.T, mux *http.ServeMux) *http.Cookie {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"`+testPassword+`"}`))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("login: expected 204, got %d: %s", recorder.Code, recorder.Body.String())
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login: no session cookie set")
	}
	return cookies[0]
}

func do(t *testing.T, mux *http.ServeMux, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)
	return recorder
}

func TestGuards(t *testing.T) {
	mux, _ := newTestHandler(t)

	if code := do(t, mux, http.MethodGet, "/api/links", "", nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}

	recorder := do(t, mux, http.MethodGet, "/", "", nil)
	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != "/login" {
		t.Fatalf("expected redirect to /login, got %d %q", recorder.Code, recorder.Header().Get("Location"))
	}

	if code := do(t, mux, http.MethodGet, "/login", "", nil).Code; code != http.StatusOK {
		t.Fatalf("expected login page 200, got %d", code)
	}
}

func TestCreateRedirectAndCount(t *testing.T) {
	mux, _ := newTestHandler(t)
	cookie := login(t, mux)

	recorder := do(t, mux, http.MethodPost, "/api/links", `{"url":"https://go.dev","alias":"golang","title":"Go"}`, cookie)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var created linkResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.ShortURL != "http://localhost:8080/golang" {
		t.Fatalf("unexpected short URL %q", created.ShortURL)
	}

	redirect := do(t, mux, http.MethodGet, "/golang", "", nil)
	if redirect.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", redirect.Code)
	}
	if location := redirect.Header().Get("Location"); location != "https://go.dev" {
		t.Fatalf("expected redirect to https://go.dev, got %q", location)
	}

	list := do(t, mux, http.MethodGet, "/api/links", "", cookie)
	if list.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", list.Code)
	}
	var payload struct {
		Links []linkResponse `json:"links"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(payload.Links) != 1 || payload.Links[0].ClickCount != 1 {
		t.Fatalf("expected one link with one click, got %+v", payload.Links)
	}

	do(t, mux, http.MethodGet, "/golang", "", nil)
	list = do(t, mux, http.MethodGet, "/api/links", "", cookie)
	if err := json.Unmarshal(list.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if payload.Links[0].ClickCount != 2 {
		t.Fatalf("expected two clicks, got %d", payload.Links[0].ClickCount)
	}
}

func TestCreateGeneratedCode(t *testing.T) {
	mux, _ := newTestHandler(t)
	cookie := login(t, mux)

	recorder := do(t, mux, http.MethodPost, "/api/links", `{"url":"https://example.com"}`, cookie)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var created linkResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(created.Code) != 7 {
		t.Fatalf("expected a 7-character code, got %q", created.Code)
	}
}

func TestValidationAndConflicts(t *testing.T) {
	mux, _ := newTestHandler(t)
	cookie := login(t, mux)

	cases := []struct {
		name   string
		body   string
		status int
		field  string
	}{
		{"bad scheme", `{"url":"javascript:alert(1)"}`, http.StatusUnprocessableEntity, "url"},
		{"missing url", `{"url":""}`, http.StatusUnprocessableEntity, "url"},
		{"short alias", `{"url":"https://example.com","alias":"ab"}`, http.StatusUnprocessableEntity, "alias"},
		{"reserved alias", `{"url":"https://example.com","alias":"api"}`, http.StatusUnprocessableEntity, "alias"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := do(t, mux, http.MethodPost, "/api/links", tc.body, cookie)
			if recorder.Code != tc.status {
				t.Fatalf("expected %d, got %d: %s", tc.status, recorder.Code, recorder.Body.String())
			}
			var payload struct {
				Field string `json:"field"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if payload.Field != tc.field {
				t.Fatalf("expected field %q, got %q", tc.field, payload.Field)
			}
		})
	}

	if recorder := do(t, mux, http.MethodPost, "/api/links", `{"url":"https://go.dev","alias":"golang"}`, cookie); recorder.Code != http.StatusCreated {
		t.Fatalf("seed create: expected 201, got %d", recorder.Code)
	}
	conflict := do(t, mux, http.MethodPost, "/api/links", `{"url":"https://example.com","alias":"golang"}`, cookie)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", conflict.Code, conflict.Body.String())
	}
}

func TestDelete(t *testing.T) {
	mux, _ := newTestHandler(t)
	cookie := login(t, mux)

	do(t, mux, http.MethodPost, "/api/links", `{"url":"https://go.dev","alias":"golang"}`, cookie)

	if code := do(t, mux, http.MethodDelete, "/api/links/golang", "", cookie).Code; code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", code)
	}
	if code := do(t, mux, http.MethodDelete, "/api/links/golang", "", cookie).Code; code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", code)
	}
	if code := do(t, mux, http.MethodGet, "/golang", "", nil).Code; code != http.StatusNotFound {
		t.Fatalf("expected redirect 404, got %d", code)
	}
}

func TestUnknownCodeReturns404(t *testing.T) {
	mux, _ := newTestHandler(t)

	if code := do(t, mux, http.MethodGet, "/does-not-exist", "", nil).Code; code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", code)
	}
}
