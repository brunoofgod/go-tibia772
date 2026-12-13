package stream

import (
	"errors"
	"fmt"
	"io"
)

// ReadFile é um arquivo aberto para leitura binária.
type ReadFile interface {
	io.Reader
	io.Seeker
	io.Closer
}

// WriteFile é um arquivo aberto para escrita binária.
type WriteFile interface {
	io.Writer
	io.Closer
}

// FS reúne o que os arquivos binários precisam do sistema operacional.
type FS struct {
	Open   func(path string) (ReadFile, error)  // fopen "rb"
	Create func(path string) (WriteFile, error) // fopen "wb": cria ou trunca
	// Log recebe as mensagens que o original mandava para error().
	Log func(text string)
	// Describe devolve errno e o texto do strerror para um erro de E/S.
	Describe func(err error) (errno int, msg string)
}

func (fs FS) withDefaults() FS {
	if fs.Log == nil {
		fs.Log = func(string) {}
	}
	if fs.Describe == nil {
		fs.Describe = func(err error) (int, string) { return -1, err.Error() }
	}
	return fs
}

// errnoOf é o errno logo depois de uma leitura ou escrita incompleta. No
// fim do arquivo o fread não muda o errno; aqui ele vale 0 ("Success").
func (fs FS) errnoOf(err error) (int, string) {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, "Success"
	}
	return fs.Describe(err)
}

func (fs FS) closeErrno(err error) int {
	errno, _ := fs.Describe(err)
	return errno
}

// errNotOpen: leitura ou escrita sem arquivo aberto. No original é
// indefinido (fread/fwrite com FILE* nulo).
var errNotOpen = errors.New("binary file not open")

func binaryError(name, msg string) error {
	return errors.New(fmt.Sprintf("error in binary-file \"%s\": %s.", name, msg))
}

// FileReader lê um arquivo binário (mapas, objetos) como Reader.
//
// Os erros são os textos das exceções do original. Toda falha fecha o
// arquivo; uma leitura incompleta ainda copia o arquivo para "<nome>#"
// (SaveFile) antes de devolver o erro, para análise posterior.
//
// Não reproduzido: Close, Size e Position sem arquivo aberto (FILE* nulo,
// indefinido no original). Em Go são inócuos.
//
// origin: TReadBinaryFile (script.c), {vtable, File, Filename[4096], FileSize}
type FileReader struct {
	fs   FS
	file ReadFile
	name string
	size int32 // -1 = ainda não calculado
}

var _ Reader = (*FileReader)(nil)

// NewFileReader cria um leitor sem arquivo aberto.
//
// origin: TReadBinaryFile::TReadBinaryFile @0x08050760 (script.c:635)
func NewFileReader(fs FS) *FileReader { return &FileReader{fs: fs.withDefaults()} }

// IsOpen informa se há arquivo aberto (só do Go: o original testa File).
func (r *FileReader) IsOpen() bool { return r.file != nil }

// Destroy é o destrutor: se o arquivo ainda estiver aberto, registra isso
// e o fecha.
//
// origin: TReadBinaryFile::~TReadBinaryFile @0x080507f0 (script.c:643)
func (r *FileReader) Destroy() {
	if r.file == nil {
		return
	}
	r.fs.Log(fmt.Sprintf("TReadBinaryFile::~TReadBinaryFile: Datei %s ist noch offen.\n", r.name))
	if err := r.file.Close(); err != nil {
		r.fs.Log(fmt.Sprintf("TReadBinaryFile::~TReadBinaryFile: Fehler %d beim Schlie\xdfen der Datei.\n", r.fs.closeErrno(err)))
	}
	r.file = nil
}

// Open abre name. Com outro arquivo aberto, fecha esse e devolve o erro
// "File still open" (sem abrir o novo).
//
// origin: TReadBinaryFile::open @0x080508d0 (script.c:654)
func (r *FileReader) Open(name string) error {
	if r.file != nil {
		return r.Fail("File still open")
	}
	f, err := r.fs.Open(name)
	if err != nil {
		return fmt.Errorf("Cannot open file %s", name)
	}
	r.file, r.name, r.size = f, name, -1
	return nil
}

// Close fecha o arquivo.
//
// origin: TReadBinaryFile::close @0x08050a00 (script.c:669)
func (r *FileReader) Close() {
	if r.file == nil {
		return
	}
	if err := r.file.Close(); err != nil {
		errno, msg := r.fs.Describe(err)
		r.fs.Log("TReadBinaryFile::close: Fehler beim Schlie\xdfen der Datei.\n")
		r.fs.Log(fmt.Sprintf("# Datei: %s, Fehlercode: %d (%s)\n", r.name, errno, msg))
	}
	r.file = nil
}

