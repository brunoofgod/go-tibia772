package fsutil

import (
	"bufio"
	"io"
	"os"

	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

// describe é o errno e o texto do strerror da glibc para um erro de E/S.
func describe(err error) (int, string) {
	e := logging.Errno(err)
	return e, logging.Strerror(e)
}

func logTo(log ErrorLogger) func(string) {
	if log == nil {
		return func(string) {}
	}
	return log.Error
}

// tmpSuffix vem depois do nome inteiro: o temporário não passa pelos
// filtros de extensão (.sec, .usr) de quem percorre o diretório.
const tmpSuffix = ".tmp"

// bufferedFile acumula as escritas como o FILE* da glibc: um erro de
// escrita pode aparecer só ao esvaziar o buffer ou no Close.
//
// CUSTOM(fix 002): a escrita vai para "<path>.tmp", que só toma o lugar de
// path no Close sem erro. Um processo morto no meio deixa o arquivo
// anterior inteiro; o original trunca o destino e o deixa cortado.
type bufferedFile struct {
	*bufio.Writer
	f    *os.File
	path string
}

func (b *bufferedFile) Close() error {
	err := b.Flush()
	if cerr := b.f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(b.f.Name(), b.path)
	}
	if err != nil {
		_ = os.Remove(b.f.Name())
	}
	return err
}

// Abort descarta o que foi escrito: path fica como estava.
func (b *bufferedFile) Abort() error {
	err := b.f.Close()
	if rerr := os.Remove(b.f.Name()); err == nil {
		err = rerr
	}
	return err
}

func create(path string) (*bufferedFile, error) {
	f, err := os.Create(path + tmpSuffix)
	if err != nil {
		return nil, err
	}
	return &bufferedFile{bufio.NewWriter(f), f, path}, nil
}

// ScriptEnv liga o léxico e o escritor de scripts ao sistema de arquivos
// real, registrando os erros em log.
func ScriptEnv(log ErrorLogger) script.Env {
	return script.Env{
		Open:     func(path string) (io.ReadCloser, error) { return os.Open(path) },
		Create:   func(path string) (io.WriteCloser, error) { return create(path) },
		Log:      logTo(log),
		Describe: describe,
	}
}

// BinaryFS liga os arquivos binários (stream.FileReader, FileWriter e
// SaveFile) ao sistema de arquivos real, registrando os erros em log.
func BinaryFS(log ErrorLogger) stream.FS {
	return stream.FS{
		Open:     func(path string) (stream.ReadFile, error) { return os.Open(path) },
		Create:   func(path string) (stream.WriteFile, error) { return create(path) },
		Log:      logTo(log),
		Describe: describe,
	}
}
