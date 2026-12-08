package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As magias de informação e de administração do magic.c (fatia 7), no
// mundo de mudar, com o jogador (os valores de missão, a vocação), as
// listas da casa, a lista para editar, expulsar um convidado e a saída
// como stubs, e as casas e as portas com nome no mapa dos dois lados.

const adNameDoor = 292

type adWorld struct {
	*mcWorld
	questSeq, kickSeq []int32
	lists             map[string]string
}

func newAdWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *adWorld {
	t.Helper()
	w := &adWorld{mcWorld: newMcWorld(t, emu, r), lists: map[string]string{}}
	for _, fn := range []string{"_ZN7TPlayer13GetQuestValueEi", "_ZN7TPlayer13SetQuestValueEii", "_ZN7TPlayer15ClearProfessionEv",
		"_ZN7TPlayer13SetProfessionEh", "_Z13ShowGuestListtP7TPlayerPc", "_Z16ShowSubownerListtP7TPlayerPc",
		"_Z12ShowNameDoor6ObjectP7TPlayerPc", "_Z12SendEditListP11TConnectionhmPc", "_Z9KickGuesttP7TPlayerS0_",
		"_ZN9TCreature11StartLogoutEbb"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// duas casas e as portas com nome
	for x := int32(32004); x <= 32009; x++ {
		for y := int32(32004); y <= 32012; y++ {
			h := uint16(1 + (y-32004)/5)
			o := call(t, emu, "_Z10SetHouseIDiiit", int(x), int(y), 7, int(h))
			w.st.SetHouseID(x, y, 7, h)
			w.same(fmt.Sprintf("SetHouseID(%d,%d,7,%d)", x, y, h), o)
		}
	}
	for k := 0; k < 30; k++ {
		w.putType(w.st.MapContainer(32003+r.Int32N(15), 32003+r.Int32N(15), 7), adNameDoor)
	}
	mcQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := mcQM()
		m["GetQuestValueSeq"], m["KickGuestSeq"] = append([]int32{}, w.questSeq...), append([]int32{}, w.kickSeq...)
		for k, v := range w.lists {
			m[k] = v
		}
		return m
	}
	return w
}

// O AdminEnv do teste.
func (w *adWorld) QuestValue(p *creature.Creature, nr int32) int32 {
	w.rec(map[string]any{"fn": "GetQuestValue", "cr": w.addr[p], "nr": nr})
	return popInt(&w.questSeq)
}
func (w *adWorld) SetQuestValue(p *creature.Creature, nr, value int32) {
	w.rec(map[string]any{"fn": "SetQuestValue", "cr": w.addr[p], "nr": nr, "value": value})
}
func (w *adWorld) ClearProfession(p *creature.Creature) {
	w.rec(map[string]any{"fn": "ClearProfession", "cr": w.addr[p]})
}
func (w *adWorld) SetProfession(p *creature.Creature, prof uint8) {
	w.rec(map[string]any{"fn": "SetProfession", "cr": w.addr[p], "prof": prof})
}
func (w *adWorld) showList(name, key string, first uint32, p *creature.Creature) string {
	w.rec(map[string]any{"fn": name, key: first, "cr": w.addr[p]})
	return w.lists[name]
}
func (w *adWorld) ShowGuestList(house uint16, p *creature.Creature) (string, result.Result) {
	return w.showList("ShowGuestList", "house", uint32(house), p), result.NoError
}
func (w *adWorld) ShowSubownerList(house uint16, p *creature.Creature) (string, result.Result) {
	return w.showList("ShowSubownerList", "house", uint32(house), p), result.NoError
}
func (w *adWorld) ShowNameDoor(door world.Object, p *creature.Creature) (string, result.Result) {
	return w.showList("ShowNameDoor", "obj", uint32(door), p), result.NoError
}
func (w *adWorld) SendEditList(p *creature.Creature, kind uint8, id uint32, text string) {
	w.rec(map[string]any{"fn": "SendEditList", "conn": w.conn[p], "kind": kind, "id": id, "text": text})
}
func (w *adWorld) KickGuest(house uint16, host, guest *creature.Creature) result.Result {
	w.rec(map[string]any{"fn": "KickGuest", "house": uint32(house), "host": w.addr[host], "guest": w.addr[guest]})
	return result.Result(popInt(&w.kickSeq))
}
func (w *adWorld) StartLogout(c *creature.Creature, force, stopNow bool) {
	w.rec(map[string]any{"fn": "StartLogout", "cr": w.addr[c], "force": b01(force), "stop": b01(stopNow)})
}

