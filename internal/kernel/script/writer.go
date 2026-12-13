package script

import (
	"fmt"
	"io"
)

// Creator cria (ou trunca) um arquivo para escrita. O erro vai para Describe.
type Creator func(path string) (io.WriteCloser, error)

// Writer grava arquivos no formato dos scripts (o inverso de Reader).
//
// Como no Reader, os erros entram em pânico com *Error (ver Catch). Os
// textos e as mensagens de log são os do original.
//
// Os erros de escrita do arquivo são ignorados, como os putc do original;
// só o fechamento é verificado.
//
// Não reproduzido: texto ou sequência NULL (o original registra "ist NULL"
// e lança). Em Go não existe string nula; uma sequência nil ou vazia cai no
// erro de tamanho inválido.
//
// origin: TWriteScriptFile (script.c), 4.104 bytes
type Writer struct {
	env  Env
	file io.WriteCloser // File: nil = nenhum arquivo aberto
	name string         // Filename
	line int32          // Line: QUIRK, nunca é incrementado (sempre 0)
}

// NewWriter cria um escritor sem arquivo aberto.
//
// origin: TWriteScriptFile::TWriteScriptFile @0x0804ff10 (script.c:454)
func NewWriter(env Env) *Writer {
	return &Writer{env: env.withDefaults()}
}

func (e Env) withDefaults() Env {
	if e.Log == nil {
		e.Log = func(string) {}
	}
	if e.Describe == nil {
		e.Describe = func(err error) (int, string) { return -1, err.Error() }
	}
	return e
}

// IsOpen informa se há arquivo aberto (só do Go: o original testa File).
func (w *Writer) IsOpen() bool { return w.file != nil }

func (w *Writer) closeFile(context string) { w.release(context, w.file.Close) }

// discardFile fecha um arquivo que ficou pela metade. CUSTOM(fix 002): se o
// arquivo sabe descartar o que foi escrito (Abort), o anterior é mantido.
func (w *Writer) discardFile(context string) {
	end := w.file.Close
	if a, ok := w.file.(interface{ Abort() error }); ok {
		end = a.Abort
	}
	w.release(context, end)
}

func (w *Writer) release(context string, end func() error) {
	if err := end(); err != nil {
		errno, _ := w.env.Describe(err)
		w.env.Log(fmt.Sprintf("TWriteScriptFile::%s: Fehler %d beim Schlie\xdfen der Datei.\n", context, errno))
	}
	w.file = nil
}

// Destroy é o destrutor do original: se o arquivo ainda estiver aberto,
// registra isso e o fecha.
//
// origin: TWriteScriptFile::~TWriteScriptFile @0x0804ff90 (script.c:462)
func (w *Writer) Destroy() {
	if w.file == nil {
		return
	}
	w.env.Log(fmt.Sprintf("TWriteScriptFile::~TWriteScriptFile: Datei %s ist noch offen.\n", w.name))
	w.discardFile("~TWriteScriptFile")
}

// Open cria o arquivo name. Se outro estiver aberto, registra isso e o
// fecha antes. Lança "Cannot create script-file" se não conseguir criar.
//
// origin: TWriteScriptFile::open @0x08050000 (script.c:473)
func (w *Writer) Open(name string) {
	if w.file != nil {
		w.env.Log("TWriteScriptFile::open: Altes Skript ist noch offen.\n")
		w.closeFile("open")
	}
	f, err := w.env.Create(name)
	if err != nil {
		errno, msg := w.env.Describe(err)
		w.env.Log(fmt.Sprintf("TWriteScriptFile: Kann Datei %s nicht anlegen.\n", name))
		w.env.Log(fmt.Sprintf("Fehler %d: %s.\n", errno, msg))
		throw("Cannot create script-file")
	}
	w.file, w.line, w.name = f, 0, name
}

// Close fecha o arquivo. Sem arquivo aberto, só registra o aviso.
//
// origin: TWriteScriptFile::close @0x08050110 (script.c:494)
func (w *Writer) Close() {
	if w.file == nil {
		w.env.Log("TWriteScriptFile::close: Kein Skript offen.\n")
		return
	}
	w.closeFile("close")
}