// Fail fecha o arquivo e devolve "error in binary-file "<nome>": <msg>.".
//
// origin: TReadBinaryFile::error @0x08050c40 (script.c:714)
func (r *FileReader) Fail(msg string) error {
	if r.file != nil {
		if err := r.file.Close(); err != nil {
			r.fs.Log(fmt.Sprintf("TReadBinaryFile::error: Fehler %d beim Schlie\xdfen der Datei.\n", r.fs.closeErrno(err)))
		}
	}
	r.file = nil
	return binaryError(r.name, msg)
}

// Seek vai para a posição absoluta off. Além do fim é permitido.
//
// origin: TReadBinaryFile::seek @0x08050a70 (script.c:682)
func (r *FileReader) Seek(off int32) error {
	if r.file == nil {
		return r.Fail("File not open for seek")
	}
	if off < 0 {
		return r.Fail("Negative offset for seek")
	}
	_, _ = r.file.Seek(int64(off), io.SeekStart)
	return nil
}

// Size devolve o tamanho do arquivo, calculado na primeira chamada.
//
// QUIRK: o valor fica guardado até o próximo Open.
//
// origin: TReadBinaryFile::getSize @0x08050ba0 (script.c:692)
func (r *FileReader) Size() int32 {
	if r.size == -1 && r.file != nil {
		pos, _ := r.file.Seek(0, io.SeekCurrent)
		end, _ := r.file.Seek(0, io.SeekEnd)
		r.size = int32(end)
		_, _ = r.file.Seek(pos, io.SeekStart)
	}
	return r.size
}

// Position devolve a posição atual (ftell).
//
// origin: TReadBinaryFile::getPosition @0x08050c20 (script.c:706)
func (r *FileReader) Position() int32 {
	if r.file == nil {
		return -1
	}
	pos, _ := r.file.Seek(0, io.SeekCurrent)
	return int32(pos)
}

// readFailure registra a leitura incompleta, fecha o arquivo, guarda uma
// cópia em "<nome>#" e devolve o erro.
func (r *FileReader) readFailure(head, posLabel string, got int, ioErr error, msg string) error {
	errno, text := r.fs.errnoOf(ioErr)
	r.fs.Log(head)
	r.fs.Log(fmt.Sprintf("# Datei: %s, %s %d, R\xfcckgabewert: %d, Fehlercode: %d (%s)\n", r.name, posLabel, r.Position(), got, errno, text))
	if err := r.file.Close(); err != nil {
		// QUIRK: readBytes também usa o texto de readByte.
		r.fs.Log(fmt.Sprintf("TReadBinaryFile::readByte: Fehler %d beim Schlie\xdfen der Datei.\n", r.fs.closeErrno(err)))
	}
	r.file = nil
	SaveFile(r.fs, r.name)
	return r.Fail(msg)
}

// ReadByte lê um byte.
//
// origin: TReadBinaryFile::readByte @0x08050cf0 (script.c:727)
func (r *FileReader) ReadByte() (byte, error) {
	if r.file == nil {
		return 0, errNotOpen
	}
	var b [1]byte
	n, err := io.ReadFull(r.file, b[:])
	if n != 1 {
		return 0, r.readFailure("TReadBinaryFile::readByte: Fehler beim Lesen eines Bytes\n", "Position:", n, err, "Error while reading byte")
	}
	return b[0], nil
}

// ReadWord lê um uint16 little-endian (implementação-base de TReadStream).
func (r *FileReader) ReadWord() (uint16, error) { return BaseReadWord(r) }

// ReadQuad lê um uint32 little-endian (implementação-base de TReadStream).
func (r *FileReader) ReadQuad() (uint32, error) { return BaseReadQuad(r) }

// ReadBytes lê exatamente len(dst) bytes. Numa leitura incompleta, dst
// fica com o que foi lido.
//
// origin: TReadBinaryFile::readBytes @0x08050e60 (script.c:746)
func (r *FileReader) ReadBytes(dst []byte) error {
	if r.file == nil {
		return errNotOpen
	}
	n, err := io.ReadFull(r.file, dst)
	if n != len(dst) {
		head := fmt.Sprintf("TReadBinaryFile::readBytes: Fehler beim Lesen von %d Bytes\n", len(dst))
		return r.readFailure(head, "Position", n, err, "Error while reading bytes")
	}
	return nil
}

