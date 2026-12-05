package stream

import "encoding/binary"

// ReadBuffer lê de um bloco de memória fixo (um pacote recebido, um
// arquivo já carregado).
//
// origin: TReadBuffer (utils.c), {vtable, Data, Size, Position}
type ReadBuffer struct {
	data []byte
	size int32
	pos  int32
}

// NewReadBuffer cria um leitor sobre data. O original recusava ponteiro
// nulo e tamanho negativo; em Go um slice vazio cobre os dois casos.
//
// origin: TReadBuffer::TReadBuffer @0x0804d6d0 (utils.c:265)
func NewReadBuffer(data []byte) *ReadBuffer {
	return &ReadBuffer{data: data, size: int32(len(data))}
}

// Position devolve quantos bytes já foram consumidos.
func (r *ReadBuffer) Position() int32 { return r.pos }

// Size devolve o tamanho total do buffer.
func (r *ReadBuffer) Size() int32 { return r.size }

// Remaining devolve quantos bytes faltam ler.
func (r *ReadBuffer) Remaining() int32 { return r.size - r.pos }

// ReadByte lê um byte.
//
// origin: TReadBuffer::readByte @0x0804d790 (utils.c:285)
func (r *ReadBuffer) ReadByte() (byte, error) {
	if r.pos > r.size-1 {
		return 0, ErrBufferEmpty
	}
	b := r.data[r.pos]
	r.pos++
	return b, nil
}

// ReadWord lê um uint16 little-endian; não consome nada se faltar byte.
//
// origin: TReadBuffer::readWord @0x0804d800 (utils.c:296)
func (r *ReadBuffer) ReadWord() (uint16, error) {
	if r.pos > r.size-2 {
		return 0, ErrBufferEmpty
	}
	v := binary.LittleEndian.Uint16(r.data[r.pos:])
	r.pos += 2
	return v, nil
}

// ReadQuad lê um uint32 little-endian.
//
// origin: TReadBuffer::readQuad @0x0804d880 (utils.c:307)
func (r *ReadBuffer) ReadQuad() (uint32, error) {
	if r.pos > r.size-4 {
		return 0, ErrBufferEmpty
	}
	v := binary.LittleEndian.Uint32(r.data[r.pos:])
	r.pos += 4
	return v, nil
}

// ReadBytes lê len(dst) bytes de uma vez.
//
// origin: TReadBuffer::readBytes @0x0804d910 (utils.c:318)
func (r *ReadBuffer) ReadBytes(dst []byte) error {
	n := int32(len(dst))
	if r.pos > r.size-n {
		return ErrBufferEmpty
	}
	copy(dst, r.data[r.pos:r.pos+n])
	r.pos += n
	return nil
}

// EOF informa se tudo foi consumido.
//
// origin: TReadBuffer::eof @0x0804d9c0 (utils.c:332)
func (r *ReadBuffer) EOF() bool { return r.pos >= r.size }

// Skip avança n bytes.
//
// QUIRK: n negativo recua sem verificação. Recuar antes do início é
// indefinido no original (lê fora do buffer); em Go, a leitura seguinte
// entra em pânico.
//
// origin: TReadBuffer::skip @0x0804d9e0 (utils.c:340)
func (r *ReadBuffer) Skip(n int32) error {
	if r.pos > r.size-n {
		return ErrBufferEmpty
	}
	r.pos += n
	return nil
}

// WriteBuffer escreve num bloco de memória fixo (um pacote a enviar).
//
// origin: TWriteBuffer (utils.c), {vtable, Data, Size, Position}
type WriteBuffer struct {
	data []byte
	size int32
	pos  int32
}

// NewWriteBuffer cria um escritor sobre buf (tamanho fixo len(buf)).
//
// origin: TWriteBuffer::TWriteBuffer @0x0804da50 (utils.c:354)
func NewWriteBuffer(buf []byte) *WriteBuffer {
	return &WriteBuffer{data: buf, size: int32(len(buf))}
}

// Position devolve quantos bytes já foram escritos.
func (w *WriteBuffer) Position() int32 { return w.pos }

// Bytes devolve o que foi escrito até agora.
func (w *WriteBuffer) Bytes() []byte { return w.data[:w.pos] }

// WriteByte escreve um byte.
//
// origin: TWriteBuffer::writeByte @0x0804db10 (utils.c:373)
func (w *WriteBuffer) WriteByte(b byte) error {
	if w.pos > w.size-1 {
		return ErrBufferFull
	}
	w.data[w.pos] = b
	w.pos++
	return nil
}

