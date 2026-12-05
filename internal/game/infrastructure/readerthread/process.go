package readerthread

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objectscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// O processamento das ordens, as respostas, o início e o fim da thread de
// leitura (reader.c, fatia 2).

const (
	helpBufferSize = 0x10000 // o HelpBuffer
	slotRetrySecs  = 1       // a espera pelo slot travado: DelayThread(1, 0)
)

// ThreadSystem são as threads (o id 0 é a falha).
type ThreadSystem interface {
	StartThread() uint32 // ReaderThreadLoop
	JoinThread(id uint32)
}

// Reader é a thread de leitura: as filas, o que carrega os setores e os
// personagens, e a thread.
//
// origin: HelpBuffer, ReaderThread (reader.c)
type Reader struct {
	Queues *Queues
	// os setores: o ORIGMAPPATH, o FileExists, o léxico e os tipos
	OrigPath   string
	FileExists func(path string) bool
	Script     script.Env
	Types      *item.Catalog
	Help       *stream.DynamicWriteBuffer
	// os personagens: o pool e o pid da thread do jogo
	Pool       *player.Pool
	GameThread func() int32
	System     ThreadSystem
	Thread     uint32
}

// NewHelpBuffer é o buffer dos setores carregados (o HelpBuffer estático).
//
// origin: __static_initialization_and_destruction_0 @0x080df190 (reader.c)
func NewHelpBuffer() *stream.DynamicWriteBuffer { return stream.NewDynamicWriteBuffer(helpBufferSize) }

// ProcessLoadSectorOrder lê o setor do mapa original (só os campos
// renováveis, com a coordenada, ficam no buffer) e devolve os dados; sem o
// arquivo, nada; o erro de leitura é o erro e nada volta.
//
// origin: ProcessLoadSectorOrder @0x080df8a0 (reader.c)
func (rd *Reader) ProcessLoadSectorOrder(x, y, z int32) {
	name := fmt.Sprintf("%s/%04d-%04d-%02d.sec", rd.OrigPath, uint32(x), uint32(y), uint32(z))
	if !rd.FileExists(name) {
		return
	}
	r := script.NewReader(rd.Script)
	b := rd.Help
	done := false
	err := script.Catch(func() {
		r.Open(name)
		refresh := false
		fx, fy := int32(-1), int32(-1)
		b.Reset()
		for {
			r.NextToken()
			switch r.Token() {
			case script.EndOfFile:
				r.Close()
				done = true
				return
			case script.Bytes:
				p := r.GetBytesequence()
				fx, fy = int32(p[0]), int32(p[1])
				r.ReadSymbol(':')
				refresh = false
			case script.Identifier:
				if fx == -1 {
					r.Fail("coordinate expected")
				}
				if r.GetIdentifier() == "refresh" {
					refresh = true
				}
				if r.GetIdentifier() == "content" {
					r.ReadSymbol('=')
					if refresh {
						_ = b.WriteByte(byte(fx))
						_ = b.WriteByte(byte(fy))
					}
					objectscript.Read(r, b, !refresh, rd.Types)
				}
			}
		}
	})
	r.Destroy()
	var se *script.Error
	if errors.As(err, &se) {
		rd.Queues.errorf("ProcessLoadSectorOrder: Fehler beim Laden der Datei (%s).\n", se.Msg)
		return
	}
	if done && b.Position() != 0 {
		data := append([]byte(nil), b.Bytes()...)
		rd.Queues.InsertReply(ReplySector, x, y, z, data, int32(len(data)))
	}
}