// EOF informa se a posição chegou ao tamanho do arquivo.
//
// Sem arquivo aberto o original lança "File not open for eof check". Como
// a interface Reader não devolve erro, aqui isso é um erro de programação:
// EOF entra em pânico com esse erro (o mesmo que AtEOF devolve).
//
// origin: TReadBinaryFile::eof @0x08050fd0 (script.c:763)
func (r *FileReader) EOF() bool {
	at, err := r.AtEOF()
	if err != nil {
		panic(err)
	}
	return at
}

// AtEOF é EOF com o erro do original quando não há arquivo aberto.
func (r *FileReader) AtEOF() (bool, error) {
	if r.file == nil {
		return false, r.Fail("File not open for eof check")
	}
	pos := r.Position()
	return pos >= r.Size(), nil
}

// Skip avança n bytes a partir da posição atual (n negativo recua).
//
// origin: TReadBinaryFile::skip @0x080510f0 (script.c:772)
func (r *FileReader) Skip(n int32) error {
	if r.file == nil {
		return r.Fail("File not open for skip")
	}
	return r.Seek(r.Position() + n)
}

// FileWriter grava um arquivo binário como Writer.
//
// Como no FileReader, uma escrita incompleta fecha o arquivo e guarda uma
// cópia do que já foi escrito em "<nome>#" antes de devolver o erro.
//
// Não reproduzido: Close e escritas sem arquivo aberto (FILE* nulo,
// indefinido no original).
//
// origin: TWriteBinaryFile (script.c), {vtable, File, Filename[4096]}
type FileWriter struct {
	fs   FS
	file WriteFile
	name string
}

var _ Writer = (*FileWriter)(nil)

// NewFileWriter cria um escritor sem arquivo aberto.
//
// origin: TWriteBinaryFile::TWriteBinaryFile @0x080511c0 (script.c:786)
func NewFileWriter(fs FS) *FileWriter { return &FileWriter{fs: fs.withDefaults()} }

// IsOpen informa se há arquivo aberto (só do Go: o original testa File).
func (w *FileWriter) IsOpen() bool { return w.file != nil }

// discard fecha um arquivo que ficou pela metade. CUSTOM(fix 002): se o
// arquivo sabe descartar o que foi escrito (Abort), o anterior é mantido.
func (w *FileWriter) discard() error {
	if a, ok := w.file.(interface{ Abort() error }); ok {
		return a.Abort()
	}
	return w.file.Close()
}

// Destroy é o destrutor: se o arquivo ainda estiver aberto, registra isso
// e o fecha.
//
// origin: TWriteBinaryFile::~TWriteBinaryFile @0x08051250 (script.c:794)
func (w *FileWriter) Destroy() {
	if w.file == nil {
		return
	}
	w.fs.Log(fmt.Sprintf("TWriteBinaryFile::~TWriteBinaryFile: Datei %s ist noch offen.\n", w.name))
	if err := w.discard(); err != nil {
		w.fs.Log(fmt.Sprintf("TWriteBinaryFile::~TWriteBinaryFile: Fehler %d beim Schlie\xdfen der Datei.\n", w.fs.closeErrno(err)))
	}
	w.file = nil
}

// Open cria (ou trunca) name. Com outro arquivo aberto, fecha esse e
// devolve o erro "File still open" (sem criar o novo).
//
// origin: TWriteBinaryFile::open @0x08051330 (script.c:805)
func (w *FileWriter) Open(name string) error {
	if w.file != nil {
		return w.Fail("File still open")
	}
	f, err := w.fs.Create(name)
	if err != nil {
		errno, msg := w.fs.Describe(err)
		w.fs.Log(fmt.Sprintf("TWriteBinaryFile::open: Kann Datei %s nicht anlegen.\n", name))
		w.fs.Log(fmt.Sprintf("Fehler %d: %s.\n", errno, msg))
		return fmt.Errorf("Cannot create file %s.", name)
	}
	w.file, w.name = f, name
	return nil
}

// Close fecha o arquivo.
//
// origin: TWriteBinaryFile::close @0x08051490 (script.c:822)
func (w *FileWriter) Close() {
	if w.file == nil {
		return
	}
	if err := w.file.Close(); err != nil {
		errno, msg := w.fs.Describe(err)
		w.fs.Log("TWriteBinaryFile::close: Fehler beim Schlie\xdfen der Datei.\n")
		w.fs.Log(fmt.Sprintf("# Datei: %s, Fehlercode: %d (%s)\n", w.name, errno, msg))
	}
	w.file = nil
}

