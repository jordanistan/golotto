package main

import (
	"os"
	"strings"
)

const modulePath = "github.com/jordanistan/golotto"

// runCommand is how to start golotto again the way it was started this time,
// for the "check them after the drawing" hint. arg0 is os.Args[0]; inSource is
// whether the current folder holds golotto's source.
func runCommand(arg0 string, inSource bool) string {
	if strings.Contains(arg0, "go-build") { // started with go run
		if inSource {
			return "go run ."
		}
		return "go run " + modulePath + "@latest"
	}
	return arg0
}

// thisCommand is runCommand for the running program.
func thisCommand() string {
	b, err := os.ReadFile("go.mod")
	return runCommand(os.Args[0], err == nil && strings.Contains(string(b), "module "+modulePath))
}