// ProcessLoadCharacterOrder carrega os dados do personagem no pool: o slot
// travado por esta thread fica seguro e solto, e a resposta avisa o jogo;
// travado pela thread do jogo, nada; por outra, espera e tenta de novo.
//
// origin: ProcessLoadCharacterOrder @0x080dfc10 (reader.c)
func (rd *Reader) ProcessLoadCharacterOrder(id uint32) {
	p := rd.Pool
	for {
		d := p.Assign(id, true)
		if d == nil {
			rd.Queues.errorf("ProcessLoadCharacterOrder: Kann keinen Slot f\xfcr Spielerdaten zuweisen.\n")
			return
		}
		switch d.Locked {
		case p.Thread():
			p.IncreaseSticky(d)
			p.Release(d)
			rd.Queues.InsertReply(ReplyCharacter, 0, 0, 0, nil, int32(id))
			return
		case rd.GameThread():
			return
		}
		p.DecreaseSticky(d)
		rd.Queues.Delay(slotRetrySecs, 0)
	}
}

// ReaderThreadLoop processa as ordens até a do fim.
//
// origin: ReaderThreadLoop @0x080dfd50 (reader.c)
func (rd *Reader) ReaderThreadLoop() {
	for {
		o := rd.Queues.GetOrder()
		switch o.Type {
		case OrderTerminate:
			return
		case OrderLoadSector:
			rd.ProcessLoadSectorOrder(o.X, o.Y, o.Z)
		case OrderLoadCharacter:
			rd.ProcessLoadCharacterOrder(o.CharacterID)
		default:
			rd.Queues.errorf("ReaderThreadLoop: Unbekanntes Kommando %d.\n", o.Type)
		}
	}
}

// SectorFunc recebe o setor carregado: as coordenadas, os dados e o
// tamanho.
type SectorFunc func(x, y, z int32, data []byte, size int32)

// CharacterFunc recebe os dados do personagem carregado.
type CharacterFunc func(d *player.Data)

// ProcessSectorReply entrega o setor.
//
// origin: ProcessSectorReply @0x080dfe30 (reader.c)
func (rd *Reader) ProcessSectorReply(fn SectorFunc, x, y, z int32, data []byte, size int32) {
	fn(x, y, z, data, size)
}

// ProcessCharacterReply entrega os dados do personagem, se o slot ainda é
// dele (e solta o slot); senão só tira a segurança.
//
// origin: ProcessCharacterReply @0x080dfe80 (reader.c)
func (rd *Reader) ProcessCharacterReply(fn CharacterFunc, id uint32) {
	p := rd.Pool
	d := p.Attach(id, true)
	if d == nil {
		p.DecreaseStickyID(id)
		return
	}
	fn(d)
	p.DecreaseSticky(d)
	p.Release(d)
}

// ProcessReaderThreadReplies processa todas as respostas na fila.
//
// origin: ProcessReaderThreadReplies @0x080dfef0 (reader.c)
func (rd *Reader) ProcessReaderThreadReplies(sector SectorFunc, character CharacterFunc) {
	for {
		r, ok := rd.Queues.GetReply()
		if !ok {
			return
		}
		switch r.Type {
		case ReplySector:
			rd.ProcessSectorReply(sector, r.X, r.Y, r.Z, r.Data, r.Size)
		case ReplyCharacter:
			rd.ProcessCharacterReply(character, uint32(r.Size))
		default:
			rd.Queues.errorf("ProcessReaderThreadReplies: Unbekannte R\xfcckmeldung %d.\n", r.Type)
		}
	}
}

// InitReader esvazia as filas e liga a thread (a falha é o erro: a
// exceção do original).
//
// origin: InitReader @0x080e0030 (reader.c)
func (rd *Reader) InitReader() error {
	rd.Queues.InitReaderBuffers()
	rd.Thread = rd.System.StartThread()
	if rd.Thread == 0 {
		return errors.New("cannot start reader thread")
	}
	return nil
}

// ExitReader manda a ordem do fim e espera a thread.
//
// origin: ExitReader @0x080e00c0 (reader.c)
func (rd *Reader) ExitReader() {
	if rd.Thread == 0 {
		return
	}
	rd.Queues.TerminateReaderOrder()
	rd.System.JoinThread(rd.Thread)
	rd.Thread = 0
}
