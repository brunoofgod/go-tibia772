package differential

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/players"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/characterfile"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

const (
	poolBase  = 0x081ef840 // PlayerDataPool
	selfPID   = 1000       // getpid() do emulador
	otherPID  = 1001       // outra thread
	pdLocked  = 4
	pdSticky  = 8
	pdDirty   = 12
	usrFileLo = 1 // personagens com arquivo .usr (alguns sem)
	usrFileHi = 60
)

// poolLog junta error(), print() e Log() do pool.
type poolLog struct {
	errors, prints, logs []string
}

func (l *poolLog) Error(s string)             { l.errors = append(l.errors, s) }
func (l *poolLog) Print(_ int32, text string) { l.prints = append(l.prints, text) }
func (l *poolLog) Log(file, text string)      { l.logs = append(l.logs, file+": "+text) }

// poolWorld é o pool de jogadores dos dois lados.
type poolWorld struct {
	t     *testing.T
	emu   *emuclient.Client
	u     *usrWorld
	plog  *poolLog
	pool  *player.Pool
	calls []string // DelayThread e SendMails do lado Go, no formato do stream "call"
	// script são as escritas que cada DelayThread faz (outra thread
	// soltando o slot), em índice de slot e campo, iguais dos dois lados.
	script [][]delayWrite
	fsSig  string // fsSignature da última comparação dos arquivos
}

type delayWrite struct{ slot, field, value int32 }

func slotAddr(i int) uint32 { return poolBase + uint32(i)*pdSize }

func newPoolWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *poolWorld {
	t.Helper()
	u := newUsrWorld(t, emu)
	for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv"} {
		if err := emu.Noop(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_Z11DelayThreadii", "_Z9SendMailsP11TPlayerData"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w := &poolWorld{t: t, emu: emu, u: u, plog: &poolLog{}}
	fs := u.fs
	fs.Log = w.plog.Error // LoadPlayerData e SavePlayerData usam o mesmo error()
	fs.Env.Log = w.plog.Error
	w.pool = &player.Pool{Log: w.plog, Mutex: &sync.Mutex{},
		Storage: characterfile.Storage{Files: fs, UserPath: "/u", Catalog: u.cat},
		Thread:  func() int32 { return selfPID },
		Now:     func() int32 { return usrNow },
		Delay: func(s, ms int32) {
			w.calls = append(w.calls, fmt.Sprintf(`{"fn": "DelayThread", "s": %d, "ms": %d}`, s, ms))
			if len(w.script) == 0 {
				if len(w.calls) > 200 {
					t.Fatal("DelayThread sem fim")
				}
				return
			}
			for _, a := range w.script[0] {
				d := &w.pool.Slots[a.slot]
				switch a.field {
				case pdLocked:
					d.Locked = a.value
				case pdSticky:
					d.Sticky = a.value
				}
			}
			w.script = w.script[1:]
		},
		SendMails: func(d *player.Data) {
			w.calls = append(w.calls, fmt.Sprintf(`{"fn": "SendMails", "char": %d}`, d.CharacterID))
		},
	}
	w.pool.Init()
	call(t, emu, "_Z14InitPlayerPoolv")
	// arquivos .usr de alguns personagens
	files := map[string]any{}
	for id := uint32(usrFileLo); id <= usrFileHi; id++ {
		if r.IntN(4) == 0 {
			continue
		}
		g := &usrGen{r: r, g: &sectorGen{r: r}}
		if r.IntN(6) == 0 {
			g.bad = "spell"
		}
		f := g.file(id)
		p := characterfile.Path("/u", id, "usr")
		u.m.files[p] = []byte(f)
		files[p] = hex.EncodeToString([]byte(f))
	}
	if err := emu.OS(map[string]any{"files": files}); err != nil {
		t.Fatal(err)
	}
	return w
}

// fill põe personagens prontos nos slots dos dois lados. mode: "sparse"
// (alguns slots), "clean" (cheio, com slots livres e limpos), "dirty"
// (cheio, só com livres mudados) ou "blocked" (cheio, nenhum livre).
func (w *poolWorld) fill(r *rand.Rand, mode string) {
	var slots []int
	var whole []byte // cheio: o pool inteiro numa escrita só
	if mode == "sparse" {
		for n := r.IntN(30); n > 0; n-- {
			slots = append(slots, []int{r.IntN(8), r.IntN(player.PoolSize)}[r.IntN(2)])
		}
	} else {
		for i := 0; i < player.PoolSize; i++ {
			slots = append(slots, i)
		}
		whole = make([]byte, player.PoolSize*pdSize)
	}
	for _, i := range slots {
		d := &w.pool.Slots[i]
		*d = player.Data{CharacterID: uint32(10000 + i), Name: fmt.Sprintf("P%d", i),
			LastLogoutTime: usrNow - int32(r.IntN(2000))}
		if mode != "sparse" && r.IntN(50) != 0 { // cheio, SaveSlots grava só alguns
			d.LastLogoutTime = usrNow - int32(r.IntN(900))
		}
		if r.IntN(8) == 0 {
			d.LastLogoutTime = usrNow - 900 + int32(r.IntN(3)) - 1 // o limite de SaveSlots
		}
		switch r.IntN(10) {
		case 0:
			d.Locked = selfPID
		case 1, 2:
			d.Locked = []int32{otherPID, 7, 31337}[r.IntN(3)]
		}
		switch r.IntN(12) {
		case 0, 1:
			d.Sticky = []int32{1, 1, 2, 3}[r.IntN(4)]
		case 2:
			d.Sticky = -1
		}
		d.Dirty = r.IntN(2) == 0
		switch mode {
		case "dirty":
			if d.Sticky == 0 && d.Locked == 0 {
				d.Dirty = true
			}
		case "blocked":
			if d.Sticky == 0 && d.Locked == 0 {
				d.Locked = otherPID
			}
		}
		if mode != "sparse" && r.IntN(400) == 0 { // um slot livre de verdade
			d.Locked, d.Sticky = 0, 0
		}
		b := encodePlayerData(d)
		binary.LittleEndian.PutUint32(b[pdLocked:], uint32(d.Locked))
		binary.LittleEndian.PutUint32(b[pdSticky:], uint32(d.Sticky))
		if d.Dirty {
			b[pdDirty] = 1
		}
		if whole != nil {
			copy(whole[i*pdSize:], b)
			continue
		}
		if err := w.emu.Write(slotAddr(i), b[:pdLastLogout+4]); err != nil {
			w.t.Fatal(err)
		}
		if err := w.emu.Write(slotAddr(i)+pdName, b[pdName:pdName+30]); err != nil {
			w.t.Fatal(err)
		}
	}
	if whole != nil {
		if err := w.emu.Write(poolBase, whole); err != nil {
			w.t.Fatal(err)
		}
	}
}

// fsSignature resume os arquivos do lado Go, para só comparar com o
// emulador quando mudaram (e sempre no fim do mundo).
func (w *poolWorld) fsSignature() string {
	var b strings.Builder
	names := make([]string, 0, len(w.u.m.files))
	for p := range w.u.m.files {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		fmt.Fprintf(&b, "%s:%x|", p, sha1.Sum(w.u.m.files[p]))
	}
	return b.String()
}

// header são os campos de controle de um slot.
type slotHeader struct {
	id             uint32
	locked, sticky int32
	dirty          bool
}

func goHeader(d *player.Data) slotHeader {
	return slotHeader{d.CharacterID, d.Locked, d.Sticky, d.Dirty}
}

func (w *poolWorld) headers() []slotHeader {
	out := make([]slotHeader, player.PoolSize)
	for i := range out {
		out[i] = goHeader(&w.pool.Slots[i])
	}
	return out
}

// sameSlot compara o slot i dos dois lados: os campos de controle e, com
// personagem, os dados.
func (w *poolWorld) sameSlot(where string, i int) {
	w.t.Helper()
	b, err := w.emu.Read(slotAddr(i), pdSize)
	if err != nil {
		w.t.Fatal(err)
	}
	w.sameSlotBytes(where, i, b)
}

func (w *poolWorld) sameSlotBytes(where string, i int, b []byte) {
	t := w.t
	t.Helper()
	got := slotHeader{binary.LittleEndian.Uint32(b), int32(binary.LittleEndian.Uint32(b[4:])),
		int32(binary.LittleEndian.Uint32(b[8:])), b[12] != 0}
	g := &w.pool.Slots[i]
	if got != goHeader(g) {
		t.Fatalf("%s: slot %d Go %+v, original %+v", where, i, goHeader(g), got)
	}
	if g.CharacterID == 0 {
		return
	}
	want := *g
	want.Locked, want.Sticky, want.Dirty = 0, 0, false
	if d := decodePlayerDataBytes(t, w.emu, b); !reflect.DeepEqual(d, want) {
		t.Fatalf("%s: dados do slot %d\nGo       %+v\noriginal %+v", where, i, want, d)
	}
}

func (w *poolWorld) slotIndex(d *player.Data) int {
	for i := range w.pool.Slots {
		if &w.pool.Slots[i] == d {
			return i
		}
	}
	return -1
}

func emuSlot(eax uint32) int {
	if eax == 0 {
		return -1
	}
	return int((eax - poolBase) / pdSize)
}

// setScript manda o roteiro de DelayThread para os dois lados.
func (w *poolWorld) setScript(s [][]delayWrite) {
	w.script = s
	acts := make([]any, len(s))
	for k, step := range s {
		writes := make([]any, len(step))
		for j, a := range step {
			writes[j] = []any{slotAddr(int(a.slot)) + uint32(a.field), uint32(a.value)}
		}
		acts[k] = writes
	}
	if err := w.emu.QMData(map[string]any{"DelayThread": acts}); err != nil {
		w.t.Fatal(err)
	}
}

// unlockAfter é um roteiro que solta o slot i depois de algumas esperas.
func unlockAfter(r *rand.Rand, i int) [][]delayWrite {
	s := make([][]delayWrite, r.IntN(3))
	return append(s, []delayWrite{{int32(i), pdLocked, 0}})
}

// same compara o que a operação produziu: retorno, logs, prints, Log,
// chamadas, arquivos e os slots que mudaram.
func (w *poolWorld) same(where string, o emuclient.Result, before []slotHeader, slots ...int) {
	t := w.t
	t.Helper()
	if strings.Join(w.plog.errors, "") != strings.Join(o.Errors(), "") {
		t.Fatalf("%s: logs Go %q, original %q", where, w.plog.errors, o.Errors())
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
			calls = append(calls, x[1])
		}
	}
	if strings.Join(w.plog.prints, "") != out.String() {
		t.Fatalf("%s: print Go %q, original %q", where, w.plog.prints, out.String())
	}
	if strings.Join(w.plog.logs, "|") != strings.Join(logs, "|") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.plog.logs, logs)
	}
	if strings.Join(w.calls, "|") != strings.Join(calls, "|") {
		t.Fatalf("%s: chamadas Go %q, original %q", where, w.calls, calls)
	}
	if len(w.script) != 0 {
		t.Fatalf("%s: sobrou roteiro de DelayThread: %v", where, w.script)
	}
	w.plog.errors, w.plog.prints, w.plog.logs, w.calls = nil, nil, nil, nil
	if sig := w.fsSignature(); sig != w.fsSig {
		w.u.m.sameFS(t, w.emu, where)
		w.fsSig = sig
	}
	for i, h := range w.headers() {
		if h != before[i] {
			slots = append(slots, i)
		}
	}
	for _, i := range slots {
		if i >= 0 {
			w.sameSlot(where, i)
		}
	}
}

