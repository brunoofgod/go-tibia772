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

// bufferedFile acumula as escritas como o FILE* da glibc: um erro de
// escrita pode aparecer só ao esvaziar o buffer ou no Close.
type bufferedFile struct {
	*bufio.Writer
	f *os.File
}

func (b *bufferedFile) Close() error {
	err := b.Flush()
	if cerr := b.f.Close(); err == nil {
		err = cerr
	}
	return err
}

func create(path string) (*bufferedFile, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	return &bufferedFile{bufio.NewWriter(f), f}, nil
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
