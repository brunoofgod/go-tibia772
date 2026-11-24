package logging

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"syscall"
	"testing"
)

func TestTruncatesTo1023(t *testing.T) {
	var out bytes.Buffer
	l := &Logger{Stdout: &out}
	l.Error(strings.Repeat("e", 5000))
	if out.Len() != 1023 {
		t.Fatalf("len = %d, esperado 1023 (vsnprintf de 1024)", out.Len())
	}
}

func TestDispatch(t *testing.T) {
	var gotLevel int32
	var gotText string
	l := &Logger{PrintFunc: func(level int32, text string) { gotLevel, gotText = level, text }}
	l.Print(3, "x=42")
	if gotLevel != 3 || gotText != "x=42" {
		t.Fatalf("PrintFunc recebeu %d %q", gotLevel, gotText)
	}
}

type failingCloser struct{ bytes.Buffer }

func (failingCloser) Close() error { return syscall.Errno(5) }

func TestFileHandler(t *testing.T) {
	var errs bytes.Buffer
	h := &FileHandler{Path: "", Errors: &Logger{Stdout: &errs}}
	h.Print(1, "nada") // caminho vazio: desligado
	h.Path = "game.log"
	h.Open = func(string) (io.WriteCloser, error) { return &failingCloser{}, nil }
	h.Error("linha\n")
	if errs.String() != "LogfileHandler: Fehler 5 beim Schlie\xdfen der Datei.\n" {
		t.Fatalf("erro ao fechar = %q", errs.String())
	}
	h.Open = func(string) (io.WriteCloser, error) { return nil, errors.New("x") }
	h.Error("ignorado") // falha ao abrir: silêncio
}
