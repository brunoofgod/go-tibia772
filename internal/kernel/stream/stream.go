// Package stream: leitura e escrita binária little-endian do original
// (TReadStream/TWriteStream e os buffers de utils.c), base do protocolo do
// cliente e dos arquivos de dados.
//
// Fica no shared kernel (sem camada) porque protocolo (network, session) e
// formatos de arquivo (game) usam o mesmo código.
//
// As exceções C++ do original (throw de const char*) viram valores error
// com o mesmo texto: ErrBufferEmpty e ErrBufferFull. Como no original, a
// verificação acontece antes de consumir ou escrever qualquer byte: uma
// operação que falha não altera a posição.
//
// Origem: utils.c (TReadStream, TWriteStream, TReadBuffer, TWriteBuffer,
// TDynamicWriteBuffer) e script.c (TReadBinaryFile, TWriteBinaryFile,
// SaveFile). Os arquivos recebem o acesso ao disco por FS. O mapeamento está em specs/inventory/tracking.csv.
package stream

import (
	"bytes"
	"errors"
)

// Erros com o texto das exceções do original.
var (
	// ErrBufferEmpty: leitura além do fim ("buffer empty").
	ErrBufferEmpty = errors.New("buffer empty")
	// ErrBufferFull: escrita além do fim ("buffer full").
	ErrBufferFull = errors.New("buffer full")
)

// Reader é a interface de leitura do original (os métodos virtuais de
// TReadStream). Inteiros são little-endian.
type Reader interface {
	ReadByte() (byte, error)
	ReadWord() (uint16, error)
	ReadQuad() (uint32, error)
	// ReadBytes lê exatamente len(dst) bytes.
	ReadBytes(dst []byte) error
	EOF() bool
	// Skip avança n bytes. QUIRK: n negativo recua sem verificação.
	Skip(n int32) error
}

// Writer é a interface de escrita do original (TWriteStream).
type Writer interface {
	WriteByte(b byte) error
	WriteWord(v uint16) error
	WriteQuad(v uint32) error
	WriteBytes(src []byte) error
}

// ReadFlag lê um byte como booleano (diferente de zero = true).
//
// origin: TReadStream::readFlag @0x0804d1c0 (utils.c:127)
func ReadFlag(r Reader) (bool, error) {
	b, err := r.ReadByte()
	return b != 0, err
}

// longStringMarker em lugar do tamanho uint16 indica que segue um uint32.
const longStringMarker = 0xFFFF

// ReadString lê um texto: tamanho uint16 (ou 0xFFFF seguido de uint32) e
// os bytes. Com max >= 1, guarda no máximo max-1 bytes e pula o resto,
// como o buffer de max bytes do original; max < 0 não limita.
//
// O texto é cortado no primeiro byte NUL, porque o original o entrega como
// string C.
//
// Comportamento indefinido no original, não reproduzido: max == 0 e
// tamanhos >= 2^31 (memcpy com tamanho negativo).
//
// origin: TReadStream::readString(char*, int) @0x0804d2d0 (utils.c:159)
func ReadString(r Reader, max int32) (string, error) {
	w, err := r.ReadWord()
	if err != nil {
		return "", err
	}
	n := int32(w)
	if w == longStringMarker {
		q, err := r.ReadQuad()
		if err != nil {
			return "", err
		}
		n = int32(q)
	}
	if n == 0 {
		return "", nil
	}
	if n < 0 {
		return "", ErrBufferEmpty // indefinido no original
	}
	if max < 0 || n < max {
		// O original falha antes de copiar; aqui, antes de alocar. Sem isso,
		// um tamanho de 2 GB declarado num pacote alocaria 2 GB.
		if rem, ok := r.(interface{ Remaining() int32 }); ok && n > rem.Remaining() {
			return "", ErrBufferEmpty
		}
		buf := make([]byte, n)
		if err := r.ReadBytes(buf); err != nil {
			return "", err
		}
		return cString(buf), nil
	}
	buf := make([]byte, max-1)
	if err := r.ReadBytes(buf); err != nil {
		return "", err
	}
	if err := r.Skip(n - max + 1); err != nil {
		return "", err
	}
	return cString(buf), nil
}

// WriteFlag escreve um booleano como byte 0/1.
//
// origin: TWriteStream::writeFlag @0x0804d460 (utils.c:199)
func WriteFlag(w Writer, b bool) error {
	var v byte
	if b {
		v = 1
	}
	return w.WriteByte(v)
}

// WriteString escreve um texto no formato de ReadString. Textos com 65.535
// bytes ou mais usam o marcador 0xFFFF e o tamanho em uint32. Como o
// original recebe uma string C, o texto termina no primeiro NUL.
//
// origin: TWriteStream::writeString @0x0804d580 (utils.c:230)
func WriteString(w Writer, s string) error {
	s = cString([]byte(s))
	n := len(s)
	if n > 0xFFFE {
		if err := w.WriteWord(longStringMarker); err != nil {
			return err
		}
		if err := w.WriteQuad(uint32(n)); err != nil {
			return err
		}
	} else if err := w.WriteWord(uint16(n)); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	return w.WriteBytes([]byte(s))
}

func cString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// ByteReader é o mínimo de um leitor: as implementações-base abaixo
// montam o resto a partir dele, como as classes do original que só
// sobrescrevem readByte.
type ByteReader interface{ ReadByte() (byte, error) }

// ByteWriter é o mínimo de um escritor.
type ByteWriter interface{ WriteByte(b byte) error }

// BaseReadWord lê um uint16 byte a byte. Diferente de ReadBuffer.ReadWord,
// consome o primeiro byte mesmo que o segundo falte.
//
// origin: TReadStream::readWord @0x0804d200 (utils.c:135)
func BaseReadWord(r ByteReader) (uint16, error) {
	lo, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	hi, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	return uint16(lo) | uint16(hi)<<8, nil
}

// BaseReadQuad lê um uint32 byte a byte.
//
// origin: TReadStream::readQuad @0x0804d250 (utils.c:145)
func BaseReadQuad(r ByteReader) (uint32, error) {
	var v uint32
	for i := 0; i < 4; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v |= uint32(b) << (8 * i)
	}
	return v, nil
}

// BaseReadBytes lê len(dst) bytes, um por vez.
//
// origin: TReadStream::readBytes @0x0804d3c0 (utils.c:182)
func BaseReadBytes(r ByteReader, dst []byte) error {
	for i := range dst {
		b, err := r.ReadByte()
		if err != nil {
			return err
		}
		dst[i] = b
	}
	return nil
}

// BaseWriteWord escreve um uint16 byte a byte.
//
// origin: TWriteStream::writeWord @0x0804d4a0 (utils.c:207)
func BaseWriteWord(w ByteWriter, v uint16) error {
	if err := w.WriteByte(byte(v)); err != nil {
		return err
	}
	return w.WriteByte(byte(v >> 8))
}

// BaseWriteQuad escreve um uint32 byte a byte.
//
// origin: TWriteStream::writeQuad @0x0804d500 (utils.c:216)
func BaseWriteQuad(w ByteWriter, v uint32) error {
	for i := 0; i < 4; i++ {
		if err := w.WriteByte(byte(v >> (8 * i))); err != nil {
			return err
		}
	}
	return nil
}

// BaseWriteBytes escreve src um byte por vez.
//
// origin: TWriteStream::writeBytes @0x0804d630 (utils.c:248)
func BaseWriteBytes(w ByteWriter, src []byte) error {
	for _, b := range src {
		if err := w.WriteByte(b); err != nil {
			return err
		}
	}
	return nil
}
