package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 610*time.Second)
	defer cancel()
	arguments := []string{
		"run", "-buildvcs=false",
		"./compiler/internal/semantics/remoteclosure/cmd/p74-go-interpreter",
	}
	arguments = append(arguments, os.Args[1:]...)
	command := exec.CommandContext(ctx, "go", arguments...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
