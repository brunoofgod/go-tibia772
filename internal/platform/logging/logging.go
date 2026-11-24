package logging

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// maxMessage é o tamanho máximo de uma mensagem: o original formata num
// buffer de 1.024 bytes com vsnprintf, então guarda até 1.023.
const maxMessage = 1023

// Logger é a saída de mensagens do servidor: print(nível, …) para mensagens
// normais e error(…) para erros.
//
// Cada uma vai para a função instalada (SetPrintFunction/SetErrorFunction
// no original) ou, sem função, para a saída padrão.
//
// Em Go a formatação fica com o chamador (fmt.Sprintf com o mesmo
// resultado do printf de C); o Logger só trunca e despacha.
//
// origin: print, error, PrintFunction, ErrorFunction (utils.c)
type Logger struct {
	// PrintFunc recebe as mensagens normais; nil = Stdout.
	PrintFunc func(level int32, text string)
	// ErrorFunc recebe os erros; nil = Stdout.
	ErrorFunc func(text string)
	// Stdout é a saída padrão (os.Stdout se nil).
	Stdout io.Writer
}

func truncate(s string) string {
	if len(s) > maxMessage {
		return s[:maxMessage]
	}
	return s
}

func (l *Logger) stdout() io.Writer {
	if l.Stdout != nil {
		return l.Stdout
	}
	return os.Stdout
}

// Print envia uma mensagem normal com seu nível.
//
// origin: print @0x0804d100 (utils.c:92)
func (l *Logger) Print(level int32, text string) {
	text = truncate(text)
	if l.PrintFunc != nil {
		l.PrintFunc(level, text)
		return
	}
	io.WriteString(l.stdout(), text)
}

// Error envia uma mensagem de erro.
//
// origin: error @0x0804d160 (utils.c:107)
func (l *Logger) Error(text string) {
	text = truncate(text)
	if l.ErrorFunc != nil {
		l.ErrorFunc(text)
		return
	}
	io.WriteString(l.stdout(), text)
}

// Errorf formata como fmt.Sprintf e envia como erro.
func (l *Logger) Errorf(format string, args ...any) { l.Error(fmt.Sprintf(format, args...)) }

// Silent descarta mensagens normais (o SilentHandler do original).
//
// origin: SilentHandler(int, char*) @0x0804cfe0 (utils.c:49)
func Silent(level int32, text string) {}

// SilentError descarta erros.
//
// origin: SilentHandler(char*) @0x0804cff0 (utils.c:56)
func SilentError(text string) {}

// FileHandler acrescenta as mensagens a um arquivo de log, abrindo e
// fechando o arquivo a cada mensagem, como o original. Caminho vazio
// desliga o handler.
//
// Falha ao abrir é ignorada em silêncio; falha ao fechar é registrada em
// Errors com a mensagem do original.
//
// origin: LogfileHandler e StandardLogfile (utils.c)
type FileHandler struct {
	Path   string
	Errors *Logger
	// Open abre o arquivo para acrescentar (os.OpenFile se nil).
	Open func(path string) (io.WriteCloser, error)
}

func (h *FileHandler) open() (io.WriteCloser, error) {
	if h.Open != nil {
		return h.Open(h.Path)
	}
	return os.OpenFile(h.Path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644) // fopen(…, "at")
}

// Print grava uma mensagem normal (o nível não vai para o arquivo).
//
// origin: LogfileHandler(int, char*) @0x0804d000 (utils.c:63)
func (h *FileHandler) Print(level int32, text string) { h.write(text) }

// Error grava um erro.
//
// origin: LogfileHandler(char*) @0x0804d080 (utils.c:75)
func (h *FileHandler) Error(text string) { h.write(text) }

func (h *FileHandler) write(text string) {
	if h.Path == "" {
		return
	}
	f, err := h.open()
	if err != nil {
		return
	}
	io.WriteString(f, text)
	if err := f.Close(); err != nil && h.Errors != nil {
		h.Errors.Errorf("LogfileHandler: Fehler %d beim Schlie\xdfen der Datei.\n", Errno(err))
	}
}

// Errno extrai o código errno de um erro do sistema, ou -1.
func Errno(err error) int {
	var e syscall.Errno
	if errors.As(err, &e) {
		return int(e)
	}
	return -1
}

// glibcStrerror são os textos do strerror da glibc para os errno comuns,
// para as mensagens de log saírem como no original (o texto de erro do Go
// é diferente: minúsculo e, no Windows, outro).
var glibcStrerror = map[int]string{
	0: "Success", 1: "Operation not permitted", 2: "No such file or directory", 5: "Input/output error",
	9: "Bad file descriptor", 12: "Cannot allocate memory", 13: "Permission denied",
	17: "File exists", 20: "Not a directory", 21: "Is a directory", 22: "Invalid argument",
	24: "Too many open files", 28: "No space left on device", 36: "File name too long",
}

// Strerror devolve o texto do strerror da glibc para errno.
func Strerror(errno int) string {
	if s, ok := glibcStrerror[errno]; ok {
		return s
	}
	return fmt.Sprintf("Unknown error %d", errno)
}
