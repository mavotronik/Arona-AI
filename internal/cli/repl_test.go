package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/config"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/hermes"
	applog "git.mavoxium.org/Mavotronik/Arona-AI/internal/log"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/session"
)

type fake struct {
	mu      sync.Mutex
	next    int
	block   bool
	missing string
	history map[string]string
	chats   []string
	reads   []string
	created []string
}

func (f *fake) serve(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" && r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/health":
			io.WriteString(w, `{"status":"ok"}`)
		case r.URL.Path == "/health/detailed":
			io.WriteString(w, `{"status":"ok","readiness":{"checks":{"model":{"status":"ok"}}}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions":
			f.mu.Lock()
			f.next++
			id := "s-" + strconv.Itoa(f.next)
			f.created = append(f.created, id)
			f.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]any{"session": map[string]string{"id": id}})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/messages"):
			id := sessionID(r.URL.Path)
			f.mu.Lock()
			f.reads = append(f.reads, id)
			body := f.history[id]
			f.mu.Unlock()
			if body == "" {
				body = `{"data":[]}`
			}
			io.WriteString(w, body)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/stream"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/sessions/"), "/chat/stream")
			if id == f.missing {
				http.NotFound(w, r)
				return
			}
			var body struct {
				Message      string `json:"message"`
				Instructions string `json:"instructions"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			f.mu.Lock()
			f.chats = append(f.chats, id+" "+body.Message+" "+body.Instructions)
			block := f.block
			f.mu.Unlock()
			if block {
				<-r.Context().Done()
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, ""+
				"event: tool.started\ndata: {\"tool_name\":\"terminal\",\"preview\":\"ls\"}\n\n"+
				"event: tool.completed\ndata: {\"tool_name\":\"terminal\",\"preview\":\"main.go\"}\n\n"+
				"event: assistant.completed\ndata: {\"content\":\"готово\"}\n\n"+
				"event: run.completed\ndata: {\"completed\":true}\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestREPLShowsToolAndKeepsSessionsApart(t *testing.T) {
	f := &fake{}
	srv := f.serve(t)
	defer srv.Close()
	cfg := testConfig(t, srv.URL)
	var out, errOut bytes.Buffer
	err := Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("покажи файлы\n/new\nещё\n/quit\n"),
		Out: &out,
		Err: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr %s", errOut.String())
	}
	text := out.String()
	if !strings.Contains(text, "[tool] started terminal: ls") || !strings.Contains(text, "[tool] completed terminal: main.go") {
		t.Fatalf("tool result missing:\n%s", text)
	}
	if !strings.Contains(text, "Луна: готово") {
		t.Fatalf("reply missing:\n%s", text)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.chats) != 2 {
		t.Fatalf("chats %+v", f.chats)
	}
	stamp := "Клиент собран " + buildinfo.Date + " из коммита " + buildinfo.Commit + "."
	if !strings.HasPrefix(f.chats[0], "s-1 покажи файлы ") || !strings.Contains(f.chats[0], "Ты Луна.") || !strings.Contains(f.chats[0], stamp) {
		t.Fatalf("first turn %q", f.chats[0])
	}
	if !strings.Contains(f.chats[1], stamp) {
		t.Fatalf("build stamp missing from next turn %q", f.chats[1])
	}
	if !strings.HasPrefix(f.chats[1], "s-2 ещё ") {
		t.Fatalf("second turn %q", f.chats[1])
	}
	state, err := session.Load(cfg.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	if state.SessionID != "s-2" {
		t.Fatalf("stored %q", state.SessionID)
	}
	raw, err := readState(cfg.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "s-1") {
		t.Fatalf("old session mixed in: %s", raw)
	}
}

func TestREPLResumesSession(t *testing.T) {
	f := &fake{history: map[string]string{
		"keep": `{"data":[{"role":"user","content":"привет"},{"role":"assistant","content":"здесь"}]}`,
	}}
	srv := f.serve(t)
	defer srv.Close()
	cfg := testConfig(t, srv.URL)
	if err := session.Save(cfg.StateFile, session.State{SessionID: "keep"}); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	err := Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("/quit\n"),
		Out: &out,
		Err: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "Сессия keep") || !strings.Contains(text, "Вы: привет") || !strings.Contains(text, "Луна: здесь") {
		t.Fatalf("history missing:\n%s", text)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.created) != 0 || len(f.chats) != 0 {
		t.Fatalf("resumed session was rewritten: created %v chats %v", f.created, f.chats)
	}
}

func TestNewFlagDoesNotContinueOldSession(t *testing.T) {
	f := &fake{history: map[string]string{
		"old": `{"data":[{"role":"assistant","content":"старое"}]}`,
	}}
	srv := f.serve(t)
	defer srv.Close()
	cfg := testConfig(t, srv.URL)
	if err := session.Save(cfg.StateFile, session.State{SessionID: "old"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		NewSession: true,
		In:         strings.NewReader("/quit\n"),
		Out:        &out,
		Err:        &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "старое") {
		t.Fatalf("old transcript mixed in:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Новая сессия s-1") {
		t.Fatalf("output:\n%s", out.String())
	}
	state, err := session.Load(cfg.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	if state.SessionID != "s-1" {
		t.Fatalf("stored %q", state.SessionID)
	}
}

func TestREPLStaysAliveWhenHermesIsDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	cfg := testConfig(t, url)
	var out, errOut bytes.Buffer
	err := Run(context.Background(), cfg, hermes.New(url, "secret"), Options{
		In:  strings.NewReader("/quit\n"),
		Out: &out,
		Err: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "Hermes недоступен") {
		t.Fatalf("stderr %s", errOut.String())
	}
}

func TestREPLReportsModelAndTurnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			io.WriteString(w, `{"status":"ok"}`)
			return
		}
		io.WriteString(w, `{"status":"degraded","readiness":{"checks":{"model":{"status":"degraded"}}}}`)
	}))
	defer srv.Close()
	cfg := testConfig(t, srv.URL)
	var errOut bytes.Buffer
	err := Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("/quit\n"),
		Out: &errOut,
		Err: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "модель недоступна") {
		t.Fatalf("stderr %s", errOut.String())
	}
}

