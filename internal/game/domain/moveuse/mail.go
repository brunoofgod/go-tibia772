package moveuse

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	pl "github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Depots e cartas (moveuse.c): abrir e fechar o depot de um jogador, mandar
// uma carta ou um pacote (para o depot aberto do destinatário ou para a
// fila de cartas guardadas) e entregar as cartas guardadas.

// MailEnv é o mundo dos depots e das cartas.
type MailEnv interface {
	ObjectEnv
	Catalog() *item.Catalog
	CreatureByID(id uint32) *creature.Creature // GetCreature(unsigned long)
	Player(c *creature.Creature) *pl.Player    // o TPlayer de um jogador
	FirstContainerObject(con world.Object) world.Object
	Text(handle uint32) *string // GetDynamicString (NULL é nil)
	Log(file, text string)
	Print(level int32, text string)
	SendMessage(p *creature.Creature, mode int32, text string)
	CheckRight(id uint32, right int32) bool
	CountObjects(obj world.Object) int32 // CountObjects(Object): obj e tudo dentro
	DepotSize(nr int32, premium bool) int32
	DepotNumber(town string) int32
	LoadDepot(d *pl.Data, nr int32, con world.Object) error
	SaveDepot(d *pl.Data, nr int32, con world.Object) error
	SaveObjects(obj world.Object, w stream.Writer, single bool) error
	// IdentifyPlayer devolve o jogador e o código (0: achou).
	IdentifyPlayer(name string, exact, ignoreGM bool) (*creature.Creature, int)
	CharacterID(name string) uint32 // GetCharacterID (0: nenhum)
	LoadCharacterOrder(id uint32)
	Thread() int32 // getpid
}

const (
	talkDepot      = 0x15  // o modo de SendMessage do conteúdo do depot
	mailBufferSize = 0x400 // o buffer inicial da carta guardada
	maxMailLine    = 256   // cada linha do endereço
	maxMailName    = 29
)

// resultOf é o RESULT de um erro: LoadDepotBox, SaveDepotBox e SendMail
// têm throw(RESULT), e outra exceção derruba o servidor (std::unexpected;
// aqui, o panic).
func resultOf(fn string, err error) result.Result {
	var r result.Result
	if !errors.As(err, &r) {
		panic(fmt.Sprintf("%s: Exception %v (std::unexpected)", fn, err))
	}
	return r
}

// depotCheck confere a criatura e o container de LoadDepotBox e
// SaveDepotBox; nil é o erro (já registrado).
func depotCheck(fn string, id uint32, con world.Object, env MailEnv) *creature.Creature {
	c := env.CreatureByID(id)
	switch {
	case c == nil:
		env.Error(fmt.Sprintf("moveuse::%s: Kreatur nicht gefunden.\n", fn))
	case !env.Exists(con):
		env.Error(fmt.Sprintf("moveuse::%s: \xdcbergebener Container existiert nicht.\n", fn))
	case !env.Type(con).HasFlag(item.FlagContainer):
		env.Error(fmt.Sprintf("moveuse::%s: \xdcbergebenes Objekt ist kein Container.\n", fn))
	case c.Type != creature.TypePlayer:
		env.Error(fmt.Sprintf("moveuse::%s: Kreatur ist kein Spieler.\n", fn))
	default:
		return c
	}
	return nil
}

// LoadDepotBox abre o depot nr do jogador id em con: os objetos do depot,
// o espaço livre e as mensagens. O RESULT de LoadDepot sobe.
//
// origin: LoadDepotBox @0x080746f0 (moveuse.c)
func LoadDepotBox(id uint32, nr int32, con world.Object, env MailEnv) result.Result {
	c := depotCheck("LoadDepotBox", id, con, env)
	if c == nil {
		return result.NoError
	}
	p := env.Player(c)
	if err := env.LoadDepot(p.Data, nr, con); err != nil {
		return resultOf("LoadDepotBox", err)
	}
	p.Depot, p.DepotNr = con, nr
	n := env.CountObjects(con) - 1 // sem o próprio container
	p.DepotSpace = env.DepotSize(nr, env.CheckRight(c.ID, int32(pl.RightPremiumAccount))) - n
	env.Print(3, fmt.Sprintf("Depot von %s hat %d freie Pl\xe4tze.\n", c.Name, p.DepotSpace))
	plural := "s"
	if n == 1 {
		plural = ""
	}
	env.SendMessage(c, talkDepot, fmt.Sprintf("Your depot contains %d item%s.", n, plural))
	if p.DepotSpace < 0 {
		env.SendMessage(c, talkInfo, "Your depot is full. Remove surplus items before storing new ones.")
	}
	return result.NoError
}

