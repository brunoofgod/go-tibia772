package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Um TPlayer falso na memória do emulador: só os campos que a lista de
// jogadores lê.
const (
	plSize       = 0x400
	plSkills     = 0x4   // TSkillBase: Skills[0] é o nível
	plID         = 0x208 // ID
	plName       = 0x214 // Name
	plPos        = 0x270 // posX, posY, posZ
	plType       = 0x28c // tipo (0 = jogador)
	plProf       = 0x316 // Profession
	plConn       = 0x318 // Connection
	plData       = 0x3ac // PlayerData
	plRequest    = 0x3c0 // Request
	plRequestTS  = 0x3c4 // RequestTimestamp
	plRequestGM  = 0x3c8 // RequestProcessingGamemaster
	pdBuddies    = 0xfc4 // TPlayerData.Buddies
	pdBuddy      = 0xfc8 // TPlayerData.Buddy[100]
	pdBuddyName  = 0x1158
	pdSizeBytes  = 7628
	playerList   = 0x081ef7a0 // PlayerList
	firstFree    = 0x081ef7c0 // FirstFreePlayer
	roundNr      = 0x08126908 // RoundNr
	delInList    = 0x080ab410 // TPlayer::DelInList, no lugar do delete
	plEmuNow     = 1147953600 // o time() do emulador
	plVectorElem = "_ZN6vectorIP7TPlayerEclEi"
)

// plLog são as mensagens do lado Go.
type plLog struct{ errors, prints, logs []string }

func (l *plLog) Error(s string)             { l.errors = append(l.errors, s) }
func (l *plLog) Print(_ int32, text string) { l.prints = append(l.prints, text) }
func (l *plLog) Log(file, text string)      { l.logs = append(l.logs, file+": "+text) }

type noLock struct{}

func (noLock) Lock()   {}
func (noLock) Unlock() {}

// plWorld é a lista de jogadores dos dois lados.
type plWorld struct {
	t       *testing.T
	emu     *emuclient.Client
	r       *rand.Rand
	log     *plLog
	list    *player.List
	calls   []string
	addr    map[*player.Online]uint32
	dataAt  map[*player.Online]uint32
	rights  map[string]bool // "id:direito"
	others  map[uint32]bool // IDs de criaturas que não são jogadores
	dyn     map[uint32]string
	round   uint32
	vtable  uint32
	hasNull bool
}