// pick escolhe um slot: quase sempre um com personagem; às vezes NULL.
func (w *poolWorld) pick(r *rand.Rand) int {
	if r.IntN(25) == 0 {
		return -1
	}
	for k := 0; k < 20; k++ {
		if i := r.IntN(player.PoolSize); w.pool.Slots[i].CharacterID != 0 {
			return i
		}
	}
	return r.IntN(player.PoolSize)
}

// pickID escolhe um personagem: no pool, com arquivo, sem arquivo ou 0.
func (w *poolWorld) pickID(r *rand.Rand) uint32 {
	switch r.IntN(10) {
	case 0:
		return 0
	case 1, 2, 3, 4:
		if i := w.pick(r); i >= 0 && w.pool.Slots[i].CharacterID != 0 {
			return w.pool.Slots[i].CharacterID
		}
	case 5:
		return uint32(70 + r.IntN(30)) // sem arquivo: primeiro login
	}
	return uint32(usrFileLo + r.IntN(usrFileHi))
}

func (w *poolWorld) slot(i int) *player.Data {
	if i < 0 {
		return nil
	}
	return &w.pool.Slots[i]
}

func (w *poolWorld) op(r *rand.Rand, where string) {
	t := w.t
	before := w.headers()
	ptr := func(i int) any {
		if i < 0 {
			return 0
		}
		return int(slotAddr(i))
	}
	// waitFor prepara o roteiro para uma espera pelo slot i travado.
	waitFor := func(i int, dontWait bool) {
		if i >= 0 && !dontWait && w.pool.Slots[i].Locked != 0 {
			w.setScript(unlockAfter(r, i))
		} else {
			w.setScript(nil)
		}
	}
	bool01 := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	ret := func(name string, goSlot *player.Data, o emuclient.Result) {
		g, e := w.slotIndex(goSlot), emuSlot(uint32(o.EAX))
		if g != e {
			t.Fatalf("%s: %s Go slot %d, original %d", where, name, g, e)
		}
		w.same(where+" "+name, o, before, g)
	}
	switch k := r.IntN(14); k {
	case 0, 1, 2:
		id, dontWait := w.pickID(r), r.IntN(3) == 0
		where += fmt.Sprintf(" Assign(%d, %v)", id, dontWait)
		cur := -1
		if id != 0 {
			cur = w.slotIndex(w.pool.Get(id))
		}
		waitFor(cur, dontWait)
		d := w.pool.Assign(id, dontWait)
		ret("Assign", d, call(t, w.emu, "_Z20AssignPlayerPoolSlotmb", int(id), bool01(dontWait)))
	case 3:
		id, dontWait := w.pickID(r), r.IntN(2) == 0
		where += fmt.Sprintf(" Attach(%d, %v)", id, dontWait)
		cur := -1
		if id != 0 {
			cur = w.slotIndex(w.pool.Get(id))
		}
		waitFor(cur, dontWait)
		d := w.pool.Attach(id, dontWait)
		ret("Attach", d, call(t, w.emu, "_Z20AttachPlayerPoolSlotmb", int(id), bool01(dontWait)))
	case 4:
		i, dontWait := w.pick(r), r.IntN(2) == 0
		where += fmt.Sprintf(" AttachSlot(%d, %v)", i, dontWait)
		waitFor(i, dontWait)
		w.pool.AttachSlot(w.slot(i), dontWait)
		w.same(where, call(t, w.emu, "_Z20AttachPlayerPoolSlotP11TPlayerDatab", ptr(i), bool01(dontWait)), before, i)
	case 5:
		i := w.pick(r)
		where += fmt.Sprintf(" IncreaseSticky(%d)", i)
		w.pool.IncreaseSticky(w.slot(i))
		w.same(where, call(t, w.emu, "_Z28IncreasePlayerPoolSlotStickyP11TPlayerData", ptr(i)), before, i)
	case 6:
		i := w.pick(r)
		where += fmt.Sprintf(" DecreaseSticky(%d)", i)
		w.pool.DecreaseSticky(w.slot(i))
		w.same(where, call(t, w.emu, "_Z28DecreasePlayerPoolSlotStickyP11TPlayerData", ptr(i)), before, i)
	case 7:
		id := w.pickID(r)
		where += fmt.Sprintf(" DecreaseStickyID(%d)", id)
		w.pool.DecreaseStickyID(id)
		w.same(where, call(t, w.emu, "_Z28DecreasePlayerPoolSlotStickym", int(id)), before)
	case 8:
		i := w.pick(r)
		where += fmt.Sprintf(" Release(%d)", i)
		w.pool.Release(w.slot(i))
		w.same(where, call(t, w.emu, "_Z21ReleasePlayerPoolSlotP11TPlayerData", ptr(i)), before, i)
	case 9:
		i := w.pick(r)
		where += fmt.Sprintf(" Free(%d)", i)
		w.pool.Free(w.slot(i))
		w.same(where, call(t, w.emu, "_Z18FreePlayerPoolSlotP11TPlayerData", ptr(i)), before, i)
	case 10:
		i := w.pick(r)
		where += fmt.Sprintf(" SaveSlot(%d)", i)
		w.pool.SaveSlot(w.slot(i))
		w.same(where, call(t, w.emu, "_Z18SavePlayerPoolSlotP11TPlayerData", ptr(i)), before, i)
	case 11:
		id := w.pickID(r)
		where += fmt.Sprintf(" Get(%d)", id)
		d := w.pool.Get(id)
		ret("Get", d, call(t, w.emu, "_Z17GetPlayerPoolSlotm", int(id)))
	case 12:
		where += " SaveSlots"
		w.pool.SaveSlots()
		w.same(where, call(t, w.emu, "_Z19SavePlayerPoolSlotsv"), before)
	default: // o jogo mexeu nos dados: muda e sai
		i := w.pick(r)
		if i < 0 || w.pool.Slots[i].CharacterID == 0 {
			return
		}
		d := &w.pool.Slots[i]
		d.Dirty = r.IntN(4) != 0
		d.LastLogoutTime = usrNow - int32(r.IntN(2000))
		if r.IntN(3) == 0 {
			d.LastLogoutTime = usrNow - 900 + int32(r.IntN(3)) - 1 // o limite de SaveSlots
		}
		if err := w.emu.Write(slotAddr(i)+pdDirty, []byte{byte(bool01(d.Dirty))}); err != nil {
			t.Fatal(err)
		}
		if err := w.emu.Write(slotAddr(i)+pdLastLogout, le32(d.LastLogoutTime)); err != nil {
			t.Fatal(err)
		}
	}
}