// Fail fecha o arquivo e lança "error in script-file "<nome>", line <n>:
// <msg>", truncado em 99 bytes. <nome> é o caminho completo passado a Open.
//
// QUIRK: <n> é sempre 0, porque o original nunca conta as linhas escritas.
//
// origin: TWriteScriptFile::error @0x08050180 (script.c:507)
func (w *Writer) Fail(msg string) {
	if w.file != nil {
		w.discardFile("error")
	}
	full := fmt.Sprintf("error in script-file \"%s\", line %d: %s", w.name, w.line, msg)
	if len(full) > errorBufSize-1 {
		full = full[:errorBufSize-1]
	}
	throw(full)
}

// requireOpen registra e lança o erro de escrita sem arquivo aberto.
func (w *Writer) requireOpen(method, thrown string) {
	if w.file == nil {
		w.env.Log(fmt.Sprintf("TWriteScriptFile::%s: Kein Skript zum Schreiben ge\xf6ffnet.\n", method))
		throw(thrown)
	}
}

func (w *Writer) put(s string) { _, _ = io.WriteString(w.file, s) }

// WriteLn escreve uma quebra de linha.
//
// origin: TWriteScriptFile::writeLn @0x08050240 (script.c:520)
func (w *Writer) WriteLn() {
	w.requireOpen("writeLn", "Cannot write linefeed")
	w.put("\n")
}

// WriteText escreve s sem aspas nem escapes, até o primeiro NUL.
//
// origin: TWriteScriptFile::writeText @0x080502b0 (script.c:532)
func (w *Writer) WriteText(s string) {
	w.requireOpen("writeText", "Cannot write text")
	w.put(cString(s))
}

// WriteString escreve s entre aspas, com \" \\ e \n escapados, até o
// primeiro NUL. É o formato que Reader.ReadString lê de volta.
//
// origin: TWriteScriptFile::writeString @0x08050350 (script.c:549)
func (w *Writer) WriteString(s string) {
	w.requireOpen("writeString", "Cannot write string")
	s = cString(s)
	out := make([]byte, 0, len(s)+2)
	out = append(out, '"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\\':
			out = append(out, '\\', c)
		case '\n':
			out = append(out, '\\', 'n')
		default:
			out = append(out, c)
		}
	}
	out = append(out, '"')
	_, _ = w.file.Write(out)
}

// WriteNumber escreve n em decimal.
//
// origin: TWriteScriptFile::writeNumber @0x08050470 (script.c:574)
func (w *Writer) WriteNumber(n int32) {
	w.requireOpen("writeNumber", "Cannot write number")
	w.put(fmt.Sprint(n))
}

// WriteBytesequence escreve os bytes como números separados por "-".
// Lança "Cannot write bytesequence" se seq estiver vazia.
//
// origin: TWriteScriptFile::writeBytesequence @0x08050510 (script.c:589)
func (w *Writer) WriteBytesequence(seq []byte) {
	w.requireOpen("writeBytesequence", "Cannot write bytesequence")
	if len(seq) == 0 {
		w.env.Log("TWriteScriptFile::writeBytesequence: Ung\xfcltige Sequenzl\xe4nge.\n")
		throw("Cannot write bytesequence")
	}
	for i, b := range seq {
		if i > 0 {
			w.WriteText("-")
		}
		w.WriteNumber(int32(b))
	}
}

// WriteCoordinate escreve "[x,y,z]". Lança "Invalid coordinates" se algum
// valor for negativo.
//
// origin: TWriteScriptFile::writeCoordinate @0x08050660 (script.c:612)
func (w *Writer) WriteCoordinate(x, y, z int32) {
	w.requireOpen("writeCoordinate", "Cannot write coordinate")
	if x < 0 || y < 0 || z < 0 {
		w.env.Log(fmt.Sprintf("TWriteScriptFile::writeCoordinate: Ung\xfcltige Koordinaten [%d,%d,%d].\n", x, y, z))
		throw("Invalid coordinates")
	}
	w.WriteText(fmt.Sprintf("[%d,%d,%d]", x, y, z))
}

// cString corta s no primeiro NUL, como uma string C.
func cString(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return s[:i]
		}
	}
	return s
}
