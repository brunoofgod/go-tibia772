package house

import (
	"fmt"
	"sort"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Log recebe as mensagens do original: Error é o error(), Print o print()
// e Log o Log(arquivo, …) de writer.c (aqui sempre o arquivo "houses").
type Log interface {
	Error(text string)
	Print(level int32, text string)
	Log(file, text string)
}

// ErrorLog é a parte de Log que CheckAccessRight usa.
type ErrorLog interface{ Error(text string) }

// Area é uma região de casas: preço por campo e o depot da cidade.
//
// origin: THouseArea (houses.c), 12 bytes
type Area struct {
	ID       uint16
	SQMPrice int32
	DepotNr  int32
}

// House é uma casa.
//
// origin: THouse (houses.c), 824 bytes
type House struct {
	ID          uint16
	Name        string // char[50]
	Description string // char[500]
	Size        int32  // número de campos
	Rent        uint32
	DepotNr     int32
	NoAuction   bool
	GuildHouse  bool
	Exit        world.Point
	Center      world.Point
	OwnerID     uint32
	OwnerName   string // char[30]
	// LastTransition é quando a casa mudou de dono: quem foi convidado
	// antes disso perde o acesso.
	LastTransition int32
	PaidUntil      int32
	Subowners      []string // regras de acesso (THouseGuest: char[60])
	Guests         []string
	Help           int32
}

// Visitor é o que as regras de acesso olham de um jogador.
//
// origin: TPlayer (crplayer.c): ID, Name, Guild e Rank
type Visitor struct {
	ID    uint32
	Name  string
	Guild string
	Rank  string
	// Premium é CheckRight(ID, PREMIUM_ACCOUNT) (info.c): só quem tem conta
	// premium edita a lista de convidados.
	Premium bool
}

// Registry são as áreas e as casas do mundo.
//
// origin: HouseArea, HouseAreas, House, Houses, MaxHouseX, MaxHouseY (houses.c)
type Registry struct {
	Areas  []Area
	Houses []House // em ordem crescente de ID
	// MaxHouseX e MaxHouseY são as maiores distâncias de um campo de casa
	// ao centro dela.
	MaxHouseX, MaxHouseY int32
	// PaymentExtension é até quando (time_t) o aluguel atrasado não é
	// cobrado (Extension em owners.dat).
	PaymentExtension int32
	Log              Log
	// KickGuests expulsa da casa quem deixou de ser convidado
	// (housing.Kicker.KickGuests, que precisa das criaturas; injetado).
	KickGuests func(house uint16)
	// Change muda um atributo de objeto avisando os clientes
	// (Change(Object, INSTANCEATTRIBUTE, …) de operate.c, injetado).
	Change func(obj world.Object, a item.InstanceAttribute, v uint32)
}

func (r *Registry) errorf(format string, args ...any) { r.Log.Error(fmt.Sprintf(format, args...)) }

// Area devolve a área id, ou nil.
//
// origin: GetHouseArea @0x08060d60 (houses.c)
func (r *Registry) Area(id uint16) *Area {
	for i := range r.Areas {
		if r.Areas[i].ID == id {
			return &r.Areas[i]
		}
	}
	r.errorf("GetHouseArea: Gebiet mit ID %d nicht gefunden.\n", id)
	return nil
}

// House devolve a casa id (busca binária), ou nil.
//
// origin: GetHouse @0x08060ef0 (houses.c)
func (r *Registry) House(id uint16) *House {
	i := sort.Search(len(r.Houses), func(i int) bool { return r.Houses[i].ID >= id })
	if i < len(r.Houses) && r.Houses[i].ID == id {
		return &r.Houses[i]
	}
	r.errorf("GetHouse: Haus mit ID %d nicht gefunden.\n", id)
	return nil
}

// CheckAccessRight confere uma regra de acesso: um nome ou, com "@", um
// "título@guilda" (ou "@guilda"), com os curingas de MatchString. Devolve
// 1 se casa, -1 se casa uma regra negada ("!…") e 0 se não casa.
//
// origin: CheckAccessRight @0x08060dd0 (houses.c)
func CheckAccessRight(rule string, v *Visitor, log ErrorLog) int {
	if v == nil {
		log.Error("CheckAccessRight: pl ist NULL.\n")
		return 0
	}
	result := 1
	if len(rule) > 0 && rule[0] == '!' {
		result, rule = -1, rule[1:]
	}
	target := v.Name
	if strings.IndexByte(rule, '@') >= 0 {
		switch {
		case v.Guild == "":
			return 0
		case v.Rank == "":
			target = "@" + v.Guild
		default:
			target = v.Rank + "@" + v.Guild
		}
	}
	if text.MatchString(rule, target) {
		return result
	}
	return 0
}

// IsOwner informa se v é o dono da casa id.
//
// origin: IsOwner @0x08060fa0 (houses.c)
func (r *Registry) IsOwner(id uint16, v *Visitor) bool {
	h := r.House(id)
	if h == nil {
		r.errorf("IsOwner: Haus mit ID %d existiert nicht.\n", id)
		return false
	}
	if v == nil {
		r.errorf("IsOwner: pl ist NULL.\n")
		return false
	}
	return h.OwnerID == v.ID
}

// listed aplica as regras em ordem: a primeira que casa decide (uma negada
// tira o acesso).
func (r *Registry) listed(rules []string, v *Visitor) bool {
	for _, rule := range rules {
		switch CheckAccessRight(rule, v, r.Log) {
		case -1:
			return false
		case 1:
			return true
		}
	}
	return false
}

// IsSubowner informa se v é subdono da casa id. since é desde quando ele
// está no jogo: convidados antes da última troca de dono não contam.
//
// origin: IsSubowner @0x08061010 (houses.c)
func (r *Registry) IsSubowner(id uint16, v *Visitor, since int32) bool {
	h := r.House(id)
	if h == nil {
		r.errorf("IsSubowner: Haus mit ID %d existiert nicht.\n", id)
		return false
	}
	if v == nil {
		r.errorf("IsSubowner: pl ist NULL.\n")
		return false
	}
	return since >= h.LastTransition && r.listed(h.Subowners, v)
}

// IsGuest informa se v é convidado da casa id (ver IsSubowner).
//
// origin: IsGuest @0x080610b0 (houses.c)
func (r *Registry) IsGuest(id uint16, v *Visitor, since int32) bool {
	h := r.House(id)
	if h == nil {
		r.errorf("IsGuest: Haus mit ID %d existiert nicht.\n", id)
		return false
	}
	if v == nil {
		r.errorf("IsGuest: pl ist NULL.\n")
		return false
	}
	return since >= h.LastTransition && r.listed(h.Guests, v)
}

// IsInvited informa se v pode entrar na casa id: dono, subdono ou
// convidado.
//
// QUIRK: uma casa que não existe registra o erro três vezes (de IsOwner,
// IsSubowner e IsGuest), cada uma depois do erro de GetHouse.
//
// origin: IsInvited @0x08061150 (houses.c)
func (r *Registry) IsInvited(id uint16, v *Visitor, since int32) bool {
	if v == nil {
		r.errorf("IsInvited: pl ist NULL.\n")
		return false
	}
	h := r.House(id)
	if h == nil {
		r.errorf("IsOwner: Haus mit ID %d existiert nicht.\n", id)
	} else if h.OwnerID == v.ID {
		return true
	}
	return r.IsSubowner(id, v, since) || r.IsGuest(id, v, since)
}

// Name devolve o nome da casa id.
//
// origin: GetHouseName @0x08061200 (houses.c)
func (r *Registry) Name(id uint16) (string, bool) {
	h := r.House(id)
	if h == nil {
		r.errorf("GetHouseName: Haus mit ID %d existiert nicht.\n", id)
		return "", false
	}
	return h.Name, true
}

// OwnerName devolve o nome do dono da casa id ("" sem dono).
//
// origin: GetHouseOwner @0x08061240 (houses.c)
func (r *Registry) OwnerName(id uint16) (string, bool) {
	h := r.House(id)
	if h == nil {
		r.errorf("GetHouseOwner: Haus mit ID %d existiert nicht.\n", id)
		return "", false
	}
	return h.OwnerName, true
}

// ExitPosition devolve a saída da casa id (onde quem é expulso aparece).
//
// origin: GetExitPosition @0x080619d0 (houses.c)
func (r *Registry) ExitPosition(id uint16) (world.Point, bool) {
	h := r.House(id)
	if h == nil {
		r.errorf("GetExitPosition: Haus mit ID %d existiert nicht.\n", id)
		return world.Point{}, false
	}
	return h.Exit, true
}