// WriteWord escreve um uint16 little-endian; nada é escrito se não couber.
//
// origin: TWriteBuffer::writeWord @0x0804db80 (utils.c:383)
func (w *WriteBuffer) WriteWord(v uint16) error {
	if w.pos > w.size-2 {
		return ErrBufferFull
	}
	binary.LittleEndian.PutUint16(w.data[w.pos:], v)
	w.pos += 2
	return nil
}

// WriteQuad escreve um uint32 little-endian.
//
// origin: TWriteBuffer::writeQuad @0x0804dc00 (utils.c:394)
func (w *WriteBuffer) WriteQuad(v uint32) error {
	if w.pos > w.size-4 {
		return ErrBufferFull
	}
	binary.LittleEndian.PutUint32(w.data[w.pos:], v)
	w.pos += 4
	return nil
}

// WriteBytes escreve src de uma vez.
//
// origin: TWriteBuffer::writeBytes @0x0804dca0 (utils.c:410)
func (w *WriteBuffer) WriteBytes(src []byte) error {
	n := int32(len(src))
	if w.pos > w.size-n {
		return ErrBufferFull
	}
	copy(w.data[w.pos:], src)
	w.pos += n
	return nil
}

// DynamicWriteBuffer é um WriteBuffer que dobra de tamanho quando enche.
//
// origin: TDynamicWriteBuffer (utils.c)
type DynamicWriteBuffer struct {
	data []byte
	size int32
	pos  int32
}

// NewDynamicWriteBuffer cria o buffer com o tamanho inicial dado.
//
// QUIRK: com tamanho inicial 0, dobrar não sai do zero e a primeira escrita
// fica em laço infinito, como no original. Com tamanho negativo o original
// lança std::bad_alloc; aqui make entra em pânico.
//
// origin: TDynamicWriteBuffer::TDynamicWriteBuffer @0x0804dd20 (utils.c:422)
func NewDynamicWriteBuffer(initial int32) *DynamicWriteBuffer {
	return &DynamicWriteBuffer{data: make([]byte, initial), size: initial}
}

// Position devolve quantos bytes já foram escritos.
func (w *DynamicWriteBuffer) Position() int32 { return w.pos }

// Reset volta a escrita ao começo, sem soltar a memória (o Position = 0
// direto do original, em reader.c).
func (w *DynamicWriteBuffer) Reset() { w.pos = 0 }

// Capacity devolve o tamanho alocado atual (o Size do original).
func (w *DynamicWriteBuffer) Capacity() int32 { return w.size }

// Bytes devolve o que foi escrito até agora.
func (w *DynamicWriteBuffer) Bytes() []byte { return w.data[:w.pos] }

// ensure dobra o buffer até caberem n bytes.
//
// origin: TDynamicWriteBuffer::resizeBuffer @0x0804de40 (utils.c:442)
func (w *DynamicWriteBuffer) ensure(n int32) {
	for w.pos > w.size-n {
		grown := make([]byte, w.size*2)
		copy(grown, w.data[:w.size])
		w.data, w.size = grown, w.size*2
	}
}

// WriteByte escreve um byte, crescendo se preciso. Nunca falha.
//
// origin: TDynamicWriteBuffer::writeByte @0x0804dea0 (utils.c:456)
func (w *DynamicWriteBuffer) WriteByte(b byte) error {
	w.ensure(1)
	w.data[w.pos] = b
	w.pos++
	return nil
}

// WriteWord escreve um uint16 little-endian, crescendo se preciso.
//
// origin: TDynamicWriteBuffer::writeWord @0x0804df50 (utils.c:466)
func (w *DynamicWriteBuffer) WriteWord(v uint16) error {
	w.ensure(2)
	binary.LittleEndian.PutUint16(w.data[w.pos:], v)
	w.pos += 2
	return nil
}

// WriteQuad escreve um uint32 little-endian, crescendo se preciso.
//
// origin: TDynamicWriteBuffer::writeQuad @0x0804e010 (utils.c:477)
func (w *DynamicWriteBuffer) WriteQuad(v uint32) error {
	w.ensure(4)
	binary.LittleEndian.PutUint32(w.data[w.pos:], v)
	w.pos += 4
	return nil
}

// WriteBytes escreve src, crescendo se preciso.
//
// origin: TDynamicWriteBuffer::writeBytes @0x0804e0e0 (utils.c:493)
func (w *DynamicWriteBuffer) WriteBytes(src []byte) error {
	n := int32(len(src))
	w.ensure(n)
	copy(w.data[w.pos:], src)
	w.pos += n
	return nil
}

// Verificação em tempo de compilação: os três implementam as interfaces.
var (
	_ Reader = (*ReadBuffer)(nil)
	_ Writer = (*WriteBuffer)(nil)
	_ Writer = (*DynamicWriteBuffer)(nil)
)
