package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/avatar"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/config"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/hermes"
	applog "git.mavoxium.org/Mavotronik/Arona-AI/internal/log"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/session"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/turn"
)

// Options controls one REPL run.
type Options struct {
	NewSession bool
	In         io.Reader
	Out        io.Writer
	Err        io.Writer
	Log        *applog.Logger
	Avatar     *avatar.Hub
}

// Run is the text dialog. Hermes or model failures are printed and the prompt returns.
func Run(ctx context.Context, cfg config.Config, client *hermes.Client, opt Options) error {
	if opt.In == nil {
		opt.In = os.Stdin
	}
	if opt.Out == nil {
		opt.Out = os.Stdout
	}
	if opt.Err == nil {
		opt.Err = os.Stderr
	}
	if file, ok := opt.In.(*os.File); ok {
		EnsureCooked(file)
	}

	state, err := session.Load(cfg.StateFile)
	if err != nil {
		return err
	}

	checkCtx, cancel := context.WithTimeout(ctx, probeTimeout(cfg.Timeout))
	checkErr := client.Check(checkCtx)
	cancel()
	if checkErr != nil {
		fmt.Fprintln(opt.Err, checkErr)
		opt.Log.Warning(checkErr.Error())
	} else {
		opt.Log.Info("Hermes доступен")
		if err := openSession(ctx, cfg, client, opt, &state); err != nil {
			fmt.Fprintln(opt.Err, err)
			opt.Log.Error(err.Error())
		}
	}

	in := newLineReader(opt.In, opt.Out)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		text, err := in.Read()
		if errors.Is(err, io.EOF) {
			fmt.Fprintln(opt.Out)
			return nil
		}
		if err != nil {
			return err
		}
		line := strings.TrimSpace(text)
		switch line {
		case "":
			continue
		case "/quit", "/exit":
			return nil
		case "/new":
			if err := startNew(ctx, cfg, client, opt, &state); err != nil {
				fmt.Fprintln(opt.Err, err)
				opt.Log.Error(err.Error())
			}
		case "/logs":
			showLogs(opt)
		default:
			if err := runTurn(ctx, cfg, client, opt, &state, line); err != nil {
				fmt.Fprintln(opt.Err, err)
				logTurnError(opt.Log, err)
			}
		}
	}
}

func openSession(ctx context.Context, cfg config.Config, client *hermes.Client, opt Options, state *session.State) error {
	if opt.NewSession {
		return startNew(ctx, cfg, client, opt, state)
	}
	if state.SessionID == "" {
		return nil
	}
	msgs, err := loadMessages(ctx, cfg, client, state.SessionID)
	if errors.Is(err, hermes.ErrNotFound) {
		fmt.Fprintln(opt.Err, "Сессия не найдена.")
		opt.Log.Warning("Сессия не найдена.")
		state.SessionID = ""
		return session.Save(cfg.StateFile, *state)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(opt.Out, "Сессия %s\n", state.SessionID)
	opt.Log.Info("Сессия " + state.SessionID)
	printHistory(opt.Out, cfg.Name, msgs)
	return nil
}

func startNew(ctx context.Context, cfg config.Config, client *hermes.Client, opt Options, state *session.State) error {
	reqCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	id, err := client.CreateSession(reqCtx, "")
	if err != nil {
		return err
	}
	state.SessionID = id
	if err := session.Save(cfg.StateFile, *state); err != nil {
		return err
	}
	fmt.Fprintf(opt.Out, "Новая сессия %s\n", id)
	opt.Log.Info("Новая сессия " + id)
	return nil
}

func runTurn(ctx context.Context, cfg config.Config, client *hermes.Client, opt Options, state *session.State, text string) error {
	if state.SessionID == "" {
		if err := startNew(ctx, cfg, client, opt, state); err != nil {
			return err
		}
	}
	opt.Log.Info("Вы: " + text)
	opt.Log.Dialog("Вы: " + text)
	err := chat(ctx, cfg, client, opt, state.SessionID, text)
	if !errors.Is(err, hermes.ErrNotFound) {
		return err
	}
	fmt.Fprintln(opt.Err, "Сессия не найдена.")
	opt.Log.Warning("Сессия не найдена.")
	state.SessionID = ""
	if err := session.Save(cfg.StateFile, *state); err != nil {
		return err
	}
	if err := startNew(ctx, cfg, client, opt, state); err != nil {
		return err
	}
	return chat(ctx, cfg, client, opt, state.SessionID, text)
}

func showLogs(opt Options) {
	if opt.Log == nil {
		fmt.Fprintln(opt.Out, "Лога за сегодня нет.")
		return
	}
	raw, err := os.ReadFile(opt.Log.TodayPath())
	if err != nil {
		fmt.Fprintln(opt.Out, "Лога за сегодня нет.")
		return
	}
	opt.Out.Write(raw)
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		fmt.Fprintln(opt.Out)
	}
	today := opt.Log.TodayPath()
	dialog := filepath.Join(filepath.Dir(today), "dialog-"+strings.TrimSuffix(filepath.Base(today), ".log")+".log")
	extra, err := os.ReadFile(dialog)
	if err != nil {
		return
	}
	opt.Out.Write(extra)
	if len(extra) > 0 && extra[len(extra)-1] != '\n' {
		fmt.Fprintln(opt.Out)
	}
}

