package main

import (
	"context"
	"fmt"
	"os"

	"git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/cli"
	"git.mavoxium.org/Mavotronik/Arona-AI/internal/config"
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
	fmt.Fprintln(os.Stdout, buildinfo.Context())
	logger, err := applog.Open(cfg.LogDir, cfg.Debug)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer logger.Close()
	logger.Info(buildinfo.Context())
	client := hermes.New(cfg.HermesURL, cfg.APIKey)
	err = cli.Run(context.Background(), cfg, client, cli.Options{
		NewSession: flags.NewSession,
		In:         os.Stdin,
		Out:        os.Stdout,
		Err:        os.Stderr,
		Log:        logger,
	})
	if err != nil {
		logger.Error(err.Error())
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
