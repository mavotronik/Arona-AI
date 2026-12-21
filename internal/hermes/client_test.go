package hermes

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatSendsInstructionsWithoutModel(t *testing.T) {
	var got map[string]json.RawMessage
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path != "/api/sessions/s-1/chat/stream" {
			t.Errorf("path %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, ""+
			": keepalive\n\n"+
			"event: tool.started\ndata: {\"tool_name\":\"terminal\",\"preview\":\"ls\"}\n\n"+
			"event: tool.completed\ndata: {\"tool_name\":\"terminal\",\"preview\":\"main.go\"}\n\n"+
			"event: assistant.delta\ndata: {\"delta\":\"готово\"}\n\n"+
			"event: assistant.completed\ndata: {\"content\":\"готово\"}\n\n"+
			"event: run.completed\ndata: {\"completed\":true}\n\n"+
			"event: done\ndata: {}\n\n")
	}))
	defer srv.Close()

	var tools []string
	var text strings.Builder
	err := New(srv.URL, "secret").Chat(context.Background(), "s-1", "покажи файлы", "Ты Луна.", Events{
		Delta: func(s string) { text.WriteString(s) },
		Tool:  func(phase, name, preview string) { tools = append(tools, phase+" "+name+" "+preview) },
		Assistant: func(string) {
			t.Error("full assistant text duplicated the stream")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer secret" {
		t.Fatalf("auth %q", auth)
	}
	if _, ok := got["model"]; ok {
		t.Fatal("request named a model")
	}
	var instructions, message string
	if json.Unmarshal(got["instructions"], &instructions) != nil || instructions != "Ты Луна." {
		t.Fatalf("instructions %s", got["instructions"])
	}
	if json.Unmarshal(got["message"], &message) != nil || message != "покажи файлы" {
		t.Fatalf("message %s", got["message"])
	}
	if text.String() != "готово" {
		t.Fatalf("text %q", text.String())
	}
	if strings.Join(tools, "|") != "started terminal ls|completed terminal main.go" {
		t.Fatalf("tools %v", tools)
	}
}

func TestCheckModelUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			io.WriteString(w, `{"status":"ok"}`)
		case "/health/detailed":
			io.WriteString(w, `{"status":"degraded","readiness":{"checks":{"model":{"status":"degraded"}}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	err := New(srv.URL, "secret").Check(context.Background())
	if err == nil || err.Error() != "модель недоступна" {
		t.Fatalf("%v", err)
	}
}

func TestCheckHermesDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close()
	err := New(srv.URL, "secret").Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Hermes недоступен") {
		t.Fatalf("%v", err)
	}
}

func TestChatCancelAndStop(t *testing.T) {
	started := make(chan struct{})
	var stopped string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/stop") {
			stopped = r.URL.Path
			io.WriteString(w, `{"status":"stopping"}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: run.started\ndata: {\"run_id\":\"run-1\"}\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	gotRun := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- New(srv.URL, "secret").Chat(ctx, "s-1", "долго", "Ты Арона.", Events{
			Run: func(id string) {
				select {
				case gotRun <- id:
				default:
				}
			},
		})
	}()
	<-started
	var runID string
	select {
	case runID = <-gotRun:
	case <-time.After(2 * time.Second):
		t.Fatal("run id was not delivered")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled chat returned nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled chat did not return")
	}
	if runID != "run-1" {
		t.Fatalf("run id %q", runID)
	}
	if err := New(srv.URL, "secret").Stop(context.Background(), runID); err != nil {
		t.Fatal(err)
	}
	if stopped != "/v1/runs/run-1/stop" {
		t.Fatalf("stop path %q", stopped)
	}
}

func TestMessagesOldestOrder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("order") != "oldest" {
			t.Errorf("order %q", r.URL.Query().Get("order"))
		}
		io.WriteString(w, `{"data":[{"role":"user","content":"привет"},{"role":"tool","tool_name":"terminal","content":"main.go"}]}`)
	}))
	defer srv.Close()
	msgs, err := New(srv.URL, "k").Messages(context.Background(), "keep")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Content != "привет" || msgs[1].ToolName != "terminal" {
		t.Fatalf("%+v", msgs)
	}
}
