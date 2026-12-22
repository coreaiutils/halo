package main

import (
	"bytes"
	"testing"

	"github.com/alecthomas/kong"
)

func TestVersionFlag(t *testing.T) {
	var out bytes.Buffer
	exited := -1
	parser, err := kong.New(&CLI{}, kong.Vars{"version": "v1.2.3"}, kong.Writers(&out, &out), kong.Exit(func(code int) { exited = code }))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = parser.Parse([]string{"--version"})
	if exited != 0 || out.String() != "v1.2.3\n" {
		t.Fatalf("exit %d, output %q", exited, out.String())
	}
}
