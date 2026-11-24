package house

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Edição das listas de subdonos e convidados e das portas com nome (o
// texto que o jogador edita numa janela do cliente). Os erros são o throw
// RESULT do original: NOTACCESSIBLE (sem permissão) ou ERROR.

const (
	maxSubowners  = 10
	maxGuests     = 100
	maxRuleLength = 59 // THouseGuest::Name[60]
	defaultDoor   = "# Players allowed to open this door\n"
	unlimitedTime = 0x7fffffff // since que aceita qualquer LastTransition
)

func (r *Registry) logf(format string, args ...any) {
	r.Log.Log("houses", fmt.Sprintf(format, args...))
}

func (r *Registry) printf(level int32, format string, args ...any) {
	r.Log.Print(level, fmt.Sprintf(format, args...))
}

// cText corta s no primeiro NUL, como uma string C.
func cText(s string) string {
	if i := strings.IndexByte(s, 0); i >= 0 {
		return s[:i]
	}
	return s
}

// lines devolve as linhas de text que valem: as que não são vazias nem
// começam com "#". Como no original, text ganha um "\n" no fim antes.
func lines(text string) []string {
	var out []string
	for _, l := range strings.SplitAfter(cText(text)+"\n", "\n") {
		l = strings.TrimSuffix(l, "\n")
		if l == "" || l[0] == '#' {
			continue
		}
		out = append(out, l)
	}
	return out
}

// owner é o IsOwner que as edições fazem por dentro (a casa já existe).
func (r *Registry) owner(id uint16, v *Visitor) bool {
	h := r.House(id)
	if h == nil {
		r.errorf("IsOwner: Haus mit ID %d existiert nicht.\n", id)
		return false
	}
	return h.OwnerID == v.ID
}

// mayEditGuests: dono ou subdono (de qualquer época), com conta premium.
func (r *Registry) mayEditGuests(id uint16, v *Visitor) bool {
	if !r.owner(id, v) && !r.IsSubowner(id, v, unlimitedTime) {
		return false
	}
	return v.Premium
}

func listText(header string, rules []string) string {
	var b strings.Builder
	b.WriteString(header)
	for _, s := range rules {
		b.WriteString(s)
		b.WriteString("\n")
	}
	return b.String()
}

// ShowSubownerList devolve o texto da lista de subdonos da casa id para
// o dono editar.
//
// origin: ShowSubownerList @0x08061280 (houses.c)
func (r *Registry) ShowSubownerList(id uint16, v *Visitor) (string, error) {
	h := r.House(id)
	if h == nil {
		r.errorf("ShowSubownerList: Haus mit ID %d existiert nicht.\n", id)
		return "", result.Error
	}
	if v == nil {
		r.errorf("ShowSubownerList: pl ist NULL.\n")
		return "", result.Error
	}
	if !r.owner(id, v) {
		return "", result.NotAccessible
	}
	r.printf(3, "Editiere Untermieterliste von Haus %d.\n", id)
	return listText("# Subowners of "+h.Name+"\n", h.Subowners), nil
}

// ShowGuestList devolve o texto da lista de convidados para o dono ou um
// subdono, se tiver conta premium.
//
// origin: ShowGuestList @0x08061410 (houses.c)
func (r *Registry) ShowGuestList(id uint16, v *Visitor) (string, error) {
	h := r.House(id)
	if h == nil {
		r.errorf("ShowGuestList: Haus mit ID %d existiert nicht.\n", id)
		return "", result.Error
	}
	if v == nil {
		r.errorf("ShowGuestList: pl ist NULL.\n")
		return "", result.Error
	}
	if !r.mayEditGuests(id, v) {
		return "", result.NotAccessible
	}
	r.printf(3, "Editiere G\xe4steliste von Haus %d.\n", id)
	return listText("# Guests of "+h.Name+"\n", h.Guests), nil
}

// setList troca a lista pelas linhas de text (até limit, cortadas em 59
// bytes) e expulsa quem deixou de ser convidado.
func (r *Registry) setList(id uint16, list *[]string, text string, limit int) {
	*list = (*list)[:0]
	for _, l := range lines(text) {
		if len(l) > maxRuleLength {
			l = l[:maxRuleLength]
		}
		*list = append(*list, l)
		if len(*list) >= limit {
			break
		}
	}
	r.KickGuests(id)
}

// ChangeSubowners troca a lista de subdonos (só o dono pode).
//
// origin: ChangeSubowners @0x080615d0 (houses.c)
func (r *Registry) ChangeSubowners(id uint16, v *Visitor, text string) error {
	h := r.House(id)
	if h == nil {
		r.errorf("ChangeSubowners: Haus mit ID %d existiert nicht.\n", id)
		return result.Error
	}
	if v == nil {
		r.errorf("ChangeSubowners: pl ist NULL.\n")
		return result.Error
	}
	if !r.owner(id, v) {
		return result.NotAccessible
	}
	r.logf("%s \xe4ndert Liste der Untermieter von Haus %d.\n", v.Name, id)
	r.setList(id, &h.Subowners, text, maxSubowners)
	return nil
}

// ChangeGuests troca a lista de convidados (dono ou subdono, premium).
//
// origin: ChangeGuests @0x080617b0 (houses.c)
func (r *Registry) ChangeGuests(id uint16, v *Visitor, text string) error {
	h := r.House(id)
	if h == nil {
		r.errorf("ChangeGuests: Haus mit ID %d existiert nicht.\n", id)
		return result.Error
	}
	if v == nil {
		r.errorf("ChangeGuests: pl ist NULL.\n")
		return result.Error
	}
	if !r.mayEditGuests(id, v) {
		return result.NotAccessible
	}
	r.logf("%s \xe4ndert Liste der G\xe4ste von Haus %d.\n", v.Name, id)
	r.setList(id, &h.Guests, text, maxGuests)
	return nil
}

// MayOpenDoor informa se v pode abrir a porta com nome door: o texto dela
// tem uma regra por linha, e a primeira que casa decide.
//
// origin: MayOpenDoor @0x08062010 (houses.c)
func (r *Registry) MayOpenDoor(st *world.Store, door world.Object, v *Visitor) bool {
	if !st.Exists(door) {
		r.errorf("MayOpenDoor: T\xfcr existiert nicht.\n")
		return false
	}
	if v == nil {
		r.errorf("MayOpenDoor: pl ist NULL.\n")
		return false
	}
	t := st.Type(door)
	if !t.HasFlag(item.FlagNameDoor) || !t.HasFlag(item.FlagText) {
		r.errorf("MayOpenDoor: T\xfcr ist keine NameDoor.\n")
		return false
	}
	text, ok := st.Text(st.Attribute(door, item.InstanceTextString))
	if !ok {
		return false
	}
	for _, l := range lines(text) {
		switch CheckAccessRight(l, v, r.Log) {
		case -1:
			return false
		case 1:
			return true
		}
	}
	return false
}

// doorHouse devolve a casa da porta e as coordenadas, ou registra que ela
// não é de nenhuma casa.
func (r *Registry) doorHouse(st *world.Store, door world.Object, fn string) (uint16, [3]int32, error) {
	x, y, z := st.Coordinates(door)
	p := [3]int32{x, y, z}
	id := st.HouseID(x, y, z)
	if id == 0 {
		r.errorf("%s: T\xfcr auf Koordinate [%d,%d,%d] geh\xf6rt zu keinem Haus.\n", fn, x, y, z)
		return 0, p, result.Error
	}
	return id, p, nil
}

// ShowNameDoor devolve o texto da porta com nome para o dono da casa
// editar (sem texto, o modelo "# Players allowed to open this door").
//
// origin: ShowNameDoor @0x08062180 (houses.c)
func (r *Registry) ShowNameDoor(st *world.Store, door world.Object, v *Visitor) (string, error) {
	if !st.Exists(door) {
		r.errorf("ShowNameDoor: T\xfcr existiert nicht.\n")
		return "", result.Error
	}
	if v == nil {
		r.errorf("ShowNameDoor: pl ist NULL.\n")
		return "", result.Error
	}
	id, p, err := r.doorHouse(st, door, "ShowNameDoor")
	if err != nil {
		return "", err
	}
	if !r.owner(id, v) {
		r.printf(3, "Spieler %s ist nicht Mieter des Hauses %d.\n", v.Name, id)
		return "", result.NotAccessible
	}
	r.printf(3, "Editiere NameDoor.\n")
	if !st.Type(door).HasFlag(item.FlagText) {
		r.errorf("ShowNameDoor: T\xfcr auf Koordinate [%d,%d,%d] enth\xe4lt keinen Text.\n", p[0], p[1], p[2])
		return "", result.Error
	}
	if text, ok := st.Text(st.Attribute(door, item.InstanceTextString)); ok {
		return text, nil
	}
	return defaultDoor, nil
}

// ChangeNameDoor troca o texto da porta com nome (só o dono da casa).
//
// origin: ChangeNameDoor @0x080623f0 (houses.c)
func (r *Registry) ChangeNameDoor(st *world.Store, door world.Object, v *Visitor, text string) error {
	if !st.Exists(door) {
		r.errorf("ChangeNameDoor: T\xfcr existiert nicht.\n")
		return result.Error
	}
	if v == nil {
		r.errorf("ChangeNameDoor: pl ist NULL.\n")
		return result.Error
	}
	id, p, err := r.doorHouse(st, door, "ChangeNameDoor")
	if err != nil {
		return err
	}
	if !r.owner(id, v) {
		return result.NotAccessible
	}
	if !st.Type(door).HasFlag(item.FlagText) {
		r.errorf("ChangeNameDoor: T\xfcr auf Koordinate [%d,%d,%d] enth\xe4lt keinen Text.\n", p[0], p[1], p[2])
		return result.Error
	}
	r.logf("%s \xe4ndert NameDoor von Haus %d auf Koordinate [%d,%d,%d].\n", v.Name, id, p[0], p[1], p[2])
	st.DeleteText(st.Attribute(door, item.InstanceTextString))
	r.Change(door, item.InstanceTextString, st.AddText(cText(text)))
	return nil
}
