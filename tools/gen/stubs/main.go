// Command stubs gera os métodos que faltam nos adaptadores do runtime
// (specs/07-runtime.md, seção 5.1): para cada par adaptador=interface,
// escreve no arquivo de saída os métodos da interface que o tipo ainda não
// tem no pacote, cada um com um panic que nomeia a porta. Assim o build
// confere que a porta está coberta, e o primeiro uso de um método ainda não
// ligado aparece no teste (o panic diz qual é).
//
//	go run ./tools/gen/stubs -dir internal/game/infrastructure/realm -out stubs_gen.go \
//	    notifyEnv=github.com/.../game/domain/creature.NotifyEnv ...
//
// O arquivo de saída é regerado inteiro; os métodos escritos à mão ficam
// nos outros arquivos do pacote.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	dir := flag.String("dir", "", "o diretório do pacote dos adaptadores")
	out := flag.String("out", "stubs_gen.go", "o arquivo gerado (dentro de -dir)")
	flag.Parse()
	if err := run(*dir, *out, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "stubs:", err)
		os.Exit(1)
	}
}

// existing são os métodos já escritos por tipo receptor (sem o arquivo
// gerado) e o nome do pacote.
func existing(dir, out string) (map[string]map[string]bool, string, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return fi.Name() != out && !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		return nil, "", err
	}
	m := map[string]map[string]bool{}
	name := ""
	for n, p := range pkgs {
		name = n
		for _, f := range p.Files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 {
					continue
				}
				t := fd.Recv.List[0].Type
				if s, ok := t.(*ast.StarExpr); ok {
					t = s.X
				}
				id, ok := t.(*ast.Ident)
				if !ok {
					continue
				}
				if m[id.Name] == nil {
					m[id.Name] = map[string]bool{}
				}
				m[id.Name][fd.Name.Name] = true
			}
		}
	}
	return m, name, nil
}

func run(dir, out string, pairs []string) error {
	have, pkgName, err := existing(dir, out)
	if err != nil {
		return err
	}
	imp := importer.ForCompiler(token.NewFileSet(), "source", nil)
	imports := map[string]string{} // caminho → nome
	qual := func(p *types.Package) string {
		imports[p.Path()] = p.Name()
		return p.Name()
	}
	var body bytes.Buffer
	sort.Strings(pairs)
	for _, pair := range pairs {
		adapter, target, ok := strings.Cut(pair, "=")
		dot := strings.LastIndex(target, ".")
		if !ok || dot < 0 {
			return fmt.Errorf("par inválido %q (adaptador=caminho.Interface)", pair)
		}
		path, iname := target[:dot], target[dot+1:]
		p, err := imp.Import(path)
		if err != nil {
			return err
		}
		obj := p.Scope().Lookup(iname)
		if obj == nil {
			return fmt.Errorf("%s não existe", target)
		}
		it, ok := obj.Type().Underlying().(*types.Interface)
		if !ok {
			return fmt.Errorf("%s não é interface", target)
		}
		port := p.Name() + "." + iname
		fmt.Fprintf(&body, "\nvar _ %s = %s{}\n", types.TypeString(obj.Type(), qual), adapter)
		for i := 0; i < it.NumMethods(); i++ {
			m := it.Method(i)
			if have[adapter][m.Name()] {
				continue
			}
			sig := m.Type().(*types.Signature)
			params := tuple(sig.Params(), sig.Variadic(), qual, true)
			results := tuple(sig.Results(), false, qual, false)
			if sig.Results().Len() > 1 || (sig.Results().Len() == 1 && sig.Results().At(0).Name() != "") {
				results = "(" + results + ")"
			}
			fmt.Fprintf(&body, "\nfunc (%s) %s(%s) %s { panic(notWired(%q)) }\n", adapter, m.Name(), params, results,
				port+"."+m.Name())
			if have[adapter] == nil {
				have[adapter] = map[string]bool{}
			}
			have[adapter][m.Name()] = true // a mesma porta embutida duas vezes
		}
	}
	var head bytes.Buffer
	fmt.Fprintf(&head, "// Código gerado por tools/gen/stubs; NÃO EDITE.\n// Cada método aqui é uma porta ainda não ligada (specs/inventory/ports.csv).\n\npackage %s\n\n", pkgName)
	var paths []string
	for p := range imports {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if len(paths) > 0 {
		head.WriteString("import (\n")
		for _, p := range paths {
			fmt.Fprintf(&head, "\t%q\n", p)
		}
		head.WriteString(")\n")
	}
	src, err := format.Source(append(head.Bytes(), body.Bytes()...))
	if err != nil {
		return fmt.Errorf("formatar: %w\n%s", err, head.String()+body.String())
	}
	return os.WriteFile(filepath.Join(dir, out), src, 0o644)
}

// tuple escreve os parâmetros (sem nomes, com _ quando há) ou os
// resultados.
func tuple(t *types.Tuple, variadic bool, qual types.Qualifier, params bool) string {
	var parts []string
	for i := 0; i < t.Len(); i++ {
		v := t.At(i)
		ts := types.TypeString(v.Type(), qual)
		if variadic && i == t.Len()-1 {
			ts = "..." + types.TypeString(v.Type().(*types.Slice).Elem(), qual)
		}
		if params {
			parts = append(parts, "_ "+ts)
		} else {
			parts = append(parts, ts)
		}
	}
	return strings.Join(parts, ", ")
}
