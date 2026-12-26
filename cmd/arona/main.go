package main

import (
	"context"
	"fmt"
	"os"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/avatar"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/cli"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/config"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/gui"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/hermes"
	applog "git.mavoxium.org/Mavotronik/Arona-AI/internal/log"
)

func main() {
	flags, err := config.ParseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		os.Exit(2)
	}
	cfg, err := config.Load(flags)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := config.AvatarPaths(cfg, flags.GUI); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stdout, buildinfo.Context())
	logger, err := applog.Open(cfg.LogDir, cfg.Debug)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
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
			os.Exit(1)
		}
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
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}