func TestTurnTimeoutStaysInREPL(t *testing.T) {
	f := &fake{block: true}
	srv := f.serve(t)
	defer srv.Close()
	cfg := testConfig(t, srv.URL)
	cfg.Timeout = 200 * time.Millisecond
	var errOut bytes.Buffer
	err := Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("долго\n/quit\n"),
		Out: &bytes.Buffer{},
		Err: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "ход превысил") {
		t.Fatalf("stderr %s", errOut.String())
	}
}

func TestMissingSessionStartsAnother(t *testing.T) {
	f := &fake{missing: "gone"}
	srv := f.serve(t)
	defer srv.Close()
	cfg := testConfig(t, srv.URL)
	if err := session.Save(cfg.StateFile, session.State{SessionID: "gone"}); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	err := Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("заново\n/quit\n"),
		Out: &out,
		Err: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "Сессия не найдена") {
		t.Fatalf("stderr %s", errOut.String())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.chats) != 1 || !strings.HasPrefix(f.chats[0], "s-1 заново ") {
		t.Fatalf("chats %+v", f.chats)
	}
}

func TestLogsPrintsToday(t *testing.T) {
	f := &fake{}
	srv := f.serve(t)
	defer srv.Close()
	cfg := testConfig(t, srv.URL)
	logger, err := applog.Open(cfg.LogDir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()
	var out bytes.Buffer
	err = Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("/logs\n/quit\n"),
		Out: &out,
		Err: &bytes.Buffer{},
		Log: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "INFO") || !strings.Contains(text, "\033[32m") {
		t.Fatalf("logs output:\n%s", text)
	}
	day := time.Now().Format("2006-01-02")
	if err := os.WriteFile(filepath.Join(cfg.LogDir, "dialog-"+day+".log"), []byte("Вы: привет\nЛуна: здесь\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err = Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("/logs\n/quit\n"),
		Out: &out,
		Err: &bytes.Buffer{},
		Log: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Вы: привет") || !strings.Contains(out.String(), "Луна: здесь") {
		t.Fatalf("dialog log missing from /logs:\n%s", out.String())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.chats) != 0 {
		t.Fatalf("/logs started a turn: %v", f.chats)
	}
}

func TestDialogFileOnlyInDebug(t *testing.T) {
	f := &fake{}
	srv := f.serve(t)
	defer srv.Close()

	cfg := testConfig(t, srv.URL)
	logger, err := applog.Open(cfg.LogDir, false)
	if err != nil {
		t.Fatal(err)
	}
	err = Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("покажи файлы\n/quit\n"),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
		Log: logger,
	})
	logger.Close()
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().Format("2006-01-02")
	if _, err := os.Stat(filepath.Join(cfg.LogDir, "dialog-"+day+".log")); !os.IsNotExist(err) {
		t.Fatal("dialog file created outside debug mode")
	}

	cfg.Debug = true
	logger, err = applog.Open(cfg.LogDir, true)
	if err != nil {
		t.Fatal(err)
	}
	err = Run(context.Background(), cfg, hermes.New(srv.URL, "secret"), Options{
		In:  strings.NewReader("покажи файлы\n/quit\n"),
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
		Log: logger,
	})
	logger.Close()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(cfg.LogDir, "dialog-"+day+".log"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "Вы: покажи файлы") || !strings.Contains(text, "Луна: готово") || !strings.Contains(text, "[tool] completed terminal: main.go") {
		t.Fatalf("dialog %q", text)
	}
	system, err := os.ReadFile(filepath.Join(cfg.LogDir, day+".log"))
	if err != nil {
		t.Fatal(err)
	}
	logged := string(system)
	if !strings.Contains(logged, "Вы: покажи файлы") || !strings.Contains(logged, "Луна: готово") {
		t.Fatalf("system log missing a side of the dialog: %q", logged)
	}
}

func testConfig(t *testing.T, url string) config.Config {
	t.Helper()
	dir := t.TempDir()
	return config.Config{
		Name:         "Луна",
		SystemPrompt: "Ты {name}.",
		Timeout:      time.Minute,
		StateFile:    filepath.Join(dir, "session.json"),
		LogDir:       filepath.Join(dir, "logs"),
		HermesURL:    url,
		APIKey:       "secret",
	}
}

func sessionID(path string) string {
	path = strings.TrimPrefix(path, "/api/sessions/")
	path = strings.TrimSuffix(path, "/messages")
	return path
}

func readState(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