// canon é a chamada num formato igual dos dois lados (as chaves em ordem).
func canon(m map[string]any) string {
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// fromLatin1 é o texto como o stub o decodifica (Latin-1).
func fromLatin1(s string) string {
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}

func (w *plWorld) rec(fn string, args map[string]any) {
	args["fn"] = fn
	for k, v := range args {
		switch x := v.(type) {
		case string:
			args[k] = fromLatin1(x)
		case []any:
			for i, e := range x {
				if s, ok := e.(string); ok {
					x[i] = fromLatin1(s)
				}
			}
		}
	}
	w.calls = append(w.calls, canon(args))
}

func (w *plWorld) CheckRight(id uint32, r player.Right) bool {
	w.rec("CheckRight", map[string]any{"char": id, "right": int(r)})
	return w.rights[fmt.Sprintf("%d:%d", id, r)]
}

// conn é o endereço da conexão (0 = NULL).
func conn(c any) uint32 {
	if c == nil {
		return 0
	}
	return c.(uint32)
}

func b01(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (w *plWorld) SendCloseRequest(c any) { w.rec("SendCloseRequest", map[string]any{"conn": conn(c)}) }
func (w *plWorld) SendBuddyData(c any, id uint32, name string, online bool) {
	w.rec("SendBuddyData", map[string]any{"conn": conn(c), "id": id, "name": name, "online": b01(online)})
}
func (w *plWorld) SendBuddyStatus(c any, id uint32, online bool) {
	w.rec("SendBuddyStatus", map[string]any{"conn": conn(c), "id": id, "online": b01(online)})
}
func (w *plWorld) SendTalk(c any, id uint32, name string, mode int32, text string, data int32) {
	w.rec("SendTalk", map[string]any{"conn": conn(c), "id": id, "name": name, "mode": mode, "text": text, "data": data})
}
func (w *plWorld) GetDynamicString(id uint32) string { return w.dyn[id] }

func (w *plWorld) FindCreature(id uint32) (*player.Online, bool) {
	for _, p := range w.list.Players {
		if p != nil && p.ID == id {
			return p, true
		}
	}
	return nil, w.others[id]
}

func (w *plWorld) order(n int32, names []string, levels, profs []int32) {
	ns, ls, ps := []any{}, []any{}, []any{}
	for i := range names {
		ns, ls, ps = append(ns, names[i]), append(ls, levels[i]), append(ps, profs[i])
	}
	w.rec("PlayerlistOrder", map[string]any{"n": n, "names": ns, "levels": ls, "professions": ps})
}

func (w *plWorld) read(addr uint32, n int) []byte {
	b, err := w.emu.Read(addr, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *plWorld) write(addr uint32, b []byte) {
	if err := w.emu.Write(addr, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *plWorld) alloc(n int, b []byte) uint32 {
	a, err := w.emu.Alloc(n, b)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func (w *plWorld) u32(addr uint32) uint32 { return binary.LittleEndian.Uint32(w.read(addr, 4)) }

// elem é o endereço da posição i de PlayerList (o operator() do original).
func (w *plWorld) elem(i int) uint32 {
	return call(w.t, w.emu, plVectorElem, uint32(playerList), int32(i)).EAX
}

// same compara as chamadas, os erros, os prints e os Log desde a última vez.
func (w *plWorld) same(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var out strings.Builder
	var logs, calls []string
	for _, x := range o.Output {
		switch {
		case x[0] == "stdout":
			out.WriteString(x[1])
		case strings.HasPrefix(x[0], "log:"):
			logs = append(logs, x[0][4:]+": "+x[1])
		case x[0] == "call":
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	if g, e := strings.Join(calls, "\n"), strings.Join(w.calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, e, g)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.log.errors, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.log.errors, o.Errors())
	}
	if out.String() != strings.Join(w.log.prints, "") {
		t.Fatalf("%s: print Go %q, original %q", where, w.log.prints, out.String())
	}
	if strings.Join(logs, "|") != strings.Join(w.log.logs, "|") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.log.logs, logs)
	}
	w.calls, w.log.errors, w.log.prints, w.log.logs = nil, nil, nil, nil
}

// compare confere a lista, os pedidos e os nomes da lista VIP.
func (w *plWorld) compare(where string) {
	t := w.t
	t.Helper()
	if n := int(int32(w.u32(firstFree))); n != len(w.list.Players) {
		t.Fatalf("%s: FirstFreePlayer Go %d, original %d", where, len(w.list.Players), n)
	}
	for i, p := range w.list.Players {
		g := w.u32(w.elem(i))
		e := uint32(0)
		if p != nil {
			e = w.addr[p]
		}
		if g != e {
			t.Fatalf("%s: PlayerList[%d] Go %#x, original %#x", where, i, e, g)
		}
	}
	for p, a := range w.addr {
		if got := w.u32(a + plRequest); got != p.Request {
			t.Fatalf("%s: Request de %s Go %d, original %d", where, p.Name, p.Request, got)
		}
		if p.Data == nil {
			continue
		}
		d := w.dataAt[p]
		for j, b := range p.Data.Buddies {
			if g := cstr(w.read(d+pdBuddyName+30*uint32(j), 30)); g != b.Name {
				t.Fatalf("%s: BuddyName[%d] de %s Go %q, original %q", where, j, p.Name, b.Name, g)
			}
		}
	}
}

var plNames = []string{"Hagbard", "hagbard", "Hag", "Eremo", "Eremit", "Ab", "Ab\xe4", "\xc4bel", "Gm Uruk", "Uruk", "Quentin",
	"Hagbard Celine", "x", "Max Mustermann der Zweite"}

// newPlWorld monta n jogadores (e, com hasNull, entradas NULL na lista).
func newPlWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *plWorld {
	t.Helper()
	w := &plWorld{t: t, emu: emu, r: r, log: &plLog{}, addr: map[*player.Online]uint32{},
		dataAt: map[*player.Online]uint32{}, rights: map[string]bool{}, others: map[uint32]bool{}, dyn: map[uint32]string{}}
	w.list = &player.List{Mutex: noLock{}, Log: w.log}
	w.hasNull = r.IntN(6) == 0
	w.vtable = w.alloc(16, binary.LittleEndian.AppendUint32(make([]byte, 4), delInList))
	n := r.IntN(10)
	if r.IntN(15) == 0 {
		n = 0
	}
	ids := map[uint32]bool{}
	for i := 0; i < n; i++ {
		if w.hasNull && r.IntN(3) == 0 {
			w.list.Players = append(w.list.Players, nil)
			continue
		}
		id := 0x40000000 + r.Uint32N(30)
		for ids[id] {
			id++
		}
		ids[id] = true
		w.list.Players = append(w.list.Players, w.newPlayer(id))
	}
	// alguns IDs de criaturas que não são jogadores
	for k := 0; k < 2; k++ {
		w.others[0x40000000+r.Uint32N(40)+100] = true
	}
	// os direitos
	for _, p := range w.list.Players {
		if p == nil {
			continue
		}
		for _, rt := range []player.Right{player.RightPremiumAccount, player.RightReadGamemasterChannel, player.RightNoStatistics} {
			if r.IntN(4) == 0 {
				w.rights[fmt.Sprintf("%d:%d", p.ID, rt)] = true
			}
		}
	}
	for k := 0; k < 3; k++ { // de quem não está no jogo
		w.rights[fmt.Sprintf("%d:%d", 0x40000000+r.Uint32N(60), player.RightNoStatistics)] = true
	}
	for i, p := range w.list.Players {
		a := uint32(0)
		if p != nil {
			a = w.addr[p]
		}
		w.write(w.elem(i), le32(int32(a)))
	}
	w.write(firstFree, le32(int32(len(w.list.Players))))
	w.round = r.Uint32N(100000)
	w.write(roundNr, le32(int32(w.round)))
	for p := range w.addr { // as listas VIP, já com todos os IDs
		w.newBuddies(p)
	}
	w.pushEnv()
	return w
}

// newPlayer cria um jogador dos dois lados.
func (w *plWorld) newPlayer(id uint32) *player.Online {
	r := w.r
	sk := &skill.Skill{Act: r.Int32N(200), Min: r.Int32N(3), DAct: r.Int32N(5) - 2, MDAct: r.Int32N(5) - 2}
	skb := make([]byte, 72)
	for off, v := range map[int]int32{4: sk.DAct, 8: sk.MDAct, 20: sk.Act, 28: sk.Min} {
		binary.LittleEndian.PutUint32(skb[off:], uint32(v))
	}
	base := &skill.Base{}
	base.Skills[0] = sk
	p := &player.Online{ID: id, Name: plNames[r.IntN(len(plNames))], Profession: []uint8{0, 1, 2, 3, 4, 11, 12, 13, 14, 9, 10, 20}[r.IntN(12)],
		Skills: base, Position: world.Point{X: r.Int32N(65536), Y: r.Int32N(65536), Z: r.Int32N(16)}}
	if r.IntN(5) != 0 {
		p.Connection = 0x7000 + r.Uint32N(1000)*16
	}
	mem := make([]byte, plSize)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(mem[off:], v) }
	put(0, w.vtable)
	put(plSkills, w.alloc(72, skb))
	put(plID, id)
	copy(mem[plName:plName+29], p.Name)
	put(plPos, uint32(p.Position.X))
	put(plPos+4, uint32(p.Position.Y))
	put(plPos+8, uint32(p.Position.Z))
	mem[plProf] = p.Profession
	if p.Connection != nil {
		put(plConn, p.Connection.(uint32))
	}
	a := w.alloc(plSize, mem)
	w.addr[p] = a
	if r.IntN(6) != 0 {
		p.Data = &player.Data{}
		w.dataAt[p] = w.alloc(pdSizeBytes, make([]byte, pdSizeBytes))
		w.write(a+plData, le32(int32(w.dataAt[p])))
	}
	w.randomRequest(p)
	return p
}

// newBuddies sorteia a lista VIP de p (IDs de quem está no jogo ou não; o
// nome atual, outro ou vazio).
func (w *plWorld) newBuddies(p *player.Online) {
	r := w.r
	if p.Data == nil {
		return
	}
	var ids []uint32
	for q := range w.addr {
		ids = append(ids, q.ID)
	}
	slices.Sort(ids)
	p.Data.Buddies = nil
	for n := r.IntN(6); n > 0; n-- {
		id := 0x40000000 + r.Uint32N(40)
		if len(ids) > 0 && r.IntN(2) == 0 {
			id = ids[r.IntN(len(ids))]
		}
		p.Data.Buddies = append(p.Data.Buddies, player.Buddy{ID: id, Name: plNames[r.IntN(len(plNames))]})
	}
	d := w.dataAt[p]
	b := make([]byte, 4+4*100)
	binary.LittleEndian.PutUint32(b, uint32(len(p.Data.Buddies)))
	names := make([]byte, 30*100)
	for j, x := range p.Data.Buddies {
		binary.LittleEndian.PutUint32(b[4+4*j:], x.ID)
		copy(names[30*j:30*j+29], x.Name)
	}
	w.write(d+pdBuddies, b)
	w.write(d+pdBuddyName, names)
}

// randomRequest sorteia o pedido de ajuda de p.
func (w *plWorld) randomRequest(p *player.Online) {
	r := w.r
	p.Request, p.RequestTimestamp, p.RequestProcessingGamemaster = 0, 0, 0
	if r.IntN(2) == 0 {
		p.Request = 1 + r.Uint32N(50)
		w.dyn[p.Request] = []string{"help me", "Ich habe ein Problem.", "", "\xe4\xf6\xfc"}[r.IntN(4)]
		p.RequestTimestamp = r.Int32N(100000) - 1000
		if r.IntN(3) == 0 {
			p.RequestTimestamp = []int32{5, 5, 7}[r.IntN(3)] // empates
		}
		if r.IntN(3) == 0 {
			p.RequestProcessingGamemaster = 0x40000000 + r.Uint32N(30)
		}
	}
	a := w.addr[p]
	w.write(a+plRequest, le32(int32(p.Request)))
	w.write(a+plRequestTS, le32(p.RequestTimestamp))
	w.write(a+plRequestGM, le32(int32(p.RequestProcessingGamemaster)))
}

// pushEnv manda os direitos, as criaturas e os textos para os stubs.
func (w *plWorld) pushEnv() {
	var rights []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, k)
		}
	}
	creatures := map[string]any{}
	for p, a := range w.addr {
		creatures[fmt.Sprint(p.ID)] = a
	}
	for id := range w.others {
		mem := make([]byte, plSize)
		binary.LittleEndian.PutUint32(mem[plType:], 1)
		creatures[fmt.Sprint(id)] = w.alloc(plSize, mem)
	}
	dyn := map[string]any{}
	for id, s := range w.dyn {
		dyn[fmt.Sprint(id)] = fromLatin1(s) // o JSON leva Unicode; o stub volta a Latin-1
	}
	if err := w.emu.QMData(map[string]any{"CheckRight": rights, "GetCreatureID": creatures, "DynamicString": dyn}); err != nil {
		w.t.Fatal(err)
	}
}

