package main

import (
	"fmt"
	"sort"
	"strings"
)

// Package é um pacote do projeto: caminho relativo à raiz do módulo Go
// (ex.: "internal/game/domain/world") e seus imports (caminhos completos).
type Package struct {
	Path    string
	Imports []string
}

// Violation é uma quebra de regra arquitetural.
type Violation struct {
	Rule   string
	Pkg    string
	Import string
	Msg    string
}

func (v Violation) String() string {
	if v.Import == "" {
		return fmt.Sprintf("[%s] %s: %s", v.Rule, v.Pkg, v.Msg)
	}
	return fmt.Sprintf("[%s] %s -> %s: %s", v.Rule, v.Pkg, v.Import, v.Msg)
}

// Camadas na ordem do go-cleanarch (cleanarch/cleanarch.go).
const (
	layerNone = iota
	layerDomain
	layerApplication
	layerInterfaces
	layerInfrastructure
)

// layerAliases replica o mapa LayersAliases do go-cleanarch.
var layerAliases = map[string]int{
	"domain": layerDomain, "entities": layerDomain,
	"app": layerApplication, "application": layerApplication, "usecases": layerApplication,
	"usecase": layerApplication, "use_cases": layerApplication,
	"interfaces": layerInterfaces, "interface": layerInterfaces,
	"adapters": layerInterfaces, "adapter": layerInterfaces,
	"infrastructure": layerInfrastructure, "infra": layerInfrastructure,
}

// canonicalLayers são os únicos nomes de camada que usamos (ADR-004).
var canonicalLayers = map[string]bool{
	"domain": true, "application": true, "interfaces": true, "infrastructure": true,
}

var layerNames = map[int]string{
	layerDomain: "domain", layerApplication: "application",
	layerInterfaces: "interfaces", layerInfrastructure: "infrastructure",
}

// Pacotes da stdlib proibidos em domain e kernel: I/O, rede, SO e
// concorrência (o mundo é de um goroutine só, ADR-006).
var impureStd = []string{
	"os", "net", "syscall", "unsafe", "io/fs", "path/filepath", "log",
	"sync", "runtime/cgo", "database/sql", "plugin", "net/http", "os/exec",
}

type meta struct {
	module string
	layer  int
}

// layerOf replica a detecção do go-cleanarch: procura, do fim para o
// começo, o segmento mais próximo que seja alias de camada; o segmento
// imediatamente acima é o módulo.
func layerOf(rel string) meta {
	segs := strings.Split(rel, "/")
	for i := len(segs) - 1; i >= 0; i-- {
		if l, ok := layerAliases[segs[i]]; ok {
			if i == 0 {
				return meta{}
			}
			return meta{module: segs[i-1], layer: l}
		}
	}
	return meta{}
}

func isImpure(imp string) bool {
	for _, p := range impureStd {
		if imp == p || strings.HasPrefix(imp, p+"/") {
			return true
		}
	}
	return false
}

func isStd(imp string) bool {
	first := strings.SplitN(imp, "/", 2)[0]
	return !strings.Contains(first, ".")
}

func under(rel, dir string) bool { return rel == dir || strings.HasPrefix(rel, dir+"/") }

// Check aplica todas as regras e devolve as violações em ordem estável.
func Check(modPath string, pkgs []Package) []Violation {
	var out []Violation
	add := func(rule, pkg, imp, msg string) {
		out = append(out, Violation{Rule: rule, Pkg: pkg, Import: imp, Msg: msg})
	}

	for _, p := range pkgs {
		pm := layerOf(p.Path)

		// R1 layout: tudo em internal/ é kernel, platform ou <módulo>/<camada canônica>/...
		if under(p.Path, "internal") && p.Path != "internal" &&
			!under(p.Path, "internal/kernel") && !under(p.Path, "internal/platform") {
			segs := strings.Split(p.Path, "/")
			if len(segs) >= 3 && !canonicalLayers[segs[2]] {
				add("layout", p.Path, "", fmt.Sprintf("esperado internal/<módulo>/{domain,application,interfaces,infrastructure}/..., encontrado %q", segs[2]))
			}
			// R2 alias: nenhum subpacote abaixo da camada pode usar alias de camada.
			if len(segs) > 3 {
				for _, s := range segs[3:] {
					if _, ok := layerAliases[s]; ok {
						add("alias", p.Path, "", fmt.Sprintf("subpacote %q é alias de camada do go-cleanarch e confundiria a detecção", s))
					}
				}
			}
		}

		for _, imp := range p.Imports {
			inModule := imp == modPath || strings.HasPrefix(imp, modPath+"/")
			rel := strings.TrimPrefix(strings.TrimPrefix(imp, modPath), "/")

			// R3 kernel puro: só a stdlib pura e outros pacotes do próprio kernel.
			if under(p.Path, "internal/kernel") {
				if inModule && !under(rel, "internal/kernel") {
					add("kernel", p.Path, imp, "kernel só importa a stdlib pura e o próprio kernel")
				} else if !inModule && (isImpure(imp) || !isStd(imp)) {
					add("kernel", p.Path, imp, "kernel só importa a stdlib pura")
				}
			}

			// R4 domain puro.
			if pm.layer == layerDomain && !inModule && (isImpure(imp) || !isStd(imp)) {
				add("domain-pure", p.Path, imp, "domain não faz I/O, não usa concorrência nem dependências externas")
			}

			if !inModule {
				continue
			}

			// R5 platform só para infrastructure, cmd/, tools/ e o próprio platform.
			if under(rel, "internal/platform") {
				ok := pm.layer == layerInfrastructure || under(p.Path, "cmd") ||
					under(p.Path, "tools") || under(p.Path, "test") || under(p.Path, "internal/platform")
				if !ok {
					add("platform", p.Path, imp, "internal/platform só pode ser importado por camadas infrastructure, cmd/, tools/ e test/")
				}
			}

			// R6 Dependency Rule (espelho do go-cleanarch).
			im := layerOf(rel)
			if pm.layer == layerNone || pm.module == "" || im.layer == layerNone {
				continue
			}
			if im.module != pm.module {
				if !(pm.layer == layerInfrastructure && im.layer == layerInterfaces) {
					add("cleanarch", p.Path, imp, fmt.Sprintf("entre módulos só infrastructure -> interfaces (%s/%s -> %s/%s)",
						pm.module, layerNames[pm.layer], im.module, layerNames[im.layer]))
				}
				continue
			}
			if im.layer > pm.layer {
				add("cleanarch", p.Path, imp, fmt.Sprintf("camada %s não pode importar camada %s", layerNames[pm.layer], layerNames[im.layer]))
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}
