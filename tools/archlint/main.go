// Command archlint verifica as regras arquiteturais do tibia-go (ADR-004):
//
//   - layout:      internal/<módulo>/<camada canônica>/... (ou kernel/platform)
//   - alias:       subpacotes não podem ter nome de alias de camada
//   - kernel:      internal/kernel só importa a stdlib pura e o próprio kernel
//   - domain-pure: camada domain sem I/O, rede, SO ou concorrência
//   - platform:    internal/platform só para infrastructure, cmd/, tools/ e test/
//   - cleanarch:   espelho da Dependency Rule do go-cleanarch
//
// O go-cleanarch continua sendo a referência no CI Linux. A regra
// "cleanarch" daqui existe para dar a mesma resposta no Windows, onde o
// go-cleanarch não funciona de forma confiável.
//
// Uso (na raiz do módulo): go run ./tools/archlint
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type listedPackage struct {
	ImportPath string
	Imports    []string
	Error      *struct{ Err string }
}

func main() {
	modPath, err := goOutput("list", "-m")
	if err != nil {
		fatal("go list -m: %v", err)
	}
	modPath = strings.TrimSpace(modPath)

	raw, err := goOutput("list", "-e", "-json", "./...")
	if err != nil {
		fatal("go list ./...: %v", err)
	}

	var pkgs []Package
	dec := json.NewDecoder(strings.NewReader(raw))
	for {
		var lp listedPackage
		if err := dec.Decode(&lp); err == io.EOF {
			break
		} else if err != nil {
			fatal("decodificando go list: %v", err)
		}
		if lp.Error != nil {
			fmt.Fprintf(os.Stderr, "aviso: %s: %s\n", lp.ImportPath, lp.Error.Err)
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(lp.ImportPath, modPath), "/")
		pkgs = append(pkgs, Package{Path: rel, Imports: lp.Imports})
	}

	violations := Check(modPath, pkgs)
	for _, v := range violations {
		fmt.Println(v)
	}
	if len(violations) > 0 {
		fmt.Fprintf(os.Stderr, "archlint: %d violação(ões) em %d pacotes\n", len(violations), len(pkgs))
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "archlint: ok (%d pacotes)\n", len(pkgs))
}

func goOutput(args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%v: %s", err, stderr.String())
	}
	return stdout.String(), nil
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "archlint: "+format+"\n", a...)
	os.Exit(2)
}