func logTurnError(logger *applog.Logger, err error) {
	if errors.Is(err, errInterrupted) || strings.Contains(err.Error(), "ход превысил") {
		logger.Warning(err.Error())
		return
	}
	logger.Error(err.Error())
}

func instructions(cfg config.Config) string {
	return config.Instructions(cfg.SystemPrompt, cfg.Name) + "\n" + buildinfo.Context()
}

func chat(ctx context.Context, cfg config.Config, client *hermes.Client, opt Options, sessionID, text string) error {
	reqCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	var runMu sync.Mutex
	runID := ""
	stopWatch := watchInterrupt(cancel, func() {
		runMu.Lock()
		id := runID
		runMu.Unlock()
		if id == "" {
			return
		}
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = client.Stop(stopCtx, id)
		stopCancel()
	})
	defer stopWatch()

	if opt.Avatar != nil {
		opt.Avatar.ClearReply()
		opt.Avatar.Set(turn.Thinking)
	}
	var turnErr error
	defer func() {
		if opt.Avatar == nil {
			return
		}
		if turnErr != nil && !errors.Is(turnErr, errInterrupted) {
			opt.Avatar.Set(turn.Error)
			time.Sleep(400 * time.Millisecond)
		}
		opt.Avatar.Set(turn.Idle)
	}()

	view := &printer{out: opt.Out, name: cfg.Name, log: opt.Log, avatar: opt.Avatar}
	err := client.Chat(reqCtx, sessionID, text, instructions(cfg), hermes.Events{
		Delta:     view.delta,
		Assistant: view.assistant,
		End:       view.finish,
		Tool:      view.tool,
		Run: func(id string) {
			runMu.Lock()
			runID = id
			runMu.Unlock()
		},
		Problem: func(text string) {
			view.breakLine()
			fmt.Fprintln(opt.Err, text)
			opt.Log.Error(text)
		},
	})
	view.breakLine()
	if reqCtx.Err() == context.Canceled && ctx.Err() == nil {
		turnErr = errInterrupted
		return errInterrupted
	}
	if errors.Is(err, context.DeadlineExceeded) {
		turnErr = err
		return fmt.Errorf("ход превысил %s", cfg.Timeout)
	}
	turnErr = err
	return err
}

var errInterrupted = errors.New("ход прерван")

func watchInterrupt(cancel context.CancelFunc, stop func()) func() {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	done := make(chan struct{})
	go func() {
		select {
		case <-sig:
			cancel()
			stop()
		case <-done:
		}
	}()
	return func() {
		signal.Stop(sig)
		close(done)
	}
}

func loadMessages(ctx context.Context, cfg config.Config, client *hermes.Client, id string) ([]hermes.Message, error) {
	reqCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	return client.Messages(reqCtx, id)
}

func printHistory(out io.Writer, name string, msgs []hermes.Message) {
	for _, msg := range msgs {
		text := strings.TrimRight(msg.Content, "\n")
		switch msg.Role {
		case "user":
			if text != "" {
				fmt.Fprintf(out, "Вы: %s\n", text)
			}
		case "assistant":
			if text != "" {
				fmt.Fprintf(out, "%s: %s\n", name, text)
			}
		case "tool":
			label := msg.ToolName
			if label == "" {
				label = "tool"
			}
			fmt.Fprintf(out, "[tool] %s: %s\n", label, clip(text, 2000))
		}
	}
}

type printer struct {
	out      io.Writer
	name     string
	mid      bool
	speaking bool
	answer   strings.Builder
	log      *applog.Logger
	avatar   *avatar.Hub
}

func (p *printer) delta(s string) {
	if p.avatar != nil && !p.speaking {
		p.avatar.Set(turn.Speaking)
		p.speaking = true
	}
	if !p.mid {
		fmt.Fprintf(p.out, "%s: ", p.name)
		p.mid = true
	}
	p.answer.WriteString(s)
	fmt.Fprint(p.out, s)
	if p.avatar != nil {
		p.avatar.AppendReply(s)
	}
}

func (p *printer) assistant(s string) {
	p.breakLine()
	text := strings.TrimRight(s, "\n")
	fmt.Fprintf(p.out, "%s: %s\n", p.name, text)
	p.log.Info(p.name + ": " + text)
	p.log.Dialog(p.name + ": " + text)
	if p.avatar != nil {
		if p.avatar.Reply() == "" {
			p.avatar.SetReply(text)
		} else {
			p.avatar.AppendReply("\n" + text)
		}
	}
}

func (p *printer) tool(phase, name, preview string) {
	p.breakLine()
	if name == "" {
		name = "tool"
	}
	line := "[tool] " + phase + " " + name
	if preview != "" {
		line += ": " + clip(preview, 2000)
	}
	fmt.Fprintln(p.out, line)
	p.log.Debug(line)
	p.log.Dialog(line)
}

func (p *printer) finish() {
	p.breakLine()
}

func (p *printer) breakLine() {
	if p.mid {
		fmt.Fprintln(p.out)
		if p.answer.Len() > 0 {
			reply := p.name + ": " + p.answer.String()
			p.log.Info(reply)
			p.log.Dialog(reply)
			p.answer.Reset()
		}
		p.mid = false
	}
}

func probeTimeout(d time.Duration) time.Duration {
	if d < 5*time.Second {
		return d
	}
	return 5 * time.Second
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