// exit esvazia o pool dos dois lados, com um roteiro que solta cada slot
// travado na ordem em que ExitPlayerPool espera por ele.
func (w *poolWorld) exit(r *rand.Rand, where string) {
	before := w.headers()
	var s [][]delayWrite
	for i := range w.pool.Slots {
		d := &w.pool.Slots[i]
		if d.CharacterID == 0 {
			continue
		}
		if d.Locked != 0 {
			s = append(s, unlockAfter(r, i)...)
		}
		for k := int32(0); k < d.Sticky; k++ {
			s = append(s, nil)
		}
	}
	w.setScript(s)
	w.pool.Exit()
	w.same(where+" Exit", call(w.t, w.emu, "_Z14ExitPlayerPoolv"), before)
}

// sameAll compara todos os slots e os arquivos.
func (w *poolWorld) sameAll(where string) {
	w.u.m.sameFS(w.t, w.emu, where)
	all, err := w.emu.Read(poolBase, player.PoolSize*pdSize)
	if err != nil {
		w.t.Fatal(err)
	}
	for i := range w.pool.Slots {
		w.sameSlotBytes(where, i, all[i*pdSize:(i+1)*pdSize])
	}
}

func TestPlayerPoolAgainstOriginal(t *testing.T) {
	t.Parallel()
	worlds := max(cases(t)/200, 5) // ao menos um mundo de cada modo
	var ops atomic.Int64
	inShards(t, 3, worlds, 111, 112, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newPoolWorld(t, emu, r)
			mode := []string{"sparse", "sparse", "clean", "dirty", "blocked"}[k%5]
			w.fill(r, mode)
			where := fmt.Sprintf("mundo %d (%s)", k, mode)
			for n := 0; n < 80; n++ {
				w.op(r, fmt.Sprintf("%s op %d", where, n))
				ops.Add(1)
			}
			if k%3 == 0 {
				w.pool.Init()
				before := w.headers()
				w.same(where+" Init", call(t, emu, "_Z14InitPlayerPoolv"), before)
				for n := 0; n < 5; n++ {
					w.op(r, fmt.Sprintf("%s depois do Init op %d", where, n))
					ops.Add(1)
				}
			}
			if mode == "sparse" { // cheio, o original passa do limite de instruções
				w.exit(r, where)
			}
			w.sameAll(where + " fim")
		}
	})
	t.Logf("%d mundos, %d operações", worlds, ops.Load())
}