// SaveDepotBox grava o depot nr do jogador id e esvazia con. O RESULT de
// SaveDepot e de Delete sobe.
//
// origin: SaveDepotBox @0x080748b0 (moveuse.c)
func SaveDepotBox(id uint32, nr int32, con world.Object, env MailEnv) result.Result {
	c := depotCheck("SaveDepotBox", id, con, env)
	if c == nil {
		return result.NoError
	}
	p := env.Player(c)
	n := env.CountObjects(con) - 1
	env.Log("game", fmt.Sprintf("Speichere Depot %d von %s ... Depotgr\xf6\xdfe: %d.\n", nr, c.Name, n))
	env.Print(3, fmt.Sprintf("Depot von %s: berechnete freie Pl\xe4tze %d, tats\xe4chliche Objekte %d.\n",
		c.Name, p.DepotSpace, n))
	if err := env.SaveDepot(p.Data, nr, con); err != nil {
		return resultOf("SaveDepotBox", err)
	}
	p.Depot = world.None
	for {
		o := env.FirstContainerObject(con)
		if o == world.None {
			return result.NoError
		}
		if r := env.Delete(o, -1); r != result.NoError {
			return r
		}
	}
}

// mailAddress lê o destinatário (a primeira linha) e a cidade (a segunda)
// do texto de uma carta, cada linha com até 256 caracteres.
//
// QUIRK: a segunda linha começa depois do caractere que encerrou a
// primeira, mesmo que seja o 257º; uma segunda linha de 256 caracteres
// estoura o buffer e apaga o nome.
func mailAddress(s string) (name, town string) {
	at := func(i int) byte {
		if i < len(s) {
			return s[i]
		}
		return 0 // o original lê além do fim do texto
	}
	line := func(start int) int {
		n := 0
		for n < maxMailLine && at(start+n) != '\n' && at(start+n) != 0 {
			n++
		}
		return n
	}
	clip := func(a, b int) string {
		a, b = min(a, len(s)), min(b, len(s))
		return s[a:b]
	}
	n := line(0)
	m := line(n + 1)
	name, town = clip(0, n), clip(n+1, n+1+m)
	if m == maxMailLine {
		name = ""
	}
	return text.Trim(name), text.Trim(town)
}

// SendMail manda a carta ou o pacote obj (com a etiqueta dentro) ao
// endereço escrito: direto para o depot aberto do destinatário ou, senão,
// para a fila de cartas guardadas (o objeto some do mapa). O RESULT do
// carimbo da carta guardada sobe.
//
// origin: SendMail @0x08074a60 (moveuse.c)
func (d *Database) SendMail(obj world.Object, env MailEnv) result.Result {
	if !env.Exists(obj) {
		env.Error("SendMail: \xdcbergebenes Objekt existiert nicht.\n")
		return result.NoError
	}
	cat := env.Catalog()
	is := func(o world.Object, m item.SpecialMeaning) bool {
		return env.Type(o).ID() == cat.SpecialObject(m).ID()
	}
	if !is(obj, item.MeaningParcelNew) && !is(obj, item.MeaningLetterNew) {
		return result.NoError
	}
	env.Print(3, "Versende Post...\n")
	label := obj
	if !is(obj, item.MeaningLetterNew) { // o pacote: a primeira etiqueta dentro
		label = env.FirstContainerObject(obj)
		for label != world.None && !is(label, item.MeaningParcelLabel) {
			label = env.Next(label)
		}
		if label == world.None {
			return result.NoError
		}
	}
	s := env.Text(env.Attribute(label, item.InstanceTextString))
	if s == nil {
		return result.NoError
	}
	name, town := mailAddress(*s)
	if name == "" || len(name) > maxMailName || town == "" {
		return result.NoError
	}
	env.Log("game", fmt.Sprintf("Post an %s in %s.\n", name, town))
	depot := env.DepotNumber(town)
	if depot == -1 {
		return result.NoError
	}
	c, code := env.IdentifyPlayer(name, true, true)
	online := code == 0
	var id uint32
	if online {
		id = c.ID
	} else if id = env.CharacterID(name); id == 0 {
		return result.NoError
	}
	stamped := func() item.ObjectType {
		if is(obj, item.MeaningLetterNew) {
			return cat.SpecialObject(item.MeaningLetterStamped)
		}
		return cat.SpecialObject(item.MeaningParcelStamped)
	}
	if online {
		if p := env.Player(c); p.DepotNr == depot && p.Depot != world.None {
			d.deliverMail(obj, c, p, name, town, stamped, env)
			return result.NoError
		}
	}
	env.Print(3, "Adressat ist nicht eingeloggt oder hat Depot geschlossen.\n")
	if r := env.Change(obj, stamped(), 0); r != result.NoError {
		return r
	}
	w := stream.NewDynamicWriteBuffer(mailBufferSize)
	if err := env.SaveObjects(obj, w, true); err != nil {
		var r result.Result
		if errors.As(err, &r) {
			env.Error(fmt.Sprintf("SendMail: Kann Paket nicht l\xf6schen (%d).\n", r))
		} else {
			env.Error(fmt.Sprintf("SendMail: Kann Paket nicht schreiben (%s).\n", err))
		}
		return result.NoError
	}
	if r := env.Delete(obj, -1); r != result.NoError {
		env.Error(fmt.Sprintf("SendMail: Kann Paket nicht l\xf6schen (%d).\n", r))
		return result.NoError
	}
	d.DelayedMails = append(d.DelayedMails, DelayedMail{CharacterID: id, DepotNumber: depot,
		Data: append([]byte{}, w.Bytes()...)})
	env.Log("game", fmt.Sprintf("Post an %s in %s zur\xfcckgestellt.\n", name, town))
	env.Print(3, "Post zur\xfcckgestellt.\n")
	if online {
		d.SendMails(env.Player(c).Data, env)
	} else {
		env.LoadCharacterOrder(id)
	}
	return result.NoError
}

