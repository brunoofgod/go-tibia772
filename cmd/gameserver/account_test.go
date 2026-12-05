package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccountCommand(t *testing.T) {
	t.Parallel()
	db := filepath.Join(t.TempDir(), "accounts.db")
	run := func(stdin string, args ...string) (string, error) {
		var out bytes.Buffer
		err := runAccount(append(args, "-db", db), strings.NewReader(stdin), &out)
		return out.String(), err
	}
	ok := func(stdin string, args ...string) string {
		t.Helper()
		out, err := run(stdin, args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out
	}
	bad := func(args ...string) {
		t.Helper()
		if _, err := run("", args...); err == nil {
			t.Fatalf("%v devia falhar", args)
		}
	}
	ok("", "world", "-name", "Synthetica", "-ip", "10.0.0.1", "-port", "7172")
	ok("", "world", "-name", "Synthetica", "-maxplayers", "500") // troca
	ok("", "create", "-number", "111111", "-password", "synthpw", "-premium", "3")
	ok("synthpw2\n", "passwd", "-number", "111111", "-password-stdin")
	ok("", "addchar", "-number", "111111", "-name", "Amy Synth", "-world", "Synthetica", "-sex", "female")
	ok("", "rights", "-number", "111111", "-set", "allow_multiclient, INVITED")
	out := ok("", "list", "-number", "111111")
	for _, want := range []string{"premium 3 dias", "ALLOW_MULTICLIENT,INVITED", "Amy Synth, Synthetica, nível 1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("list sem %q: %s", want, out)
		}
	}
	bad()
	bad("nada")
	bad("create", "-number", "111111", "-password", "x") // já existe
	bad("create", "-password", "x")                      // sem número
	bad("create", "-number", "5")                        // sem senha
	bad("addchar", "-number", "111111", "-name", "amy", "-world", "Synthetica")
	bad("addchar", "-number", "111111", "-name", "Bob Synth", "-world", "Nowhere")
	bad("addchar", "-number", "111111", "-name", "Bob Synth", "-world", "Synthetica", "-sex", "x")
	bad("world", "-name", "W", "-ip", "nao-ip")
	bad("world")
	bad("list", "-number", "999")
	bad("passwd", "-number", "111111", "-password-stdin")
	bad("create", "-flag-que-nao-existe")
}
