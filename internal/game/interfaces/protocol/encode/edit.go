package encode

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// A tela de novo e o texto para editar ou ler (sending.c, fatia 3c).

// EditEnv é o mundo de SendEditText.
type EditEnv interface {
	Exists(obj world.Object) bool
	Type(obj world.Object) item.ObjectType
	Attribute(obj world.Object, a item.InstanceAttribute) uint32
	Text(n uint32) (string, bool)     // GetDynamicString (false: NULL)
	Player(s Sink) *creature.Creature // TConnection::GetPlayer (nil: nenhum)
	Spellbook(id uint32) string       // GetSpellbook
}

// RefreshEnv é o mundo de SendRefresh: o mapa, a luz e o jogador.
type RefreshEnv interface {
	MapEnv
	PlayerEnv
	Ambiente() (brightness, color int32) // GetAmbiente
}

const spellbookInformation = 4 // INFORMATIONTYPE do livro de feitiços

// SendEditText abre o texto de obj no cliente: o objeto, o tipo (ou o
// disfarce), o tamanho máximo (o de escrever menos 1; o do livro de
// feitiços e o dos que só se leem, o do texto), o texto e quem o escreveu.
// Sem tamanho ou sem texto, vão dois textos vazios.
// QUIRK: o objeto que não existe e o livro sem jogador deixam o pacote
// começado, sem FinishSendData.
//
// origin: SendEditText @0x080d15c0 (sending.c)
func (e *Encoder) SendEditText(s Sink, obj world.Object, env EditEnv) {
	if !s.Begin() {
		return
	}
	s.Byte(0x96)
	if !env.Exists(obj) {
		e.errorf("SendEditText: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	s.Quad(uint32(obj))
	t := env.Type(obj)
	id := uint16(t.ID())
	if t.HasFlag(item.FlagDisguise) {
		id = uint16(t.Attribute(item.AttrDisguiseTarget))
	}
	s.Word(id)
	var maxLength uint16
	var text, editor string
	var hasText, hasEditor bool
	switch {
	case t.HasFlag(item.FlagWrite) || t.HasFlag(item.FlagWriteOnce):
		attr := item.AttrMaxLength
		if !t.HasFlag(item.FlagWrite) {
			attr = item.AttrMaxLengthOnce
		}
		maxLength = uint16(t.Attribute(attr) - 1)
		text, hasText = env.Text(env.Attribute(obj, item.InstanceTextString))
		editor, hasEditor = env.Text(env.Attribute(obj, item.InstanceEditor))
	case t.HasFlag(item.FlagInformation) && t.Attribute(item.AttrInformationType) == spellbookInformation:
		p := env.Player(s)
		if p == nil {
			e.errorf("SendEditText: Zu dieser Verbindung geh\xf6rt kein Spieler.\n")
			return
		}
		text, hasText = env.Spellbook(p.ID), true
		maxLength = uint16(len(text))
	default:
		text, hasText = env.Text(env.Attribute(obj, item.InstanceTextString))
		editor, hasEditor = env.Text(env.Attribute(obj, item.InstanceEditor))
		if hasText {
			maxLength = uint16(len(text))
		}
	}
	s.Word(maxLength)
	if hasText && maxLength != 0 {
		sendString(s, text)
		if hasEditor {
			sendString(s, editor)
		} else {
			s.Word(0)
		}
	} else {
		s.Word(0)
		s.Word(0)
	}
	s.Finish()
}

// SendRefresh manda tudo de novo: a tela, a luz (o pacote de
// SendAmbiente), os dados e as habilidades do jogador.
//
// origin: SendRefresh @0x080cd690 (sending.c)
func (e *Encoder) SendRefresh(v Viewer, env RefreshEnv) {
	e.SendFullScreen(v, env)
	if v.Begin() {
		v.Byte(0x82)
		brightness, color := env.Ambiente()
		v.Byte(byte(brightness))
		v.Byte(byte(color))
		v.Finish()
	}
	e.SendPlayerData(v, env)
	e.SendPlayerSkills(v, env)
}