func (w *adWorld) adStep(r *rand.Rand, where string) {
	t := w.t
	var onMap []*creature.Creature
	for _, c := range w.registered {
		if w.st.Exists(c.Object) {
			onMap = append(onMap, c)
		}
	}
	actor := onMap[r.IntN(len(onMap))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	if !w.st.Exists(actor.Object) {
		return
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32002+r.Int32N(15), 32002+r.Int32N(15), 7
	actor.Direction = []int32{0, 1, 2, 3, 4}[r.IntN(5)]
	switch r.IntN(3) {
	case 0: // perto
		victim.Position.X, victim.Position.Y = actor.Position.X+r.Int32N(9)-4, actor.Position.Y+r.Int32N(9)-4
	case 1: // longe ou muito longe
		victim.Position.X, victim.Position.Y = actor.Position.X+r.Int32N(601)-300, actor.Position.Y+r.Int32N(601)-300
	default:
		victim.Position.X, victim.Position.Y = actor.Position.X+r.Int32N(101)-50, actor.Position.Y+r.Int32N(101)-50
	}
	victim.Position.Z = []int32{7, 7, 6, 8}[r.IntN(4)]
	if r.IntN(3) == 0 {
		victim.Position.X, victim.Position.Y = 32004+r.Int32N(6), 32004+r.Int32N(9)
	}
	victim.Start.X, victim.Start.Y, victim.Start.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), 7
	for _, right := range []int32{7, 8, 14, 57, 73, 79} {
		w.rights[fmt.Sprintf("%d:%d", actor.ID, right)] = r.IntN(4) != 0
	}
	w.realProf[actor] = []uint8{0, 1, 2, 4, 9, 10, 13}[r.IntN(7)]
	w.fields(actor)
	w.fields(victim)
	w.writeCombat(actor)
	w.setSkill(actor, 3, []int32{0, 50, 500, 2000}[r.IntN(4)], 3000) // a mana
	w.setSkill(actor, 22, 100, 200)                                  // a alma
	w.questSeq = []int32{r.Int32N(10)}
	w.kickSeq = []int32{[]int32{0, 0, 1}[r.IntN(3)]}
	w.moveSeq = []int32{[]int32{0, 0, 0, 23}[r.IntN(4)]}
	w.lists = map[string]string{"ShowGuestList": "Guest A\nGuest B", "ShowSubownerList": "", "ShowNameDoor": "Somebody"}
	w.ident = nil
	switch r.IntN(6) {
	case 0:
		w.ident = [][2]any{{int32(-1), nil}}
	case 1:
		w.ident = [][2]any{{int32(-2), victim}}
	case 2:
		w.ident = [][2]any{{int32(0), actor}}
	default:
		w.ident = [][2]any{{int32(0), victim}}
	}
	w.pushAt()
	var aa any = w.addr[actor]
	ga := actor
	if r.IntN(25) == 0 {
		aa, ga = int32(0), nil
	}
	str := func(s *string) any {
		if s == nil {
			return int32(0)
		}
		return emuclient.Str(*s)
	}
	name := pick(r, "Someone", "Someone", "")
	mana, soul := []int32{0, 10, 100, 600}[r.IntN(4)], []int32{0, 0, 3}[r.IntN(3)]
	var o emuclient.Result
	var res result.Result
	switch op := r.IntN(26); op {
	case 0, 21, 22, 23, 24, 25:
		where += fmt.Sprintf(" FindPerson(%v → %v, %d,%d, %q)", actor.Position, victim.Position, mana, soul, deref(name))
		o = call(t, w.emu, "_Z10FindPersonP9TCreatureiiPc", aa, mana, soul, str(name))
		res = w.magic.FindPerson(ga, mana, soul, name, w)
	case 1:
		where += " GetPosition"
		o = call(t, w.emu, "_Z11GetPositionP9TCreature", aa)
		res = w.magic.GetPosition(ga, w)
	case 2:
		p := pick(r, "0", "499", "500", "-1", "17", "abc")
		where += fmt.Sprintf(" GetQuestValue(%q)", deref(p))
		o = call(t, w.emu, "_Z13GetQuestValueP9TCreaturePc", aa, str(p))
		res = w.magic.GetQuestValue(ga, p, w)
	case 3:
		p1, p2 := pick(r, "0", "499", "500", "-1", "17"), pick(r, "3", "-7", "x")
		where += fmt.Sprintf(" SetQuestValue(%q, %q)", deref(p1), deref(p2))
		o = call(t, w.emu, "_Z13SetQuestValueP9TCreaturePcS1_", aa, str(p1), str(p2))
		res = w.magic.SetQuestValue(ga, p1, p2, w)
	case 4:
		where += " ClearQuestValues"
		o = call(t, w.emu, "_Z16ClearQuestValuesP9TCreature", aa)
		res = w.magic.ClearQuestValues(ga, w)
	case 5:
		p1, p2 := pick(r, "0", "1", "5", "24", "25", "-1", "100", "abc"), pick(r, "0", "10", "-5", "1000")
		where += fmt.Sprintf(" CreateKnowledge(%q, %q)", deref(p1), deref(p2))
		o = call(t, w.emu, "_Z15CreateKnowledgeP9TCreaturePcS1_", aa, str(p1), str(p2))
		res = w.magic.CreateKnowledge(ga, p1, p2, w)
	case 6:
		p := pick(r, "male", "FEMALE", "none", "knight", "Paladin", "sorcerer", "druid", "promote", "promote", "mage")
		where += fmt.Sprintf(" ChangeProfession(%q, real %d)", deref(p), w.realProf[actor])
		o = call(t, w.emu, "_Z16ChangeProfessionP9TCreaturePc", aa, str(p))
		res = w.magic.ChangeProfession(ga, p, w)
	case 7:
		where += fmt.Sprintf(" EditGuests(%v)", actor.Position)
		o = call(t, w.emu, "_Z10EditGuestsP9TCreature", aa)
		res = w.magic.EditGuests(ga, w)
	case 8:
		where += fmt.Sprintf(" EditSubowners(%v)", actor.Position)
		o = call(t, w.emu, "_Z13EditSubownersP9TCreature", aa)
		res = w.magic.EditSubowners(ga, w)
	case 9:
		if name != nil && *name == "" || len(w.ident) > 0 && w.ident[0][1] == nil && w.ident[0][0].(int32) == 0 {
			return
		}
		where += fmt.Sprintf(" KickGuest(%q, %v)", deref(name), victim.Position)
		o = call(t, w.emu, "_Z9KickGuestP9TCreaturePc", aa, str(name))
		res = w.magic.KickGuest(ga, name, w)
	case 10:
		where += fmt.Sprintf(" EditNameDoor(%v dir %d)", actor.Position, actor.Direction)
		o = call(t, w.emu, "_Z12EditNameDoorP9TCreature", aa)
		res = w.magic.EditNameDoor(ga, w)
	case 11, 12, 13, 14, 15, 16, 17:
		reason := pick(r, "spam", "spam")
		switch op {
		case 11:
			where += " Notation"
			o = call(t, w.emu, "_Z8NotationP9TCreaturePcS1_", aa, str(name), str(reason))
			res = w.magic.Notation(ga, name, reason, w)
		case 12:
			where += " NameLock"
			o = call(t, w.emu, "_Z8NameLockP9TCreaturePc", aa, str(name))
			res = w.magic.NameLock(ga, name, w)
		case 13:
			where += " BanishAccount"
			o = call(t, w.emu, "_Z13BanishAccountP9TCreaturePciS1_", aa, str(name), 3, str(reason))
			res = w.magic.BanishAccount(ga, name, 3, reason, w)
		case 14:
			where += " DeleteAccount"
			o = call(t, w.emu, "_Z13DeleteAccountP9TCreaturePcS1_", aa, str(name), str(reason))
			res = w.magic.DeleteAccount(ga, name, reason, w)
		case 15:
			where += " BanishCharacter"
			o = call(t, w.emu, "_Z15BanishCharacterP9TCreaturePciS1_", aa, str(name), 7, str(reason))
			res = w.magic.BanishCharacter(ga, name, 7, reason, w)
		case 16:
			where += " DeleteCharacter"
			o = call(t, w.emu, "_Z15DeleteCharacterP9TCreaturePcS1_", aa, str(name), str(reason))
			res = w.magic.DeleteCharacter(ga, name, reason, w)
		default:
			where += " IPBanishment"
			o = call(t, w.emu, "_Z12IPBanishmentP9TCreaturePcS1_", aa, str(name), str(reason))
			res = w.magic.IPBanishment(ga, name, reason, w)
		}
	case 18:
		where += " SetNameRule"
		o = call(t, w.emu, "_Z11SetNameRuleP9TCreaturePc", aa, str(name))
		res = w.magic.SetNameRule(ga, name, w)
	case 19:
		where += fmt.Sprintf(" KickPlayer(%q)", deref(name))
		o = call(t, w.emu, "_Z10KickPlayerP9TCreaturePc", aa, str(name))
		res = w.magic.KickPlayer(ga, name, w)
	default:
		where += fmt.Sprintf(" HomeTeleport(%q → %v)", deref(name), victim.Start)
		o = call(t, w.emu, "_Z12HomeTeleportP9TCreaturePc", aa, str(name))
		res = w.magic.HomeTeleport(ga, name, w)
	}
	var logs []string
	for _, x := range o.Output {
		if len(x[0]) > 4 && x[0][:4] == "log:" {
			logs = append(logs, x[0][4:]+": "+x[1])
		}
	}
	if fmt.Sprint(logs) != fmt.Sprint(w.logs) {
		t.Fatalf("%s: logs Go %q, original %q", where, w.logs, logs)
	}
	w.logs = nil
	w.sameAt(where, res, o, actor, victim)
	w.compareSkillList(where, actor, 0, 1, 3, 6, 7, 8)
}

func TestMagicAdminAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 481, 482, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newAdWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.adStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
