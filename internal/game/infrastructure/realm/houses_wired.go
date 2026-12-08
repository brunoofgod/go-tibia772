package realm

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/application/housing"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// A R7c: as casas (as listas, as portas com nome e as expulsões), o depot
// e as cartas, as punições e as denúncias, e as invasões pela magia.

// resOf é o RESULT que um erro do domínio carrega (NOERROR sem erro). Um
// erro que não é RESULT seria uma exceção de outro tipo no original.
func resOf(fn string, err error) result.Result {
	if err == nil {
		return result.NoError
	}
	var res result.Result
	if !errors.As(err, &res) {
		panic(fmt.Sprintf("%s: Exception %v (std::unexpected)", fn, err))
	}
	return res
}

// as casas (houses.c)

// kicker é a expulsão das casas, com os jogadores e a cama do realm.
func (r *Realm) kicker() housing.Kicker {
	return housing.Kicker{Houses: r.Houses, Store: r.Store, Players: housePlayers{r}, Beds: bedUser{r}}
}

// kickGuests é o KickGuests(id) que as listas chamam ao mudar. O RESULT
// que ele lançaria sai do Change* no original; aqui o Registry não tem
// por onde devolvê-lo, e ele vai ao log.
func (r *Realm) kickGuests(id uint16) {
	if err := r.kicker().KickGuests(id); err != nil {
		r.Log.Error(fmt.Sprintf("KickGuests: Exception %v.\n", err))
	}
}

// guestOf é o jogador como a expulsão o vê.
func (r *Realm) guestOf(c *creature.Creature) *port.HouseGuest {
	if c == nil {
		return nil
	}
	return &port.HouseGuest{Visitor: *r.visitor(c), Creature: c.Object, Position: c.Position}
}

// housePlayers: os jogadores perto das casas (port.HousePlayers)
type housePlayers struct{ r *Realm }

func (h housePlayers) PlayersAround(rx, ry, cx, cy int32) []*port.HouseGuest {
	var gs []*port.HouseGuest
	for _, id := range h.r.findPlayers(rx, ry, cx, cy) { // origin: TFindCreatures (crmain.c)
		if c := h.r.cwGetPlayer(id); c != nil {
			gs = append(gs, h.r.guestOf(c))
		}
	}
	return gs
}
func (h housePlayers) EnterHouses(id uint32) bool { return h.r.checkRight(id, rightEnterHouses) } // origin: CheckRight (info.c)
func (h housePlayers) Move(cr, dest world.Object) error { // origin: Move(0, obj, dest, -1, false, NONE) (operate.c)
	return errOf(h.r.operator().Move(0, cr, dest, -1, false, world.None))
}
func (h housePlayers) GraphicalEffect(obj world.Object, effect int32) {
	h.r.cwObjectEffect(obj, effect)
}

// rightEnterHouses é o direito ENTER_HOUSES (entra em qualquer casa).
const rightEnterHouses = 59

// UseBed é o UseObjects(0, cama, cama) do KickGuest (0x08061bdb).
func (b bedUser) UseBed(bed world.Object) error { return errOf(b.r.cwUseObjects(0, bed, bed)) }

func (e cmdEnv) ChangeGuests(h uint16, p *creature.Creature, text string) error { // origin: ChangeGuests (houses.c)
	return e.r.Houses.ChangeGuests(h, e.r.visitor(p), text)
}
func (e cmdEnv) ChangeSubowners(h uint16, p *creature.Creature, text string) error { // origin: ChangeSubowners (houses.c)
	return e.r.Houses.ChangeSubowners(h, e.r.visitor(p), text)
}
func (e cmdEnv) ChangeNameDoor(door world.Object, p *creature.Creature, text string) error { // origin: ChangeNameDoor (houses.c)
	return e.r.Houses.ChangeNameDoor(e.r.Store, door, e.r.visitor(p), text)
}
func (e magicEnv) ShowGuestList(h uint16, p *creature.Creature) (string, result.Result) { // origin: ShowGuestList (houses.c)
	t, err := e.r.Houses.ShowGuestList(h, e.r.visitor(p))
	return t, resOf("ShowGuestList", err)
}
func (e magicEnv) ShowSubownerList(h uint16, p *creature.Creature) (string, result.Result) { // origin: ShowSubownerList (houses.c)
	t, err := e.r.Houses.ShowSubownerList(h, e.r.visitor(p))
	return t, resOf("ShowSubownerList", err)
}
func (e magicEnv) ShowNameDoor(door world.Object, p *creature.Creature) (string, result.Result) { // origin: ShowNameDoor (houses.c)
	t, err := e.r.Houses.ShowNameDoor(e.r.Store, door, e.r.visitor(p))
	return t, resOf("ShowNameDoor", err)
}
func (e magicEnv) KickGuest(h uint16, host, guest *creature.Creature) result.Result { // origin: KickGuest(unsigned short, TPlayer*, TPlayer*) (houses.c)
	return resOf("KickGuest", e.r.kicker().KickGuestBy(h, e.r.guestOf(host), e.r.guestOf(guest)))
}

