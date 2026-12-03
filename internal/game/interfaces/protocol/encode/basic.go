package encode

import "fmt"

// Os pacotes simples do protocolo 7.72 (sending.c, fatia 1): o ping, os
// efeitos, as mensagens e as falas, os canais e os pedidos aos
// gamemasters, a lista de amigos e os pacotes que só fecham algo.

// Sink é o buffer de saída de uma conexão (o TConnection do original):
// Begin começa um pacote (falso: não manda nada), os outros escrevem (o que
// não cabe marca o estouro) e Finish confirma.
type Sink interface {
	Begin() bool
	Byte(v byte)
	Word(v uint16)
	Quad(v uint32)
	Text(s string) // SendText: os bytes de s, sem o tamanho
	Finish()
}

// Log é o error do original.
type Log interface{ Error(text string) }

// Encoder escreve os pacotes. Skip é a contagem de campos vazios ainda não
// escrita (-1: nenhuma), que SkipFlush descarrega.
//
// origin: Skip (sending.c), inicialmente -1
type Encoder struct {
	Log  Log
	Skip int32
}

// NewEncoder é o Encoder do começo do jogo.
func NewEncoder(log Log) *Encoder { return &Encoder{Log: log, Skip: -1} }

func (e *Encoder) errorf(format string, args ...any) { e.Log.Error(fmt.Sprintf(format, args...)) }

const (
	maxMessage  = 0x1000 - 1 // o buffer de vsnprintf de SendMessage
	maxEditList = 4000
	skipMark    = 0xff
	skipChunk   = 0x100
)

// sendString escreve o tamanho (2 bytes) e o texto (o SendString inline do
// original).
func sendString(s Sink, text string) {
	s.Word(uint16(len(text)))
	if len(text) > 0 {
		s.Text(text)
	}
}

// SkipFlush descarrega a contagem de campos vazios: pares 0xff 0xff de 256
// em 256 e depois a contagem e 0xff.
//
// origin: SkipFlush @0x080cc250 (sending.c)
func (e *Encoder) SkipFlush(s Sink) {
	for e.Skip != -1 {
		if e.Skip >= skipChunk {
			s.Byte(skipMark)
			s.Byte(skipMark)
			e.Skip -= skipChunk
			continue
		}
		s.Byte(byte(e.Skip))
		s.Byte(skipMark)
		e.Skip = -1
	}
}

// simple manda um pacote de um byte só.
func simple(s Sink, op byte) {
	if !s.Begin() {
		return
	}
	s.Byte(op)
	s.Finish()
}

// SendPing manda o ping.
//
// origin: SendPing @0x080cdb90 (sending.c)
func SendPing(s Sink) { simple(s, 0x1e) }

// SendCloseContainer fecha a janela de container.
//
// origin: SendCloseContainer @0x080ce710 (sending.c)
func SendCloseContainer(s Sink, window int32) {
	if !s.Begin() {
		return
	}
	s.Byte(0x6f)
	s.Byte(byte(window))
	s.Finish()
}

// SendDeleteInventory esvazia a posição do inventário.
//
// origin: SendDeleteInventory @0x080cfbd0 (sending.c)
func SendDeleteInventory(s Sink, pos int32) {
	if !s.Begin() {
		return
	}
	s.Byte(0x79)
	s.Byte(byte(pos))
	s.Finish()
}

// SendCloseTrade fecha a troca.
//
// origin: SendCloseTrade @0x080d01b0 (sending.c)
func SendCloseTrade(s Sink) { simple(s, 0x7f) }

// SendGraphicalEffect manda o efeito no campo.
//
// origin: SendGraphicalEffect @0x080d0c60 (sending.c)
func SendGraphicalEffect(s Sink, x, y, z, effect int32) {
	if !s.Begin() {
		return
	}
	s.Byte(0x83)
	s.Word(uint16(x))
	s.Word(uint16(y))
	s.Byte(byte(z))
	s.Byte(byte(effect))
	s.Finish()
}