// ---------------------------------------------------------------- índice

// playerDir é o banco de personagens falso do lado Go, igual ao do
// emulador (querymanager.py).
type playerDir struct {
	rows      []player.IndexEntry
	noConnect bool
	fail      bool
	mins      []uint32
}

func (d *playerDir) Connect() (port.PlayerQuery, bool) { return d, !d.noConnect }
func (d *playerDir) Close()                            {}

func (d *playerDir) LoadPlayers(minID uint32) ([]player.IndexEntry, error) {
	d.mins = append(d.mins, minID)
	if d.fail {
		return nil, fmt.Errorf("falhou")
	}
	var out []player.IndexEntry
	for _, e := range d.rows {
		if e.CharacterID >= minID && len(out) < port.PlayerPageSize {
			out = append(out, e)
		}
	}
	return out, nil
}

// indexKey é a sequência de filhos que o nome segue na árvore.
func indexKey(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i] | 0x20
		if c >= 'a' && c <= 'z' {
			b.WriteByte(c)
		} else {
			b.WriteByte('.')
		}
	}
	return strings.TrimRight(b.String(), ".")
}

// indexNames gera n nomes com muitos prefixos em comum (para as folhas
// se dividirem), variações de maiúsculas e caracteres fora das letras,
// sem 11 nomes com a mesma sequência (o original estoura a pilha).
func indexNames(r *rand.Rand, n int) []string {
	alpha := []string{"ab", "abc", "abcdefghijklmnopqrstuvwxyz"}[r.IntN(3)]
	perKey := map[string]map[string]bool{}
	var out []string
	for len(out) < n {
		var b strings.Builder
		for l := 1 + r.IntN(8); l > 0; l-- {
			switch r.IntN(12) {
			case 0:
				b.WriteByte(" '-"[r.IntN(3)])
			case 1, 2:
				b.WriteByte(alpha[r.IntN(len(alpha))] - 32)
			default:
				b.WriteByte(alpha[r.IntN(len(alpha))])
			}
		}
		s := b.String()
		key := indexKey(s)
		if perKey[key] == nil {
			perKey[key] = map[string]bool{}
		}
		if !perKey[key][s] && len(perKey[key]) >= leafLimit {
			continue
		}
		perKey[key][s] = true
		out = append(out, s)
	}
	return out
}

