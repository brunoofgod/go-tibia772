// Package stringtable: tabela de strings dinâmicas do original, em que
// objetos do jogo guardam textos variáveis (escritos por jogadores, por
// exemplo) por meio de um número.
//
// Módulo game, camada domain (1: entidades e regras puras; sem I/O e sem goroutines).
//
// Origem no binário original: strings.c (AddDynamicString, GetDynamicString,
// DeleteDynamicString, CleanupDynamicStrings).
// O mapeamento função a função está em specs/inventory/tracking.csv.
package stringtable

import "fmt"

// Layout de um bloco, igual ao TDynamicStringTableBlock (33.548 bytes).
const (
	entriesPerBlock = 256
	blockTextSize   = 0x8000 // 32 KB de texto por bloco
	// MaxLength é o maior texto aceito por Add.
	MaxLength = blockTextSize - 1
)

// Estados de uma entrada (EntryType do original).
const (
	entryFree    = 0
	entryUsed    = 1
	entryDeleted = 2 // apagada, mas o texto só sai na próxima Cleanup
)

type block struct {
	freeEntries     int32
	totalTextLength int32
	dirty           bool
	entryType       [entriesPerBlock]uint8
	stringOffset    [entriesPerBlock]uint16
	text            [blockTextSize]byte
}

// Dynamic é a tabela de strings dinâmicas.
//
// Um texto é identificado por um número de 32 bits:
// (índice do bloco << 8) + entrada + 1. Zero significa "sem texto". A
// reprodução é byte a byte (blocos de 256 entradas e 32 KB, apagar só
// marca e Cleanup compacta), para que a sequência de números atribuídos
// seja a mesma do original.
//
// Pertence ao goroutine do game loop; não é segura para uso concorrente.
//
// origin: DynamicStringTable (strings.c:34), list<TDynamicStringTableBlock>
type Dynamic struct {
	blocks []*block
}

// Erros do original, com o mesmo texto do log de 2006.
type (
	// TooLongError: texto com mais de MaxLength bytes.
	TooLongError struct{ Length int }
	// BlockNotFoundError: número aponta para um bloco que não existe.
	BlockNotFoundError struct {
		Op     string
		Number uint32
	}
	// EntryNotFoundError: número aponta para uma entrada livre ou apagada.
	EntryNotFoundError struct {
		Op     string
		Number uint32
	}
)

// ErrNoFreeSlot: nenhuma entrada livre no bloco escolhido. Só acontece com
// estado inconsistente; mantido por fidelidade.
var ErrNoFreeSlot = errorString("AddDynamicString: Keinen freien Platz gefunden.\n")

// ErrMissingTerminator: texto sem terminador durante a compactação. Só
// acontece com memória corrompida; mantido por fidelidade.
var ErrMissingTerminator = errorString("CleanupDynamicStrings: Stringende fehlt\n")

type errorString string

func (e errorString) Error() string { return string(e) }

func (e TooLongError) Error() string {
	return fmt.Sprintf("AddDynamicString: String zu lang (%d)\n", e.Length)
}

func (e BlockNotFoundError) Error() string {
	return fmt.Sprintf("%s: Block f\xfcr String %d existiert nicht\n", e.Op, e.Number)
}

func (e EntryNotFoundError) Error() string {
	return fmt.Sprintf("%s: Eintrag f\xfcr String %d existiert nicht\n", e.Op, e.Number)
}

// Add guarda s e devolve o número dele. Texto vazio devolve 0, sem erro.
//
// Escolhe o primeiro bloco com entrada livre e espaço estritamente maior
// que len(s)+1; se não houver, cria um bloco novo no fim.
//
// origin: AddDynamicString @0x08051a20 (strings.c:77)
func (t *Dynamic) Add(s string) (uint32, error) {
	n := len(s)
	if n > MaxLength {
		return 0, TooLongError{n}
	}
	if n == 0 {
		return 0, nil
	}
	index := 0
	var b *block
	for ; index < len(t.blocks); index++ {
		c := t.blocks[index]
		if c.freeEntries > 0 && blockTextSize-c.totalTextLength > int32(n+1) {
			b = c
			break
		}
	}
	if b == nil {
		b = &block{freeEntries: entriesPerBlock}
		t.blocks = append(t.blocks, b)
		index = len(t.blocks) - 1
	}
	slot := -1
	for i := range b.entryType {
		if b.entryType[i] == entryFree {
			slot = i
			break
		}
	}
	if slot < 0 {
		return 0, ErrNoFreeSlot
	}
	b.entryType[slot] = entryUsed
	b.freeEntries--
	b.stringOffset[slot] = uint16(b.totalTextLength)
	copy(b.text[b.totalTextLength:], s)
	b.text[b.totalTextLength+int32(n)] = 0
	b.totalTextLength += int32(n + 1)
	return uint32(index)<<8 + uint32(slot) + 1, nil
}

// locate acha o bloco e a entrada de um número (já diferente de zero).
func (t *Dynamic) locate(op string, number uint32) (*block, int, error) {
	idx := (number - 1) >> 8
	slot := int((number - 1) & 0xFF)
	if uint64(idx) >= uint64(len(t.blocks)) {
		return nil, 0, BlockNotFoundError{op, number}
	}
	b := t.blocks[idx]
	if b.entryType[slot] != entryUsed {
		return nil, 0, EntryNotFoundError{op, number}
	}
	return b, slot, nil
}

// Get devolve o texto de um número. O número 0 devolve "" sem erro.
//
// origin: GetDynamicString @0x08051be0 (strings.c:124)
func (t *Dynamic) Get(number uint32) (string, error) {
	if number == 0 {
		return "", nil
	}
	b, slot, err := t.locate("GetDynamicString", number)
	if err != nil {
		return "", err
	}
	off := int(b.stringOffset[slot])
	end := off
	for end < blockTextSize && b.text[end] != 0 {
		end++
	}
	return string(b.text[off:end]), nil
}

// Delete marca o texto como apagado. O espaço e a entrada só são
// liberados na próxima Cleanup. O número 0 é ignorado.
//
// origin: DeleteDynamicString @0x08051c80 (strings.c:151)
func (t *Dynamic) Delete(number uint32) error {
	if number == 0 {
		return nil
	}
	b, slot, err := t.locate("DeleteDynamicString", number)
	if err != nil {
		return err
	}
	b.entryType[slot] = entryDeleted
	b.dirty = true
	return nil
}

// Cleanup compacta os blocos com textos apagados e libera as entradas.
// Devolve os erros de terminador ausente (um por texto afetado), que o
// original registrava no log e pulava.
//
// origin: CleanupDynamicStrings @0x08051d10 (strings.c:182)
func (t *Dynamic) Cleanup() []error {
	var errs []error
	for _, b := range t.blocks {
		if !b.dirty {
			continue
		}
		for i := range b.entryType {
			if b.entryType[i] != entryDeleted {
				continue
			}
			off := int32(b.stringOffset[i])
			length := int32(1) // strlen + 1
			for int(off+length-1) < blockTextSize && b.text[off+length-1] != 0 {
				length++
			}
			b.totalTextLength -= length
			b.entryType[i] = entryFree
			if off+length > blockTextSize {
				errs = append(errs, ErrMissingTerminator)
				continue
			}
			if rest := blockTextSize - off - length; rest > 0 {
				copy(b.text[off:], b.text[off+length:])
			}
			b.freeEntries++
			for j := range b.entryType {
				if b.entryType[j] != entryFree && int32(b.stringOffset[j]) > off {
					b.stringOffset[j] -= uint16(length)
				}
			}
		}
		b.dirty = false
	}
	return errs
}