// deliverMail põe obj no depot aberto do destinatário. Um RESULT é o erro
// (menos CONTAINERFULL) e o print.
func (d *Database) deliverMail(obj world.Object, c *creature.Creature, p *pl.Player, name, town string,
	stamped func() item.ObjectType, env MailEnv) {
	env.Print(3, "Adressat ist eingeloggt und hat Depot offen.\n")
	r := func() result.Result {
		if r := env.Move(0, obj, p.Depot, -1, true, world.None); r != result.NoError {
			return r
		}
		if r := env.Change(obj, stamped(), 0); r != result.NoError {
			return r
		}
		env.Log("game", fmt.Sprintf("Post an %s in %s versandt.\n", name, town))
		p.DepotSpace -= env.CountObjects(obj)
		env.Print(3, fmt.Sprintf("Depot von %s hat jetzt %d freie Pl\xe4tze.\n", c.Name, p.DepotSpace))
		env.SendMessage(c, talkInfo, "New mail has arrived.")
		env.Print(3, "Post erfolgreich versandt.\n")
		return result.NoError
	}()
	if r == result.NoError {
		return
	}
	if r != result.ContainerFull {
		env.Error(fmt.Sprintf("SendMail (Depot offen): Exception %d.\n", r))
	}
	env.Print(3, fmt.Sprintf("Exception %d beim Postversand.\n", r))
}

// SendMails põe as cartas guardadas para o personagem de pd na frente dos
// depots dele (um depot que nunca foi gravado ganha um baú vazio depois
// delas). pd tem de estar travado pela thread do jogo.
//
// QUIRK: um número de depot inválido vira o depot 0.
//
// origin: SendMails @0x08075220 (moveuse.c)
func (d *Database) SendMails(pd *pl.Data, env MailEnv) {
	switch {
	case pd == nil:
		env.Error("SendMails: PlayerData ist NULL.\n")
		return
	case pd.CharacterID == 0:
		env.Error("SendMails: Slot ist nicht belegt.\n")
		return
	case pd.Locked != env.Thread():
		env.Error("SendMails: Slot ist nicht vom GameThread gesperrt.\n")
		return
	}
	for i := 0; i < len(d.DelayedMails); i++ {
		m := &d.DelayedMails[i]
		if m.CharacterID != pd.CharacterID {
			continue
		}
		if m.DepotNumber < 0 || m.DepotNumber >= pl.NumDepots {
			env.Error(fmt.Sprintf("SendMails: Ung\xfcltige Depotnummer %d.\n", m.DepotNumber))
			m.DepotNumber = 0
		}
		nr := m.DepotNumber
		old := pd.Depots[nr]
		buf := append(make([]byte, 0, len(m.Data)+len(old)+5), m.Data...)
		if old == nil {
			w := stream.NewWriteBuffer(make([]byte, 5))
			_ = w.WriteWord(uint16(env.Catalog().SpecialObject(item.MeaningDepotChest).ID()))
			_ = w.WriteByte(0xff)
			_ = w.WriteWord(0xffff)
			buf = append(buf, w.Bytes()...)
		} else {
			buf = append(buf, old...)
		}
		pd.Depots[nr] = buf
		pd.Dirty = true
		env.Log("game", fmt.Sprintf("Post an %s zugestellt.\n", pd.Name))
		last := len(d.DelayedMails) - 1
		if i != last {
			d.DelayedMails[i] = d.DelayedMails[last]
		}
		d.DelayedMails = d.DelayedMails[:last]
		i--
	}
}
