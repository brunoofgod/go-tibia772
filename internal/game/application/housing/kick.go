package housing

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Efeitos gráficos da expulsão (o número do efeito no cliente).
const (
	effectKickedOut = 3  // onde o jogador estava
	effectArrived   = 11 // na saída da casa
	anyTransition   = 0x7fffffff
)

// Kicker tira jogadores das casas: leva para a saída e, se estavam numa
// cama, a desocupa.
type Kicker struct {
	Houses  *house.Registry
	Store   *world.Store
	Players port.HousePlayers
	Beds    port.BedUser
}

func (k Kicker) errorf(format string, args ...any) { k.Houses.Log.Error(fmt.Sprintf(format, args...)) }

// KickGuest leva o jogador para a saída da casa id. Se ele está numa cama
// ocupada, a cama é usada antes (o jogador acorda); uma falha nisso só é
// registrada.
//
// origin: KickGuest(unsigned short, TPlayer*) @0x08061a40 (houses.c)
func (k Kicker) KickGuest(id uint16, g *port.HouseGuest) error {
	h := k.Houses.House(id)
	if h == nil {
		k.errorf("KickGuest(houses 1): Haus mit ID %d existiert nicht.\n", id)
		return result.Error
	}
	if g == nil {
		k.errorf("KickGuest(houses 1): Guest ist NULL.\n")
		return result.Error
	}
	st := k.Store
	k.Players.GraphicalEffect(g.Creature, effectKickedOut)
	bed := world.None
	for o := st.FirstObject(g.Position.X, g.Position.Y, g.Position.Z); o != world.None; o = st.Next(o) {
		if st.Type(o).HasFlag(item.FlagBed) {
			bed = o
			break
		}
	}
	if bed != world.None && st.Attribute(bed, item.InstanceTextString) != 0 {
		k.Houses.Log.Print(3, "Spieler steht auf einem Bett, w\xe4hrend er aus dem Haus gekickt wird.\n")
		if err := k.Beds.UseBed(bed); err != nil {
			var res result.Result
			if !errors.As(err, &res) {
				return err
			}
			k.errorf("KickGuest: Exception %d beim Aufr\xe4umen des Bettes.\n", int32(res))
		}
	}
	exit := st.MapContainer(h.Exit.X, h.Exit.Y, h.Exit.Z)
	if err := k.Players.Move(g.Creature, exit); err != nil {
		return err
	}
	k.Players.GraphicalEffect(g.Creature, effectArrived)
	return nil
}

// KickGuestBy é o dono ou um subdono (host) tirando guest da casa id; quem
// está na casa pode sair sozinho (host == guest). Não se pode tirar o
// dono nem quem entra em qualquer casa (ENTER_HOUSES), nem alguém fora da
// casa: NOTACCESSIBLE.
//
// origin: KickGuest(unsigned short, TPlayer*, TPlayer*) @0x08061ce0 (houses.c)
func (k Kicker) KickGuestBy(id uint16, host, guest *port.HouseGuest) error {
	if k.Houses.House(id) == nil {
		k.errorf("KickGuest(houses 2): Haus mit ID %d existiert nicht.\n", id)
		return result.Error
	}
	if host == nil {
		k.errorf("KickGuest(houses 2): Host ist NULL.\n")
		return result.Error
	}
	if guest == nil {
		k.errorf("KickGuest(houses 2): Guest ist NULL.\n")
		return result.Error
	}
	self := host == guest
	p := guest.Position
	if k.Store.HouseID(p.X, p.Y, p.Z) != id {
		return result.NotAccessible
	}
	if !k.Houses.IsOwner(id, &host.Visitor) && !k.Houses.IsSubowner(id, &host.Visitor, anyTransition) && !self {
		return result.NotAccessible
	}
	if k.Players.EnterHouses(guest.ID) && !self {
		return result.NotAccessible
	}
	if k.Houses.IsOwner(id, &guest.Visitor) && !self {
		return result.NotAccessible
	}
	return k.KickGuest(id, guest)
}

// KickGuests tira da casa id quem não é mais convidado (nem dono, nem
// subdono) e não entra em qualquer casa.
//
// Não reproduzido: o original percorre os jogadores enquanto os move; um
// jogador levado para uma saída dentro da área de busca pode ser achado de
// novo. Aqui a lista é tirada antes.
//
// origin: KickGuests @0x08061ed0 (houses.c)
func (k Kicker) KickGuests(id uint16) error {
	h := k.Houses.House(id)
	if h == nil {
		k.errorf("KickGuests: Haus mit ID %d existiert nicht.\n", id)
		return result.Error
	}
	for _, g := range k.Players.PlayersAround(k.Houses.MaxHouseX, k.Houses.MaxHouseY, h.Center.X, h.Center.Y) {
		if k.Store.HouseID(g.Position.X, g.Position.Y, g.Position.Z) != id {
			continue
		}
		if k.Houses.IsInvited(id, &g.Visitor, anyTransition) || k.Players.EnterHouses(g.ID) {
			continue
		}
		if err := k.KickGuest(id, g); err != nil {
			return err
		}
	}
	return nil
}
