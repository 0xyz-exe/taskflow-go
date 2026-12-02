package api

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/001_create_tasks.sql
var migrations embed.FS

type Task struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
	DueDate     *time.Time `json:"due_date"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at"`
}
type Server struct {
	db      *sql.DB
	mux     *http.ServeMux
	log     *slog.Logger
	rps     float64
	burst   float64
	mu      sync.Mutex
	clients map[string]bucket
}
type bucket struct {
	tokens float64
	at     time.Time
}

func New(db *sql.DB, log *slog.Logger, rps, burst float64) *Server {
	s := &Server{db: db, log: log, rps: rps, burst: burst, clients: map[string]bucket{}, mux: http.NewServeMux()}
	s.routes()
	return s
}
func Open(path string) (*sql.DB, error) {
	if path == "" {
		path = "./data/taskflow.db"
	}
	if path != "file::memory:?cache=shared" && !strings.HasPrefix(path, "file:") {
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return nil, e
		}
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	db, e := sql.Open("sqlite", path+sep+"_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	b, e := fs.ReadFile(migrations, "migrations/001_create_tasks.sql")
	if e == nil {
		_, e = db.Exec(string(b))
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}
func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, map[string]any{"success": true, "data": map[string]string{"status": "ok"}})
	})
	s.mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, c := context.WithTimeout(r.Context(), 2*time.Second)
		defer c()
		if e := s.db.PingContext(ctx); e != nil {
			fail(w, 503, "NOT_READY", "database unavailable", nil)
			return
		}
		write(w, 200, map[string]any{"success": true, "data": map[string]string{"status": "ready"}})
	})
	s.mux.HandleFunc("GET /api/v1/tasks", s.list)
	s.mux.HandleFunc("POST /api/v1/tasks", s.create)
	s.mux.HandleFunc("GET /api/v1/tasks/{id}", s.get)
	s.mux.HandleFunc("PUT /api/v1/tasks/{id}", s.replace)
	s.mux.HandleFunc("PATCH /api/v1/tasks/{id}", s.patch)
	s.mux.HandleFunc("DELETE /api/v1/tasks/{id}", s.delete)
	s.mux.HandleFunc("GET /", s.home)
	s.mux.HandleFunc("GET /styles.css", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "web/styles.css") })
	s.mux.HandleFunc("GET /app.js", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "web/app.js") })
	s.mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "docs/openapi.yaml") })
	s.mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>TaskFlow API docs</title><h1>TaskFlow API</h1><p>OpenAPI 3.1 specification: <a href="/openapi.yaml">/openapi.yaml</a></p><p>Use Swagger Editor or import the specification in any OpenAPI viewer.</p>`)
	})
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'")
	start := time.Now()
	defer func() {
		if v := recover(); v != nil {
			s.log.Error("request panic", "error", v)
			fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		}
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start))
	}()
	if s.rps > 0 && !s.allow(clientIP(r)) {
		fail(w, 429, "RATE_LIMITED", "too many requests", nil)
		return
	}
	s.mux.ServeHTTP(w, r)
}
func clientIP(r *http.Request) string {
	h, _, e := net.SplitHostPort(r.RemoteAddr)
	if e == nil {
		return h
	}
	return r.RemoteAddr
}
func (s *Server) allow(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	b, ok := s.clients[ip]
	if !ok {
		if len(s.clients) >= 4096 {
			var oldest string
			var t time.Time
			for k, v := range s.clients {
				if oldest == "" || v.at.Before(t) {
					oldest = k
					t = v.at
				}
			}
			delete(s.clients, oldest)
		}
		b = bucket{s.burst, now}
	} else {
		b.tokens += now.Sub(b.at).Seconds() * s.rps
		if b.tokens > s.burst {
			b.tokens = s.burst
		}
	}
	b.at = now
	if b.tokens < 1 {
		s.clients[ip] = b
		return false
	}
	b.tokens--
	s.clients[ip] = b
	return true
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, code, msg string, details any) {
	write(w, status, map[string]any{"success": false, "error": map[string]any{"code": code, "message": msg, "details": details}})
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json", nil)
		return false
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(dst); e != nil {
		var me *http.MaxBytesError
		if errors.As(e, &me) {
			fail(w, 413, "PAYLOAD_TOO_LARGE", "request body too large", nil)
		} else {
			fail(w, 400, "INVALID_JSON", "invalid JSON request", nil)
		}
		return false
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		fail(w, 400, "INVALID_JSON", "trailing JSON content", nil)
		return false
	}
	return true
}
func validate(t *Task) map[string]string {
	d := map[string]string{}
	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" {
		d["title"] = "Title is required"
	}
	if len([]rune(t.Title)) > 150 {
		d["title"] = "Title must be at most 150 characters"
	}
	if len([]rune(t.Description)) > 2000 {
		d["description"] = "Description must be at most 2000 characters"
	}
	if t.Status == "" {
		t.Status = "pending"
	}
	if t.Status != "pending" && t.Status != "in_progress" && t.Status != "completed" {
		d["status"] = "Unsupported status"
	}
	if t.Priority == "" {
		t.Priority = "medium"
	}
	if t.Priority != "low" && t.Priority != "medium" && t.Priority != "high" {
		d["priority"] = "Unsupported priority"
	}
	return d
}
func parseID(r *http.Request) (int64, bool) {
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, e == nil && id > 0
}
func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, limit := integer(q.Get("page"), 1), integer(q.Get("limit"), 10)
	if page < 1 || limit < 1 || limit > 100 {
		fail(w, 400, "VALIDATION_ERROR", "invalid pagination", map[string]string{"page/limit": "page >= 1 and limit 1..100 required"})
		return
	}
	where := []string{"1=1"}
	args := []any{}
	if x := q.Get("status"); x != "" {
		if x != "pending" && x != "in_progress" && x != "completed" {
			fail(w, 422, "VALIDATION_ERROR", "invalid status", nil)
			return
		}
		where = append(where, "status=?")
		args = append(args, x)
	}
	if x := q.Get("priority"); x != "" {
		if x != "low" && x != "medium" && x != "high" {
			fail(w, 422, "VALIDATION_ERROR", "invalid priority", nil)
			return
		}
		where = append(where, "priority=?")
		args = append(args, x)
	}
	if x := q.Get("search"); x != "" {
		where = append(where, "(title LIKE ? ESCAPE '\\' OR description LIKE ? ESCAPE '\\')")
		pattern := "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(x) + "%"
		args = append(args, pattern, pattern)
	}
	sort := q.Get("sort_by")
	allowed := map[string]string{"created_at": "created_at", "updated_at": "updated_at", "due_date": "due_date", "title": "title", "priority": "priority", "status": "status"}
	if sort == "" {
		sort = "created_at"
	}
	col, ok := allowed[sort]
	if !ok {
		fail(w, 400, "VALIDATION_ERROR", "unsupported sort field", nil)
		return
	}
	order := strings.ToUpper(q.Get("order"))
	if order == "" {
		order = "DESC"
	}
	if order != "ASC" && order != "DESC" {
		fail(w, 400, "VALIDATION_ERROR", "order must be asc or desc", nil)
		return
	}
	clause := strings.Join(where, " AND ")
	var total int
	_ = s.db.QueryRowContext(r.Context(), "SELECT count(*) FROM tasks WHERE "+clause, args...).Scan(&total)
	args = append(args, limit, (page-1)*limit)
	rows, e := s.db.QueryContext(r.Context(), "SELECT id,title,description,status,priority,due_date,created_at,updated_at,completed_at FROM tasks WHERE "+clause+" ORDER BY "+col+" "+order+" LIMIT ? OFFSET ?", args...)
	if e != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	defer rows.Close()
	items := []Task{}
	for rows.Next() {
		t, e := scan(rows)
		if e != nil {
			fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
			return
		}
		items = append(items, t)
	}
	if rows.Err() != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	pages := (total + limit - 1) / limit
	write(w, 200, map[string]any{"success": true, "data": items, "meta": map[string]int{"page": page, "limit": limit, "total": total, "total_pages": pages}})
}
func integer(s string, d int) int {
	if s == "" {
		return d
	}
	n, e := strconv.Atoi(s)
	if e != nil {
		return -1
	}
	return n
}

type scanner interface{ Scan(...any) error }

func scan(row scanner) (Task, error) {
	var t Task
	var due, done sql.NullString
	var created, updated string
	e := row.Scan(&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &due, &created, &updated, &done)
	if e != nil {
		return t, e
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	if due.Valid {
		x, e := time.Parse(time.RFC3339Nano, due.String)
		if e != nil {
			return t, e
		}
		t.DueDate = &x
	}
	if done.Valid {
		x, e := time.Parse(time.RFC3339Nano, done.String)
		if e != nil {
			return t, e
		}
		t.CompletedAt = &x
	}
	return t, nil
}
func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		fail(w, 400, "INVALID_ID", "id must be a positive integer", nil)
		return
	}
	t, e := scan(s.db.QueryRowContext(r.Context(), "SELECT id,title,description,status,priority,due_date,created_at,updated_at,completed_at FROM tasks WHERE id=?", id))
	if e == sql.ErrNoRows {
		fail(w, 404, "NOT_FOUND", "task not found", nil)
		return
	}
	if e != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	write(w, 200, map[string]any{"success": true, "data": t})
}
func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var t Task
	if !decode(w, r, &t) {
		return
	}
	if d := validate(&t); len(d) > 0 {
		fail(w, 422, "VALIDATION_ERROR", "Request validation failed", d)
		return
	}
	now := time.Now().UTC()
	var due any
	if t.DueDate != nil {
		due = t.DueDate.UTC().Format(time.RFC3339Nano)
	}
	var done any
	if t.Status == "completed" {
		done = now.Format(time.RFC3339Nano)
	}
	res, e := s.db.ExecContext(r.Context(), "INSERT INTO tasks(title,description,status,priority,due_date,created_at,updated_at,completed_at) VALUES(?,?,?,?,?,?,?,?)", t.Title, t.Description, t.Status, t.Priority, due, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), done)
	if e != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	t.ID, _ = res.LastInsertId()
	t.CreatedAt = now
	t.UpdatedAt = now
	t.CompletedAt = nil
	if done != nil {
		x := now
		t.CompletedAt = &x
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/tasks/%d", t.ID))
	write(w, 201, map[string]any{"success": true, "data": t})
}
func (s *Server) replace(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		fail(w, 400, "INVALID_ID", "id must be a positive integer", nil)
		return
	}
	var t Task
	if !decode(w, r, &t) {
		return
	}
	if d := validate(&t); len(d) > 0 {
		fail(w, 422, "VALIDATION_ERROR", "Request validation failed", d)
		return
	}
	s.update(w, r, id, t, true)
}
func (s *Server) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		fail(w, 400, "INVALID_ID", "id must be a positive integer", nil)
		return
	}
	var p map[string]json.RawMessage
	if !decode(w, r, &p) {
		return
	}
	if len(p) == 0 {
		fail(w, 422, "VALIDATION_ERROR", "PATCH payload cannot be empty", nil)
		return
	}
	var t Task
	existing, e := scan(s.db.QueryRowContext(r.Context(), "SELECT id,title,description,status,priority,due_date,created_at,updated_at,completed_at FROM tasks WHERE id=?", id))
	if e == sql.ErrNoRows {
		fail(w, 404, "NOT_FOUND", "task not found", nil)
		return
	}
	if e != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	t = existing
	for k, v := range p {
		switch k {
		case "title":
			e = json.Unmarshal(v, &t.Title)
		case "description":
			e = json.Unmarshal(v, &t.Description)
		case "status":
			e = json.Unmarshal(v, &t.Status)
		case "priority":
			e = json.Unmarshal(v, &t.Priority)
		case "due_date":
			if string(v) == "null" {
				t.DueDate = nil
			} else {
				var x time.Time
				e = json.Unmarshal(v, &x)
				t.DueDate = &x
			}
		default:
			fail(w, 400, "INVALID_JSON", "unknown field", nil)
			return
		}
		if e != nil {
			fail(w, 400, "INVALID_JSON", "invalid field value", map[string]string{k: "invalid value"})
			return
		}
	}
	if d := validate(&t); len(d) > 0 {
		fail(w, 422, "VALIDATION_ERROR", "Request validation failed", d)
		return
	}
	s.update(w, r, id, t, false)
}
func (s *Server) update(w http.ResponseWriter, r *http.Request, id int64, t Task, replace bool) {
	old, e := scan(s.db.QueryRowContext(r.Context(), "SELECT id,title,description,status,priority,due_date,created_at,updated_at,completed_at FROM tasks WHERE id=?", id))
	if e == sql.ErrNoRows {
		fail(w, 404, "NOT_FOUND", "task not found", nil)
		return
	}
	if e != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	now := time.Now().UTC()
	t.ID = id
	t.CreatedAt = old.CreatedAt
	t.UpdatedAt = now
	t.CompletedAt = old.CompletedAt
	if t.Status == "completed" && old.Status != "completed" {
		t.CompletedAt = &now
	}
	if t.Status != "completed" {
		t.CompletedAt = nil
	}
	var due, done any
	if t.DueDate != nil {
		due = t.DueDate.UTC().Format(time.RFC3339Nano)
	}
	if t.CompletedAt != nil {
		done = t.CompletedAt.UTC().Format(time.RFC3339Nano)
	}
	_, e = s.db.ExecContext(r.Context(), "UPDATE tasks SET title=?,description=?,status=?,priority=?,due_date=?,updated_at=?,completed_at=? WHERE id=?", t.Title, t.Description, t.Status, t.Priority, due, now.Format(time.RFC3339Nano), done, id)
	if e != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	write(w, 200, map[string]any{"success": true, "data": t})
}
func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		fail(w, 400, "INVALID_ID", "id must be a positive integer", nil)
		return
	}
	res, e := s.db.ExecContext(r.Context(), "DELETE FROM tasks WHERE id=?", id)
	if e != nil {
		fail(w, 500, "INTERNAL_ERROR", "internal server error", nil)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		fail(w, 404, "NOT_FOUND", "task not found", nil)
		return
	}
	w.WriteHeader(204)
}
func (s *Server) home(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "web/index.html") }