// SendTextualEffect manda o texto animado no campo.
//
// origin: SendTextualEffect @0x080d0e50 (sending.c)
func (e *Encoder) SendTextualEffect(s Sink, x, y, z, color int32, text string) {
	if text == "" {
		e.errorf("SendTextualEffect: Text ist leer.\n")
		return
	}
	if !s.Begin() {
		return
	}
	s.Byte(0x84)
	s.Word(uint16(x))
	s.Word(uint16(y))
	s.Byte(byte(z))
	s.Byte(byte(color))
	sendString(s, text)
	s.Finish()
}

// SendMissileEffect manda o projétil de um campo a outro.
//
// origin: SendMissileEffect @0x080d1130 (sending.c)
func SendMissileEffect(s Sink, fx, fy, fz, tx, ty, tz, kind int32) {
	if !s.Begin() {
		return
	}
	s.Byte(0x85)
	s.Word(uint16(fx))
	s.Word(uint16(fy))
	s.Byte(byte(fz))
	s.Word(uint16(tx))
	s.Word(uint16(ty))
	s.Byte(byte(tz))
	s.Byte(byte(kind))
	s.Finish()
}

// SendMarkCreature marca a criatura com a cor.
//
// origin: SendMarkCreature @0x080d1450 (sending.c)
func SendMarkCreature(s Sink, id uint32, color int32) {
	if !s.Begin() {
		return
	}
	s.Byte(0x86)
	s.Quad(id)
	s.Byte(byte(color))
	s.Finish()
}

// SendEditList abre a lista para edição (as listas das casas).
//
// QUIRK: o texto longo demais é o erro depois do cabeçalho escrito e sem
// Finish: os bytes ficam no anel além do confirmado.
//
// origin: SendEditList @0x080d1d80 (sending.c)
func (e *Encoder) SendEditList(s Sink, kind uint8, id uint32, text string) {
	if !s.Begin() {
		return
	}
	s.Byte(0x97)
	s.Byte(kind)
	s.Quad(id)
	if len(text) > maxEditList {
		e.errorf("SendEditList: Text ist zu lang.\n")
		return
	}
	sendString(s, text)
	s.Finish()
}

// SendPlayerState manda os ícones de estado do jogador.
//
// origin: SendPlayerState @0x080d3f30 (sending.c)
func SendPlayerState(s Sink, state uint8) {
	if !s.Begin() {
		return
	}
	s.Byte(0xa2)
	s.Byte(state)
	s.Finish()
}

// SendClearTarget cancela o alvo do jogador.
//
// origin: SendClearTarget @0x080d2c50 (sending.c)
func SendClearTarget(s Sink) { simple(s, 0xa3) }

// SendMessage manda a mensagem do modo (de 18 a 23); o texto é o do
// vsnprintf do original, cortado em 4.095 bytes.
//
// origin: SendMessage @0x080d4000 (sending.c)
func (e *Encoder) SendMessage(s Sink, mode int32, text string) {
	if mode < 18 || mode > 23 {
		e.errorf("SendMessage: Ung\xfcltiger Modus %d.\n", mode)
		return
	}
	if !s.Begin() {
		return
	}
	if len(text) > maxMessage {
		text = text[:maxMessage]
	}
	s.Byte(0xb4)
	s.Byte(byte(mode))
	sendString(s, text)
	s.Finish()
}

// talk escreve o começo comum das falas: o número da fala, o nome e o
// modo.
func talk(s Sink, statement uint32, sender string, mode int32) {
	s.Byte(0xaa)
	s.Quad(statement)
	sendString(s, sender)
	s.Byte(byte(mode))
}

// SendTalk manda uma fala sem lugar nem canal (os modos 4, 6, 7, 8, 9 e
// 11); o modo 6 leva data.
//
// origin: SendTalk(TConnection*, unsigned long, char*, int, char*, int) @0x080d4290 (sending.c)
func (e *Encoder) SendTalk(s Sink, statement uint32, sender string, mode int32, text string, data int32) {
	switch mode {
	case 4, 6, 7, 8, 9, 11:
	default:
		e.errorf("SendTalk (-): Ung\xfcltiger Modus %d.\n", mode)
		return
	}
	if !s.Begin() {
		return
	}
	talk(s, statement, sender, mode)
	if mode == 6 {
		s.Quad(uint32(data))
	}
	sendString(s, text)
	s.Finish()
}