// someName é um nome para procurar: de um jogador (com outras maiúsculas,
// pela metade), um que não existe.
func (w *plWorld) someName() string {
	r := w.r
	n := plNames[r.IntN(len(plNames))]
	switch r.IntN(5) {
	case 0:
		n = strings.ToUpper(n)
	case 1:
		if len(n) > 1 {
			n = n[:1+r.IntN(len(n)-1)]
		}
	case 2:
		n = []string{"Nobody", "hagbard ", "HAG", "Ab", "~"}[r.IntN(5)]
	}
	return n
}

// someID é um ID: de um jogador, de outra criatura ou nenhum.
func (w *plWorld) someID() uint32 {
	r := w.r
	if r.IntN(4) == 0 {
		for id := range w.others {
			return id
		}
	}
	return 0x40000000 + r.Uint32N(40)
}

// player é um jogador sorteado (nil se não há nenhum).
func (w *plWorld) player() *player.Online {
	var ps []*player.Online
	for _, p := range w.list.Players {
		if p != nil {
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return nil
	}
	return ps[w.r.IntN(len(ps))]
}

// logout é o delete do TPlayer no lado Go: o que DelInList faz.
func (w *plWorld) logout(p *player.Online) {
	w.list.NotifyBuddies(p.ID, p.Name, false, w, w)
	i := slices.Index(w.list.Players, p)
	last := len(w.list.Players) - 1
	w.list.Players[i] = w.list.Players[last]
	w.list.Players = w.list.Players[:last]
	delete(w.addr, p)
}

func (w *plWorld) step(i int) bool {
	t, r := w.t, w.r
	where := fmt.Sprintf("#%d", i)
	op := r.IntN(12)
	if w.hasNull && op != 5 && op != 9 && op != 10 && op != 11 && op != 0 {
		return true // os outros leem os campos de uma entrada NULL
	}
	switch op {
	case 0:
		res := call(t, w.emu, "_Z18GetNumberOfPlayersv")
		if int(res.EAXI32) != w.list.Count() {
			t.Fatalf("%s GetNumberOfPlayers: Go %d, original %d", where, w.list.Count(), res.EAXI32)
		}
		w.same(where, res)
	case 1, 3:
		name := w.someName()
		fn, what := "_Z9GetPlayerPc", "GetPlayer"
		if op == 3 {
			fn, what = "_Z14IsPlayerOnlinePc", "IsPlayerOnline"
		}
		res := call(t, w.emu, fn, emuclient.Str(name))
		var got bool
		if op == 1 {
			p := w.list.ByName(name)
			if res.EAX != w.addr[p] {
				t.Fatalf("%s GetPlayer(%q): Go %#x, original %#x", where, name, w.addr[p], res.EAX)
			}
		} else if got = w.list.IsOnline(name); got != (res.EAX&0xff != 0) {
			t.Fatalf("%s IsPlayerOnline(%q): Go %v, original %d", where, name, got, res.EAX)
		}
		w.same(fmt.Sprintf("%s %s(%q)", where, what, name), res)
	case 2:
		id := w.someID()
		res := call(t, w.emu, "_Z9GetPlayerm", id)
		p := w.list.ByID(id, w)
		if res.EAX != w.addr[p] {
			t.Fatalf("%s GetPlayer(%d): Go %#x, original %#x", where, id, w.addr[p], res.EAX)
		}
		w.same(fmt.Sprintf("%s GetPlayer(%d)", where, id), res)
	case 4:
		w.identify(where)
	case 5:
		gm := w.someID()
		if r.IntN(5) == 0 {
			gm = 0
		}
		res := call(t, w.emu, "_Z22CloseProcessedRequestsm", gm)
		w.list.CloseProcessedRequests(gm, w)
		w.same(fmt.Sprintf("%s CloseProcessedRequests(%d)", where, gm), res)
	case 6:
		id, name := w.someID(), w.someName()
		if p := w.player(); p != nil && r.IntN(2) == 0 {
			id = p.ID
		}
		if p := w.player(); p != nil && p.Data != nil && len(p.Data.Buddies) > 0 && r.IntN(2) == 0 {
			id = p.Data.Buddies[r.IntN(len(p.Data.Buddies))].ID // alguém da lista VIP de alguém
		}
		if r.IntN(8) == 0 {
			name = ""
		}
		online := r.IntN(2) == 0
		res := call(t, w.emu, "_Z13NotifyBuddiesmPcb", id, emuclient.Str(name), uint32(b01(online)))
		w.list.NotifyBuddies(id, name, online, w, w)
		w.same(fmt.Sprintf("%s NotifyBuddies(%d,%q,%v)", where, id, name, online), res)
	case 7:
		online := r.IntN(3) != 0
		res := call(t, w.emu, "_Z16CreatePlayerListb", uint32(b01(online)))
		w.list.CreateList(online, w, w.order, func() int64 { return plEmuNow })
		w.same(fmt.Sprintf("%s CreatePlayerList(%v)", where, online), res)
	case 8:
		res := call(t, w.emu, "_Z20PrintPlayerPositionsv")
		w.list.PrintPositions(w)
		w.same(where+" PrintPlayerPositions", res)
	case 9:
		var c any
		arg := uint32(0)
		if r.IntN(6) != 0 {
			arg = 0x9000 + r.Uint32N(100)
			c = arg
		}
		res := call(t, w.emu, "_Z20SendExistingRequestsP11TConnection", arg)
		w.list.SendExistingRequests(c, w.round, w, w)
		w.same(where+" SendExistingRequests", res)
	case 10: // muda pedidos, listas VIP, direitos e a rodada
		for p := range w.addr {
			if r.IntN(3) == 0 {
				w.randomRequest(p)
			}
			if r.IntN(4) == 0 {
				w.newBuddies(p)
			}
		}
		if p := w.player(); p != nil {
			k := fmt.Sprintf("%d:%d", p.ID, []player.Right{0, 14, 81}[r.IntN(3)])
			w.rights[k] = !w.rights[k]
		}
		w.round = r.Uint32()
		w.write(roundNr, le32(int32(w.round)))
		w.pushEnv()
	case 11:
		if w.hasNull && w.player() != nil {
			return true // o DelInList passaria pelas entradas NULL
		}
		res := call(t, w.emu, "_Z16LogoutAllPlayersv")
		w.list.LogoutAll(w.logout)
		w.same(where+" LogoutAllPlayers", res)
		w.compare(where + " LogoutAllPlayers")
		return false
	}
	w.compare(where)
	return true
}

// identify chama IdentifyPlayer com um nome no buffer do emulador, para
// ver o "~" tirado.
func (w *plWorld) identify(where string) {
	t, r := w.t, w.r
	name := w.someName()
	if r.IntN(3) == 0 {
		name += "~"
	}
	exact, ignoreGM := r.IntN(3) == 0, r.IntN(2) == 0
	sentinel := uint32(0xdeadbeef)
	outAddr := w.alloc(4, le32(int32(sentinel)))
	var buf uint32
	var np *string
	switch r.IntN(12) {
	case 0: // NULL
	case 1:
		name = ""
		fallthrough
	default:
		buf = w.alloc(len(name)+1, append([]byte(name), 0))
		np = &name
	}
	res := call(t, w.emu, "_Z14IdentifyPlayerPcbbRP7TPlayer", buf, uint32(b01(exact)), uint32(b01(ignoreGM)), outAddr)
	sent := &player.Online{}
	out := sent
	code := w.list.Identify(np, exact, ignoreGM, &out, w)
	what := fmt.Sprintf("%s IdentifyPlayer(%q,%v,%v)", where, name, exact, ignoreGM)
	if int32(code) != res.EAXI32 {
		t.Fatalf("%s: Go %d, original %d", what, code, res.EAXI32)
	}
	gotOut, wantOut := w.u32(outAddr), sentinel
	if out != sent {
		wantOut = w.addr[out]
	}
	if gotOut != wantOut {
		t.Fatalf("%s: jogador Go %#x, original %#x", what, wantOut, gotOut)
	}
	if np != nil {
		if g := cstr(w.read(buf, len(*np)+2)); g != *np {
			t.Fatalf("%s: nome Go %q, original %q", what, *np, g)
		}
	}
	w.same(what, res)
}

func TestPlayerListAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	for _, fn := range []string{"_Z10CheckRightm5RIGHT", "_Z11GetCreaturem", "_Z16SendCloseRequestP11TConnection",
		"_Z13SendBuddyDataP11TConnectionmPcb", "_Z15SendBuddyStatusP11TConnectionmb", "_Z8SendTalkP11TConnectionmPciS1_i",
		"_Z15PlayerlistOrderiPcPiS0_", "_Z16GetDynamicStringm"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	call(t, emu, "_GLOBAL__I_PlayerList") // constrói PlayerList e PlayerMutex
	r := rand.New(rand.NewPCG(91, 92))
	worlds, steps := 400, 40
	if testing.Short() {
		worlds = 40
	}
	for k := 0; k < worlds; k++ {
		w := newPlWorld(t, emu, r)
		w.compare(fmt.Sprintf("mundo %d início", k))
		for i := 0; i < steps; i++ {
			if !w.step(i) {
				break
			}
		}
		// o próximo mundo começa com a lista vazia
		w.write(firstFree, le32(0))
	}
}