const leafLimit = 10

func TestPlayerIndexAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(113, 114))
	n := cases(t) / 25
	lookups := 0
	for k := 0; k < n; k++ {
		if err := emu.Reset(); err != nil {
			t.Fatal(err)
		}
		call(t, emu, "_GLOBAL__I_PlayerList") // as stores dos nós do índice
		size := []int{0, 1, 5, 30, 200, 600}[r.IntN(6)]
		switch k {
		case 3:
			size = port.PlayerPageSize // página cheia: pede outra vazia
		case 7:
			size = port.PlayerPageSize + 1 + r.IntN(3000)
		}
		names := indexNames(r, size)
		dir := &playerDir{noConnect: r.IntN(15) == 0, fail: r.IntN(15) == 0}
		var rows []any
		id := uint32(0)
		for _, s := range names {
			id += uint32(1 + r.IntN(3))
			dir.rows = append(dir.rows, player.IndexEntry{Name: s, CharacterID: id})
			rows = append(rows, []any{id, s})
		}
		res := map[string]int{}
		if dir.noConnect {
			res["connect"] = 1
		}
		if dir.fail {
			res["loadPlayers"] = 1
		}
		if err := emu.QMSet(res); err != nil {
			t.Fatal(err)
		}
		if err := emu.QMData(map[string]any{"loadPlayers": rows}); err != nil {
			t.Fatal(err)
		}
		where := fmt.Sprintf("caso %d (%d nomes)", k, size)
		log := &mapLog{}
		idx := &player.Index{Log: log}
		players.InitIndex(idx, dir, log)
		o := call(t, emu, "_Z15InitPlayerIndexv")
		var mins []uint32
		for _, x := range o.Output {
			if x[0] != "qm" {
				continue
			}
			var rec struct {
				Method string
				Min    uint32
			}
			if err := json.Unmarshal([]byte(x[1]), &rec); err != nil {
				t.Fatal(err)
			}
			if rec.Method == "loadPlayers" {
				mins = append(mins, rec.Min)
			}
		}
		if !reflect.DeepEqual(mins, dir.mins) && !(len(mins) == 0 && len(dir.mins) == 0) {
			t.Fatalf("%s: loadPlayers Go %v, original %v", where, dir.mins, mins)
		}
		sameLog(t, where+" InitPlayerIndex", log, o)
		// consultas: os nomes, variações de maiúsculas, prefixos e outros
		var queries []string
		for q := 0; q < 150; q++ {
			s := ""
			if len(names) > 0 && r.IntN(4) != 0 {
				s = names[r.IntN(len(names))]
			} else {
				s = indexNames(r, 1)[0]
			}
			switch r.IntN(5) {
			case 4:
				s = ""
			case 0:
				s = strings.ToUpper(s)
			case 1:
				if len(s) > 1 {
					s = s[:len(s)-1]
				}
			}
			queries = append(queries, s)
		}
		for _, s := range queries {
			lookups++
			q := where + fmt.Sprintf(" %q", s)
			got := idx.CharacterID(s)
			o := call(t, emu, "_Z14GetCharacterIDPc", emuclient.Str(s))
			if uint32(o.EAX) != got {
				t.Fatalf("%s: GetCharacterID Go %d, original %d", q, got, uint32(o.EAX))
			}
			ex := idx.Exists(s)
			o = call(t, emu, "_Z12PlayerExistsPc", emuclient.Str(s))
			if (o.EAX&0xff != 0) != ex {
				t.Fatalf("%s: PlayerExists Go %v, original %d", q, ex, o.EAX&0xff)
			}
			name := idx.CharacterName(s)
			o, err := emu.CallString("_Z16GetCharacterNamePc", emuclient.Str(s))
			if err != nil {
				t.Fatal(err)
			}
			if o.RetStr == nil || *o.RetStr != name {
				t.Fatalf("%s: GetCharacterName Go %q, original %v", q, name, o.RetStr)
			}
			sameLog(t, q+" GetCharacterName", log, o)
		}
	}
	t.Logf("%d índices, %d consultas", n, lookups)
}

