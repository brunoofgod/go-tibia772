package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

// ErrorLogger recebe as mensagens de erro (o error() do original).
type ErrorLogger interface{ Error(text string) }

// FileExists informa se path existe. Qualquer erro que não seja "não
// existe" é registrado com o código errno, como no original, e conta como
// inexistente.
//
// origin: FileExists @0x0804e230 (utils.c:530)
func FileExists(path string, log ErrorLogger) bool {
	_, err := os.Stat(path)
	return StatResult(err, log)
}

// StatResult é a decisão de FileExists sobre o erro de stat (nil = existe).
func StatResult(err error, log ErrorLogger) bool {
	if err == nil {
		return true
	}
	if !errors.Is(err, fs.ErrNotExist) && log != nil {
		code := -1
		var e syscall.Errno
		if errors.As(err, &e) {
			code = int(e)
		}
		log.Error(fmt.Sprintf("FileExists: Unerwarteter Fehlercode %d.\n", code))
	}
	return false
}

// TreatAllFiles chama fn(dir, nome, ext) para cada arquivo de dir cujo nome
// termina em ext, com o nome sem a extensão. Diretório que não abre é
// ignorado em silêncio.
//
// A ordem é a do diretório (readdir), não alfabética. "." e ".." não
// aparecem em Go; no original só casariam com ext ".", o que não acontece.
//
// origin: TreatAllFiles @0x0804e290 (utils.c:544)
func TreatAllFiles(dir, ext string, fn func(dir, name, ext string)) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	names, _ := d.Readdirnames(-1)
	d.Close()
	for _, name := range MatchingFiles(names, ext) {
		fn(dir, name, ext)
	}
}

// MatchingFiles devolve, na ordem dada, os nomes que terminam em ext e são
// mais longos que ela, já sem a extensão. É o filtro de TreatAllFiles.
//
// Nomes-base com 64 bytes ou mais estouravam um buffer no original
// (comportamento indefinido); aqui saem inteiros.
func MatchingFiles(names []string, ext string) []string {
	var out []string
	for _, name := range names {
		if len(name) > len(ext) && strings.HasSuffix(name, ext) {
			out = append(out, name[:len(name)-len(ext)])
		}
	}
	return out
}
