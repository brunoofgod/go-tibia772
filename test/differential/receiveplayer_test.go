package differential

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O jogador e o grupo (receiving.c, fatia 4): a roupa, os textos, as
// táticas, o ataque, o grupo, os amigos e sair do jogo, no mundo da fatia
// 3b, com a roupa do jogador na memória do emulador (comparada depois de
// cada comando) e o resto como stubs que registram.

const (
	rpOrgOutfit = 0x254 // OrgOutfit e Outfit, 8 bytes cada
	rpSex       = 0x27c
	rpCombat    = 0xd0
)

type rpWorld struct {
	*ruWorld
	sex       int32
	outfit    [16]byte // OrgOutfit e Outfit
	rights    map[int32]bool
	typeAttrs map[int32]map[item.TypeAttribute]uint32
	instAttrs map[string]uint32
	leader    uint32
	logoutRet []int32
	pthrows   map[string]*[]int32
}

func newRpWorld(t *testing.T, emu *emuclient.Client) *rpWorld {
	t.Helper()
	w := &rpWorld{ruWorld: newRuWorld(t, emu)}
	for _, fn := range []string{"_Z10CheckRightm5RIGHT", "_Z11SendMessageP11TConnectioniPcz", "_Z10SendOutfitP11TConnection",
		"_Z23AnnounceChangedCreaturemi", "_ZN10ObjectType12getAttributeE13TYPEATTRIBUTE",
		"_ZN6Object12getAttributeE17INSTANCEATTRIBUTE", "_Z8EditTextm6ObjectPc", "_Z12ChangeGueststP7TPlayerPc",
		"_Z15ChangeSubownerstP7TPlayerPc", "_Z14ChangeNameDoor6ObjectP7TPlayerPc", "_ZN7TCombat13SetAttackModeEh",
		"_ZN7TCombat12SetChaseModeEh", "_ZN7TCombat13SetSecureModeEh", "_ZN7TCombat13SetAttackDestEmb",
		"_ZN9TCreature10ToDoAttackEv", "_ZN7TCombat10StopAttackEi", "_Z13InviteToPartymm", "_Z9JoinPartymm",
		"_Z16RevokeInvitationmm", "_Z14PassLeadershipmm", "_Z10LeavePartymb", "_ZN7TPlayer14GetPartyLeaderEb",
		"_ZN7TPlayer8AddBuddyEPc", "_ZN7TPlayer11RemoveBuddyEm", "_ZN9TCreature14LogoutPossibleEv",
		"_ZN11TConnection6LogoutEib", "_Z12SendSnapbackP11TConnection"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

type rpEnv struct {
	ruEnv
	p *rpWorld
}

func (e rpEnv) pthrow(name string) error {
	if code := popInt(e.p.pthrows[name]); code != 0 {
		return result.Result(code)
	}
	return nil
}
func (e rpEnv) combat() uint32 { return e.w.pAddr + rpCombat }
func (e rpEnv) CheckRight(id uint32, right int32) bool {
	e.rec("CheckRight", map[string]any{"char": id, "right": right})
	return id == e.w.player.ID && e.p.rights[right]
}
func (e rpEnv) SendMessage(_ decode.Conn, mode int32, text string) {
	e.rec("SendMessage", map[string]any{"conn": e.w.conn, "mode": mode, "text": text})
}
func (e rpEnv) SendOutfit(decode.Conn) { e.rec("SendOutfit", map[string]any{"conn": e.w.conn}) }
func (e rpEnv) OutfitIsOriginal(*creature.Creature) bool {
	return bytes.Equal(e.p.outfit[:8], e.p.outfit[8:])
}
func rpRaw(id uint16, colors [4]byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(id))
	return append(b, colors[:]...)
}
func (e rpEnv) SetOutfit(_ *creature.Creature, id uint16, colors [4]byte) {
	copy(e.p.outfit[8:], rpRaw(id, colors))
}
func (e rpEnv) SetOriginalOutfit(_ *creature.Creature, id uint16, colors [4]byte) {
	copy(e.p.outfit[:8], rpRaw(id, colors))
}
func (e rpEnv) AnnounceChangedCreature(id uint32, kind int32) {
	e.rec("AnnounceChangedCreature", map[string]any{"id": id, "kind": kind})
}
func (e rpEnv) TypeOf(obj world.Object) item.ObjectType { return e.w.cat.Type(int32(obj)) }
func (e rpEnv) TypeAttribute(t item.ObjectType, a item.TypeAttribute) uint32 {
	return e.p.typeAttrs[t.ID()][a]
}
func (e rpEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.p.instAttrs[fmt.Sprintf("%d:%d", obj, a)]
}
func (e rpEnv) EditText(id uint32, obj world.Object, text string) error {
	e.rec("EditText", map[string]any{"cr": id, "obj": uint32(obj), "text": text})
	return e.pthrow("EditText")
}
func (e rpEnv) ChangeGuests(house uint16, _ *creature.Creature, text string) error {
	e.rec("ChangeGuests", map[string]any{"house": house, "cr": e.w.pAddr, "text": text})
	return e.pthrow("ChangeGuests")
}
func (e rpEnv) ChangeSubowners(house uint16, _ *creature.Creature, text string) error {
	e.rec("ChangeSubowners", map[string]any{"house": house, "cr": e.w.pAddr, "text": text})
	return e.pthrow("ChangeSubowners")
}
func (e rpEnv) ChangeNameDoor(obj world.Object, _ *creature.Creature, text string) error {
	e.rec("ChangeNameDoor", map[string]any{"obj": uint32(obj), "cr": e.w.pAddr, "text": text})
	return e.pthrow("ChangeNameDoor")
}
func (e rpEnv) SetAttackMode(_ *creature.Creature, mode uint8) {
	e.rec("SetAttackMode", map[string]any{"combat": e.combat(), "mode": mode})
}
func (e rpEnv) SetChaseMode(_ *creature.Creature, mode uint8) {
	e.rec("SetChaseMode", map[string]any{"combat": e.combat(), "mode": mode})
}
func (e rpEnv) SetSecureMode(_ *creature.Creature, mode uint8) {
	e.rec("SetSecureMode", map[string]any{"combat": e.combat(), "mode": mode})
}
func (e rpEnv) SetAttackDest(_ *creature.Creature, id uint32, follow bool) {
	e.rec("SetAttackDest", map[string]any{"combat": e.combat(), "id": id, "follow": b01(follow)})
}
func (e rpEnv) ToDoAttack(*creature.Creature) error {
	e.rec("ToDoAttack", map[string]any{"cr": e.w.pAddr})
	return e.pthrow("ToDoAttack")
}
func (e rpEnv) StopAttack(_ *creature.Creature, delay int32) {
	e.rec("StopAttack", map[string]any{"combat": e.combat(), "delay": delay})
}
func (e rpEnv) InviteToParty(id, guest uint32) {
	e.rec("InviteToParty", map[string]any{"cr": id, "guest": guest})
}
func (e rpEnv) JoinParty(id, host uint32) { e.rec("JoinParty", map[string]any{"cr": id, "host": host}) }
func (e rpEnv) RevokeInvitation(id, guest uint32) {
	e.rec("RevokeInvitation", map[string]any{"cr": id, "guest": guest})
}
func (e rpEnv) PassLeadership(id, member uint32) {
	e.rec("PassLeadership", map[string]any{"cr": id, "member": member})
}
func (e rpEnv) LeaveParty(id uint32, flag bool) {
	e.rec("LeaveParty", map[string]any{"char": id, "flag": b01(flag)})
}
func (e rpEnv) PartyLeader(*creature.Creature) uint32 {
	e.rec("GetPartyLeader", map[string]any{"cr": e.w.pAddr, "former": 0})
	return e.p.leader
}
func (e rpEnv) AddBuddy(_ *creature.Creature, name string) {
	e.rec("AddBuddy", map[string]any{"cr": e.w.pAddr, "name": name})
}
func (e rpEnv) RemoveBuddy(_ *creature.Creature, id uint32) {
	e.rec("RemoveBuddy", map[string]any{"cr": e.w.pAddr, "id": id})
}
func (e rpEnv) LogoutPossible(*creature.Creature) int32 {
	e.rec("LogoutPossible", map[string]any{"cr": e.w.pAddr})
	return popInt(&e.p.logoutRet)
}
func (e rpEnv) Logout(_ decode.Conn, delay int32, flag bool) {
	e.rec("ConnectionLogout", map[string]any{"conn": e.w.conn, "delay": delay, "flag": b01(flag)})
}
func (e rpEnv) SendSnapback(decode.Conn) { e.rec("SendSnapback", map[string]any{"conn": e.w.conn}) }

// rpPrepare sorteia o sexo, as roupas, os direitos, os objetos de texto, o
// grupo e os RESULT.
func (w *rpWorld) rpPrepare(r *rand.Rand, k int) {
	w.ruPrepare(r)
	w.sex = r.Int32N(3)
	for i := 0; i < 2; i++ {
		id := uint32([]int{0x80, 0x84, 0x88, 0x8c, 0}[r.IntN(5)])
		binary.LittleEndian.PutUint32(w.outfit[8*i:], id)
		for j := 4; j < 8; j++ {
			w.outfit[8*i+j] = byte(r.IntN(0x85))
		}
	}
	if r.IntN(2) == 0 {
		copy(w.outfit[8:], w.outfit[:8])
	}
	mem := append([]byte{}, w.outfit[:]...)
	if err := w.emu.Write(w.pAddr+rpOrgOutfit, mem); err != nil {
		w.t.Fatal(err)
	}
	if err := w.emu.Write(w.pAddr+rpSex, le32(w.sex)); err != nil {
		w.t.Fatal(err)
	}
	w.rights = map[int32]bool{0: r.IntN(2) == 0, 71: r.IntN(3) == 0}
	var rights []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, fmt.Sprintf("%d:%d", w.player.ID, k))
		}
	}
	// os objetos 1000 a 1019 (o tipo falso é o próprio objeto): os flags de
	// texto e porta, os tamanhos e o texto
	objects := w.extra["Objects"].(map[string]any)
	w.typeAttrs, w.instAttrs = map[int32]map[item.TypeAttribute]uint32{}, map[string]uint32{}
	inst := map[string]any{}
	for o := int32(1000); o < 1020; o++ {
		var fl []item.Flag
		for _, f := range []item.Flag{item.FlagWrite, item.FlagWriteOnce, item.FlagNameDoor, item.FlagText} {
			if r.IntN(2) == 0 {
				fl = append(fl, f)
			}
		}
		w.flags[o] = fl
		ints := []int32{}
		for _, f := range fl {
			ints = append(ints, int32(f))
		}
		ml, mlo := uint32([]int{0, 1, 5, 200, 5000}[r.IntN(5)]), uint32([]int{0, 1, 5, 200}[r.IntN(4)])
		w.typeAttrs[o] = map[item.TypeAttribute]uint32{item.AttrMaxLength: ml, item.AttrMaxLengthOnce: mlo}
		objects[fmt.Sprint(o)] = []any{0, ints, map[string]any{fmt.Sprint(int(item.AttrMaxLength)): ml,
			fmt.Sprint(int(item.AttrMaxLengthOnce)): mlo}}
		if r.IntN(2) == 0 {
			k := fmt.Sprintf("%d:%d", o, int(item.InstanceTextString))
			w.instAttrs[k], inst[k] = 7, 7
		}
	}
	w.leader = []uint32{0, 0x40000300, 0x40000501}[r.IntN(3)]
	w.logoutRet = []int32{[]int32{0, 0, 1, 2, 3, -1}[r.IntN(6)]}
	w.pthrows = map[string]*[]int32{}
	q := map[string]any{"CheckRight": append([]string{}, rights...), "InstanceAttr": inst,
		"PartyLeader": map[string]any{fmt.Sprint(w.pAddr): w.leader}, "LogoutPossibleRet": append([]int32{}, w.logoutRet...)}
	for _, n := range []string{"EditText", "ChangeGuests", "ChangeSubowners", "ChangeNameDoor", "ToDoAttack"} {
		s := []int32{0}
		if r.IntN(4) == 0 {
			s = []int32{1 + r.Int32N(61)}
		}
		w.pthrows[n] = &s
		q[n+"Seq"] = append([]int32{}, s...)
	}
	// o ToDoClear só lança em CCancel (nos outros, o original termina)
	clear := []int32{}
	if k == 10 && r.IntN(3) == 0 {
		clear = []int32{1 + r.Int32N(61)}
	}
	q["ToDoClearSeq"] = clear
	for k, v := range w.extra {
		if _, ok := q[k]; !ok {
			q[k] = v
		}
	}
	w.extra = q
	w.rvPrepare(r)
	*w.rvWorld.throws["ToDoClear"] = append([]int32{}, clear...)
	if k == 14 { // CQuitGame não confere a conexão
		w.hasConn = true
	}
}