// SendTalkChannel manda uma fala num canal (os modos 5, 10, 12 e 14); no
// 14 o nome vai vazio.
//
// origin: SendTalk(TConnection*, unsigned long, char*, int, int, char*) @0x080d46d0 (sending.c)
func (e *Encoder) SendTalkChannel(s Sink, statement uint32, sender string, mode, channel int32, text string) {
	switch mode {
	case 5, 10, 12, 14:
	default:
		e.errorf("SendTalk (C): Ung\xfcltiger Modus %d.\n", mode)
		return
	}
	if !s.Begin() {
		return
	}
	if mode == 14 {
		sender = ""
	}
	talk(s, statement, sender, mode)
	s.Word(uint16(channel))
	sendString(s, text)
	s.Finish()
}

// SendTalkPosition manda uma fala num lugar (os modos 1, 2, 3, 16 e 17).
//
// origin: SendTalk(TConnection*, unsigned long, char*, int, int, int, int, char*) @0x080d4b70 (sending.c)
func (e *Encoder) SendTalkPosition(s Sink, statement uint32, sender string, mode, x, y, z int32, text string) {
	switch mode {
	case 1, 2, 3, 16, 17:
	default:
		e.errorf("SendTalk: Ung\xfcltiger Modus %d.\n", mode)
		return
	}
	if !s.Begin() {
		return
	}
	talk(s, statement, sender, mode)
	s.Word(uint16(x))
	s.Word(uint16(y))
	s.Byte(byte(z))
	sendString(s, text)
	s.Finish()
}

// nameOnly manda um pacote com um nome.
func nameOnly(s Sink, op byte, name string) {
	if !s.Begin() {
		return
	}
	s.Byte(op)
	sendString(s, name)
	s.Finish()
}

// SendPrivateChannel abre a conversa particular com name.
//
// origin: SendPrivateChannel @0x080d5640 (sending.c)
func SendPrivateChannel(s Sink, name string) { nameOnly(s, 0xad, name) }

// SendOpenRequestQueue abre o canal dos pedidos (o canal 3).
//
// origin: SendOpenRequestQueue @0x080d5790 (sending.c)
func SendOpenRequestQueue(s Sink) {
	if !s.Begin() {
		return
	}
	s.Byte(0xae)
	s.Word(3)
	s.Finish()
}

// SendDeleteRequest tira o pedido de name da fila.
//
// origin: SendDeleteRequest @0x080d5870 (sending.c)
func SendDeleteRequest(s Sink, name string) { nameOnly(s, 0xaf, name) }

// SendFinishRequest encerra o pedido de name.
//
// origin: SendFinishRequest @0x080d59c0 (sending.c)
func SendFinishRequest(s Sink, name string) { nameOnly(s, 0xb0, name) }

// SendCloseRequest fecha o pedido do jogador.
//
// origin: SendCloseRequest @0x080d5b10 (sending.c)
func SendCloseRequest(s Sink) { simple(s, 0xb1) }

// SendCloseChannel fecha o canal.
//
// origin: SendCloseChannel @0x080d5da0 (sending.c)
func SendCloseChannel(s Sink, channel int32) {
	if !s.Begin() {
		return
	}
	s.Byte(0xb3)
	s.Word(uint16(channel))
	s.Finish()
}

// SendBuddyData põe um amigo na lista.
//
// origin: SendBuddyData @0x080d6170 (sending.c)
func SendBuddyData(s Sink, id uint32, name string, online bool) {
	if !s.Begin() {
		return
	}
	s.Byte(0xd2)
	s.Quad(id)
	sendString(s, name)
	s.Byte(b01(online))
	s.Finish()
}

// SendBuddyStatus avisa que o amigo entrou (0xd3) ou saiu (0xd4).
//
// origin: SendBuddyStatus @0x080d63b0 (sending.c)
func SendBuddyStatus(s Sink, id uint32, online bool) {
	if !s.Begin() {
		return
	}
	op := byte(0xd4)
	if online {
		op = 0xd3
	}
	s.Byte(op)
	s.Quad(id)
	s.Finish()
}

func b01(v bool) byte {
	if v {
		return 1
	}
	return 0
}
