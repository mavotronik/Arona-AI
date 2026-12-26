package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/avatar"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/cli"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/config"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/gui"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/hermes"
	applog "git.mavoxium.org/Mavotronik/Arona-AI/internal/log"
	"golang.org/x/sys/unix"
)

func main() {
	os.Exit(run())
}

func run() int {
	flags, err := config.ParseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		return 2
	}
	cfg, err := config.Load(flags)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := config.AvatarPaths(cfg, flags.GUI); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cli.EnsureCooked(os.Stdin)
	cli.EnsureCooked(os.Stdout)
	fmt.Fprintln(os.Stdout, buildinfo.Context())
	logger, err := applog.Open(cfg.LogDir, cfg.Debug)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer logger.Close()
	logger.Info(buildinfo.Context())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client := hermes.New(cfg.HermesURL, cfg.APIKey)
	opt := cli.Options{
		NewSession: flags.NewSession,
		In:         os.Stdin,
		Out:        os.Stdout,
		Err:        os.Stderr,
		Log:        logger,
	}

	if flags.GUI {
		if !gui.Available() {
			fmt.Fprintf(os.Stderr, "%v\n", gui.ErrUnavailable)
			return 1
		}
		defer cli.EnsureCooked(os.Stdin)
		defer cli.EnsureCooked(os.Stdout)
		termErr, restoreErr, err := detachGUIStderr(cfg.LogDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer restoreErr()
		opt.Err = termErr
		hub := avatar.NewHub(avatar.Paths{
			Idle:     cfg.Avatar.Idle,
			Thinking: cfg.Avatar.Thinking,
			Speaking: cfg.Avatar.Speaking,
			Error:    cfg.Avatar.Error,
		})
		opt.Avatar = hub
		cliDone := make(chan error, 1)
		go func() {
			cliDone <- cli.Run(ctx, cfg, client, opt)
			gui.Quit()
		}()
		guiErr := gui.Run(ctx, hub, cfg.Name)
		cancel()
		select {
		case err = <-cliDone:
		default:
		}
		if err == nil {
			err = guiErr
		}
	} else {
		err = cli.Run(ctx, cfg, client, opt)
	}
	if err != nil {
		logger.Error(err.Error())
		fmt.Fprintln(opt.Err, err)
		return 1
	}
	return 0
}

func detachGUIStderr(logDir string) (*os.File, func(), error) {
	orig, err := unix.Dup(unix.Stderr)
	if err != nil {
		return nil, nil, fmt.Errorf("stderr: %w", err)
	}
	termErr := os.NewFile(uintptr(orig), "stderr")
	path := filepath.Join(logDir, "gui-stderr.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		termErr.Close()
		return nil, nil, fmt.Errorf("gui stderr: %w", err)
	}
	if err := unix.Dup2(int(file.Fd()), unix.Stderr); err != nil {
		file.Close()
		termErr.Close()
		return nil, nil, fmt.Errorf("gui stderr: %w", err)
	}
	os.Stderr = file
	return termErr, func() {
		_ = unix.Dup2(orig, unix.Stderr)
		os.Stderr = termErr
		_ = file.Close()
	}, nil
}