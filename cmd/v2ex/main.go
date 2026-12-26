package main

import (
	"os"
	"time"

	"github.com/devcxl/v2ex-cli/internal/cli"
)

var version = "0.1.0"

func main() {
	dir, err := os.Getwd()
	if err != nil {
		dir = ""
	}
	app := &cli.App{
		Version:     version,
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		StdinIsTTY:  isTerminal(os.Stdin),
		StdoutIsTTY: isTerminal(os.Stdout),
		Getenv:      os.Getenv,
		Dir:         dir,
		Location:    time.Local,
	}
	os.Exit(app.Run(os.Args[1:]))
}
