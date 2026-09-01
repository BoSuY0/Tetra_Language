package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	arguments := []string{
		"run",
		"-buildvcs=false",
		"./compiler/cmd/generate-runtime-object-trust-manifest-internal",
	}
	arguments = append(arguments, os.Args[1:]...)
	command := exec.Command("go", arguments...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