// Fail fecha o arquivo e devolve "error in binary-file "<nome>": <msg>.".
//
// origin: TWriteBinaryFile::error @0x08051500 (script.c:835)
func (w *FileWriter) Fail(msg string) error {
	if w.file != nil {
		if err := w.discard(); err != nil {
			w.fs.Log(fmt.Sprintf("TWriteBinaryFile::error: Fehler %d beim Schlie\xdfen der Datei.\n", w.fs.closeErrno(err)))
		}
	}
	w.file = nil
	return binaryError(w.name, msg)
}

func (w *FileWriter) writeFailure(head, method string, got int, ioErr error, msg string) error {
	errno, text := w.fs.errnoOf(ioErr)
	w.fs.Log(head)
	w.fs.Log(fmt.Sprintf("# Datei: %s, R\xfcckgabewert: %d, Fehlercode: %d (%s)\n", w.name, got, errno, text))
	if err := w.discard(); err != nil {
		w.fs.Log(fmt.Sprintf("TWriteBinaryFile::%s: Fehler %d beim Schlie\xdfen der Datei.\n", method, w.fs.closeErrno(err)))
	}
	w.file = nil
	SaveFile(w.fs, w.name)
	return w.Fail(msg)
}

// WriteByte escreve um byte.
//
// origin: TWriteBinaryFile::writeByte @0x080515b0 (script.c:848)
func (w *FileWriter) WriteByte(b byte) error {
	if w.file == nil {
		return errNotOpen
	}
	n, err := w.file.Write([]byte{b})
	if n != 1 {
		return w.writeFailure("TWriteBinaryFile::writeByte: Fehler beim Schreiben eines Bytes\n", "writeByte", n, err, "Error while writing byte")
	}
	return nil
}

// WriteWord escreve um uint16 little-endian (implementação-base).
func (w *FileWriter) WriteWord(v uint16) error { return BaseWriteWord(w, v) }

// WriteQuad escreve um uint32 little-endian (implementação-base).
func (w *FileWriter) WriteQuad(v uint32) error { return BaseWriteQuad(w, v) }

// WriteBytes escreve src inteiro.
//
// origin: TWriteBinaryFile::writeBytes @0x08051710 (script.c:866)
func (w *FileWriter) WriteBytes(src []byte) error {
	if w.file == nil {
		return errNotOpen
	}
	n, err := w.file.Write(src)
	if n != len(src) {
		head := fmt.Sprintf("TWriteBinaryFile::writeBytes: Fehler beim Schreiben von %d Bytes\n", len(src))
		return w.writeFailure(head, "writeBytes", n, err, "Error while writing bytes")
	}
	return nil
}

// SaveFile copia name para "<name>#", para guardar o arquivo que deu erro
// antes que alguém o sobrescreva. Falhas só são registradas.
//
// QUIRK: a falha de escrita cita o nome da origem, não o da cópia.
//
// Não reproduzido: nome NULL (registra "Filename ist NULL") e o vazamento
// do arquivo de origem quando a cópia não pode ser criada (aqui ele é
// fechado, sem registro).
//
// origin: SaveFile @0x0804ea20 (script.c:21)
func SaveFile(fs FS, name string) {
	fs = fs.withDefaults()
	backup := name + "#"
	src, err := fs.Open(name)
	if err != nil {
		fs.Log(fmt.Sprintf("SaveFile: Quelldatei %s existiert nicht.\n", name))
		return
	}
	dst, err := fs.Create(backup)
	if err != nil {
		fs.Log(fmt.Sprintf("SaveFile: Kann Zieldatei %s nicht anlegen.\n", backup))
		_ = src.Close()
		return
	}
	end, _ := src.Seek(0, io.SeekEnd)
	_, _ = src.Seek(0, io.SeekStart)
	buf := make([]byte, end)
	n, _ := io.ReadFull(src, buf)
	if n != len(buf) {
		fs.Log(fmt.Sprintf("SaveFile: Fehler beim Lesen der Quelldatei %s.\n", name))
	} else if m, _ := dst.Write(buf); m != n {
		fs.Log(fmt.Sprintf("SaveFile: Fehler beim Schreiben der Zieldatei %s.\n", name))
	}
	if err := src.Close(); err != nil {
		fs.Log(fmt.Sprintf("SaveFile: Fehler %d beim Schlie\xdfen der Quelldatei.\n", fs.closeErrno(err)))
	}
	if err := dst.Close(); err != nil {
		fs.Log(fmt.Sprintf("SaveFile: Fehler %d beim Schlie\xdfen der Zieldatei.\n", fs.closeErrno(err)))
	}
}