func (w *rpWorld) rpStep(r *rand.Rand, where string) {
	t := w.t
	k := r.IntN(15)
	w.rpPrepare(r, k)
	env := rpEnv{ruEnv{roEnv{rvEnv{w.rvWorld}, w.roWorld}, w.ruWorld}, w}
	m := decode.Commands{Env: env, Objects: env, Use: env, Player: env}
	var c decode.Conn = w.conn
	conn := w.conn
	if !w.hasConn {
		c, conn = nil, 0
	}
	str := func(b []byte, s string) []byte {
		b = binary.LittleEndian.AppendUint16(b, uint16(len(s)))
		return append(b, s...)
	}
	text := func() string {
		return []string{"", "a", "hello", strings.Repeat("x", 199), strings.Repeat("y", 300), "Bob\nAna"}[r.IntN(6)]
	}
	var pkt []byte
	switch k {
	case 1: // set outfit
		pkt = binary.LittleEndian.AppendUint16(nil, uint16([]int{0x7f, 0x80, 0x83, 0x84, 0x86, 0x87, 0x88, 0x8b, 0x8c, 0x8e, 0x8f, 0}[r.IntN(12)]))
		for j := 0; j < 4; j++ {
			pkt = append(pkt, byte([]int{0, 0x10, 0x84, 0x84, 0x85, 0xff}[r.IntN(6)]))
		}
	case 2: // edit text
		pkt = binary.LittleEndian.AppendUint32(nil, uint32(1000+r.IntN(20)))
		pkt = str(pkt, text())
	case 3: // edit list
		pkt = []byte{byte(r.IntN(5))}
		pkt = binary.LittleEndian.AppendUint32(pkt, []uint32{uint32(1000 + r.IntN(20)), 7, 70000}[r.IntN(3)])
		pkt = str(pkt, text())
	case 4: // tactics
		pkt = []byte{byte(r.IntN(5)), byte(r.IntN(3)), byte(r.IntN(3))}
	case 5, 6, 7, 8, 9, 13: // um id
		id := w.crs[r.IntN(len(w.crs))].ID
		if r.IntN(6) == 0 {
			id = 0x7777
		}
		pkt = binary.LittleEndian.AppendUint32(nil, id)
	case 12: // add buddy
		pkt = str(nil, []string{"", "Bob", "Ana Smith"}[r.IntN(3)])
	}
	if r.IntN(10) == 0 && len(pkt) > 0 {
		pkt = pkt[:r.IntN(len(pkt))]
	}
	if err := w.emu.Write(w.data, append(pkt, make([]byte, 4)...)); err != nil {
		t.Fatal(err)
	}
	rbAddr := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", w.data, len(pkt)).addr
	rb := stream.NewReadBuffer(pkt)
	follow := r.IntN(2) == 0
	cmds := []struct {
		name, fn string
		args     []any
		run      func() error
	}{
		{"CGetOutfit", "_Z10CGetOutfitP11TConnection", nil, func() error { m.CGetOutfit(c); return nil }},
		{"CSetOutfit", "_Z10CSetOutfitP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CSetOutfit(c, rb) }},
		{"CEditText", "_Z9CEditTextP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CEditText(c, rb) }},
		{"CEditList", "_Z9CEditListP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CEditList(c, rb) }},
		{"CSetTactics", "_Z11CSetTacticsP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CSetTactics(c, rb) }},
		{"CAttack", "_Z7CAttackP11TConnectionR11TReadBufferb", []any{rbAddr, b01(follow)}, func() error { return m.CAttack(c, rb, follow) }},
		{"CInviteToParty", "_Z14CInviteToPartyP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CInviteToParty(c, rb) }},
		{"CJoinParty", "_Z10CJoinPartyP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CJoinParty(c, rb) }},
		{"CRevokeInvitation", "_Z17CRevokeInvitationP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CRevokeInvitation(c, rb) }},
		{"CPassLeadership", "_Z15CPassLeadershipP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CPassLeadership(c, rb) }},
		{"CCancel", "_Z7CCancelP11TConnection", nil, func() error { return m.CCancel(c) }},
		{"CLeaveParty", "_Z11CLeavePartyP11TConnection", nil, func() error { m.CLeaveParty(c); return nil }},
		{"CAddBuddy", "_Z9CAddBuddyP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CAddBuddy(c, rb) }},
		{"CRemoveBuddy", "_Z12CRemoveBuddyP11TConnectionR11TReadBuffer", []any{rbAddr}, func() error { return m.CRemoveBuddy(c, rb) }},
		{"CQuitGame", "_Z9CQuitGameP11TConnection", nil, func() error { m.CQuitGame(c); return nil }},
	}
	cmd := cmds[k]
	where += " " + cmd.name
	o := call(t, w.emu, cmd.fn, append([]any{conn}, cmd.args...)...)
	w.player.Sex = w.sex
	w.rvCompare(where, o, -1, false, cmd.run())
	got, err := w.emu.Read(w.pAddr+rpOrgOutfit, 16)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, w.outfit[:]) {
		t.Fatalf("%s: a roupa (original e atual) Go % x, original % x", where, w.outfit, got)
	}
}

func TestReceivingPlayerAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 200
	}
	inShards(t, 2, worlds, 11301, 193, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		w := newRpWorld(t, emu)
		for k := lo; k < hi; k++ {
			for i := 0; i < ops; i++ {
				w.rpStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
