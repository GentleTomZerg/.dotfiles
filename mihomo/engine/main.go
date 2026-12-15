package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"mio/borrow"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the process adapter: argv -> borrow module -> files, writers, exit.
// No policy lives here; all borrow behaviour sits behind borrow.Validate and
// borrow.Plan.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 || args[0] != "borrow" {
		fmt.Fprintln(stderr, "borrow: usage: mio borrow <validate|plan> ...")
		return 1
	}
	switch args[1] {
	case "validate":
		return runValidate(args[2:], stderr)
	case "plan":
		return runPlan(args[2:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "borrow: unknown action %s\n", args[1])
		return 1
	}
}

func runValidate(args []string, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "borrow: usage: mio borrow validate SPEC KNOWN_NAMES")
		return 1
	}
	spec, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "borrow: %v\n", err)
		return 1
	}
	if err := borrow.Validate(spec, splitKnown(args[1])); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func runPlan(args []string, stdout, stderr io.Writer) int {
	if len(args) != 6 {
		fmt.Fprintln(stderr, "borrow: usage: mio borrow plan BASE SUB SPEC PROVIDER KNOWN_NAMES OUT")
		return 1
	}
	base, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "borrow: %v\n", err)
		return 1
	}
	cache, err := os.ReadFile(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "borrow: %v\n", err)
		return 1
	}
	spec, err := os.ReadFile(args[2])
	if err != nil {
		fmt.Fprintf(stderr, "borrow: %v\n", err)
		return 1
	}
	res, err := borrow.Plan(borrow.Request{
		Base:     base,
		Cache:    cache,
		Spec:     spec,
		Provider: args[3],
		Known:    splitKnown(args[4]),
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(stderr, w)
	}
	if err := os.WriteFile(args[5], res.Overlay, 0o644); err != nil {
		fmt.Fprintf(stderr, "borrow: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, res.Level)
	return 0
}

func splitKnown(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}