// as invasões pela magia (crmain.c)

// LoadMonsterRaid: o RESULT lançado, ou failed com o texto lançado (um
// erro no arquivo).
func (e magicEnv) LoadMonsterRaid(path string, start uint32) (result.Result, bool) { // origin: LoadMonsterRaid (crmain.c)
	err := e.r.raids().Load(path, int32(start), nil)
	if err == nil {
		return result.NoError, false
	}
	var res result.Result
	if errors.As(err, &res) {
		return res, false
	}
	return result.NoError, true
}

// o depot e as cartas (moveuse.c e crplayer.c)

func (e eventEnv) LoadDepotBox(id uint32, nr int32, con world.Object) result.Result {
	return moveuse.LoadDepotBox(id, nr, con, mailEnv(e)) // origin: LoadDepotBox (moveuse.c)
}
func (e eventEnv) SaveDepotBox(id uint32, nr int32, con world.Object) result.Result {
	return moveuse.SaveDepotBox(id, nr, con, mailEnv(e)) // origin: SaveDepotBox (moveuse.c)
}
func (e eventEnv) SendMail(obj world.Object) result.Result {
	return e.r.MoveUse.SendMail(obj, mailEnv(e))
} // origin: SendMail (moveuse.c)

func (e mailEnv) DepotNumber(town string) int32 { return e.r.Store.DepotNumber(town) } // origin: GetDepotNumber (map.c)
func (e mailEnv) DepotSize(nr int32, premium bool) int32 { // origin: GetDepotSize (map.c)
	return e.r.Store.DepotSize(nr, premium)
}
func (e mailEnv) LoadDepot(d *player.Data, nr int32, con world.Object) error {
	return e.r.depots().Load(d, nr, con)
} // origin: LoadDepot (crplayer.c)
func (e mailEnv) SaveDepot(d *player.Data, nr int32, con world.Object) error {
	return e.r.depots().Save(d, nr, con)
} // origin: SaveDepot (crplayer.c)
func (e mailEnv) SaveObjects(obj world.Object, w stream.Writer, single bool) error { // origin: SaveObjects (map.c)
	return e.r.Store.SaveObjects(obj, w, single)
}
func (e mailEnv) Player(c *creature.Creature) *player.Player { return e.r.playerOf(c) }
func (e mailEnv) IdentifyPlayer(name string, exact, ignoreGM bool) (*creature.Creature, int) {
	code, c := e.r.cwIdentifyPlayer(name, exact, ignoreGM)
	return c, int(code)
}
func (e mailEnv) LoadCharacterOrder(id uint32) { e.r.Reader.Queues.LoadCharacterOrder(id) } // origin: LoadCharacterOrder (reader.c)

// as punições e as denúncias (writer.c e operate.c)

// PunishmentOrder do TPlayer é a punição automática: sem gamemaster, sem
// falas (0x080aefba).
func (e playerEnv) PunishmentOrder(name, ip string, reason, action int32, comment string) {
	e.r.Writer.Queues.PunishmentOrder(nil, &name, &ip, reason, action, &comment, 0, nil, 0, false) // origin: PunishmentOrder (writer.c)
}

// CommunicationContext é o GetCommunicationContext: o contexto fica
// guardado no realm, e ctx é a chave dele (0: nenhum).
func (e cmdEnv) CommunicationContext(id, statement uint32) (code, count int32, ctx uint32) { // origin: GetCommunicationContext (operate.c)
	c, st := e.r.communication().Context(id, statement, &count)
	if c != 0 {
		return int32(c), count, 0
	}
	if e.r.reports == nil {
		e.r.reports = map[uint32][]chat.ReportedStatement{}
	}
	e.r.nextReport++
	e.r.reports[e.r.nextReport] = st
	return 0, count, e.r.nextReport
}

// PunishmentOrder do comando: o contexto guardado vai com a ordem ao
// escritor (que o lê pelo statements).
func (e cmdEnv) PunishmentOrder(gm *creature.Creature, name string, ip *string, reason, action int32, comment string,
	count int32, ctx uint32, statement uint32, ipBan bool) {
	var st any
	if s, ok := e.r.reports[ctx]; ok {
		st = s
		delete(e.r.reports, ctx)
	}
	var g *filestore.Creature
	if gm != nil {
		g = e.r.orderCreature(gm)
	}
	e.r.Writer.Queues.PunishmentOrder(g, &name, ip, reason, action, &comment, count, st, statement, ipBan) // origin: PunishmentOrder (writer.c)
}