func sameLog(t *testing.T, where string, log *mapLog, o emuclient.Result) {
	t.Helper()
	if strings.Join(log.errors, "") != strings.Join(o.Errors(), "") {
		t.Fatalf("%s: logs Go %q, original %q", where, log.errors, o.Errors())
	}
	var out strings.Builder
	for _, x := range o.Output {
		if x[0] == "stdout" {
			out.WriteString(x[1])
		}
	}
	if strings.Join(log.prints, "") != out.String() {
		t.Fatalf("%s: print Go %q, original %q", where, log.prints, out.String())
	}
	log.errors, log.prints = nil, nil
}

func TestProfessionNameAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	log := &mapLog{}
	for prof := int32(-3); prof <= 17; prof++ {
		for f := 0; f < 4; f++ {
			article, capital := f&1 != 0, f&2 != 0
			got := player.ProfessionName(prof, article, capital, log)
			o := call(t, emu, "_Z17GetProfessionNamePcibb", emuclient.Buf(64), int(prof), f&1, f>>1)
			where := fmt.Sprintf("GetProfessionName(%d, %v, %v)", prof, article, capital)
			if want := cstr(o.OutBytes(0)); want != got {
				t.Fatalf("%s: Go %q, original %q", where, got, want)
			}
			sameLog(t, where, log, o)
		}
	}
}
