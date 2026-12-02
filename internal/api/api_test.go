package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer(t *testing.T, rps float64) (*Server, *http.ServeMux) {
	t.Helper()
	db, e := Open("file::memory:?cache=shared")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return New(db, slog.New(slog.NewTextHandler(io.Discard, nil)), rps, 2), nil
}
func call(s *Server, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestTaskCRUD(t *testing.T) {
	s, _ := testServer(t, 0)
	w := call(s, "POST", "/api/v1/tasks", `{"title":"Learn Go","priority":"high"}`)
	if w.Code != 201 || w.Header().Get("Location") == "" {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var got struct {
		Data Task `json:"data"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &got); e != nil {
		t.Fatal(e)
	}
	id := got.Data.ID
	if w = call(s, "PATCH", "/api/v1/tasks/"+itoa(id), `{"status":"completed"}`); w.Code != 200 {
		t.Fatalf("patch: %d %s", w.Code, w.Body)
	}
	if w = call(s, "GET", "/api/v1/tasks?status=completed", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "total_pages") {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	if w = call(s, "DELETE", "/api/v1/tasks/"+itoa(id), ""); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
}
func TestBadRequests(t *testing.T) {
	s, _ := testServer(t, 0)
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{{"POST", "/api/v1/tasks", `{"title":"  "}`, 422}, {"POST", "/api/v1/tasks", `{"title":"x","oops":1}`, 400}, {"GET", "/api/v1/tasks/no", "", 400}, {"POST", "/api/v1/tasks", `{"title":"x"} {}`, 400}, {"POST", "/api/v1/tasks", `{"title":"x"}`, 415}} {
		w := call(s, tc.method, tc.path, tc.body)
		if tc.body == `{"title":"x"}` {
			w = httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.RemoteAddr = "127.0.0.1:1"
			r.Header.Set("Content-Type", "text/plain")
			s.ServeHTTP(w, r)
		}
		if w.Code != tc.code {
			t.Errorf("%s %s: got %d want %d body=%s", tc.method, tc.path, w.Code, tc.code, w.Body)
		}
	}
}
func TestRateLimitBounded(t *testing.T) {
	s, _ := testServer(t, 100)
	for i := 0; i < 3; i++ {
		w := call(s, "GET", "/health", "")
		if i < 2 && w.Code != 200 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
		if i == 2 && w.Code != 429 {
			t.Fatalf("expected 429, got %d", w.Code)
		}
	}
	if len(s.clients) > 4096 {
		t.Fatal("client map grew without bound")
	}
}
func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
