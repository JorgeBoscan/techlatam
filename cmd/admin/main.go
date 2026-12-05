// Command admin is the maintainer CLI: it loads settings and curated data
// files into the database and lists skipped jobs (docs/ARCHITECTURE.md §19
// Public code, private data; §16 roles and admin audit). Each command lives in
// its own file and is registered in commands.
package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
)

// Exit codes shared by every command. 64 is a usage error (sysexits EX_USAGE).
const (
	exitOK         = 0
	exitFailed     = 1
	exitInvalid    = 2
	exitUsageError = 64
)

// commands is every subcommand by name; a new command is one line here plus its own file.
var commands = map[string]command{
	"load-data": loadData,
}

// stdout and stderr are variables so that tests can capture them.
var (
	stdout io.Writer = os.Stdout
	stderr io.Writer = os.Stderr
)

// command runs one subcommand with the arguments after its name and returns the exit code.
type command func(ctx context.Context, args []string) int

// say writes a line of output; a failed write to a terminal has nowhere to be reported.
func say(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format+"\n", a...) }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

// run dispatches on args[0]; an unknown or missing command prints the usage and returns 64.
func run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return usage("")
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return usage(args[0])
	}
	return cmd(ctx, args[1:])
}

func usage(unknown string) int {
	if unknown != "" {
		say(stderr, "admin: unknown command %q", unknown)
	}
	say(stderr, "usage: admin <command> [arguments]\ncommands: %s",
		strings.Join(slices.Sorted(maps.Keys(commands)), ", "))
	return exitUsageError
}
