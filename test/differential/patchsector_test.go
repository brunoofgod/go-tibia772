package differential

import (
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/sectorfile"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// patchWorld é o mundo de casas com o mapa original (ORIGMAP) e os
// patches.
type patchWorld struct {
	*cleanupWorld
	mp         *sectorfile.Map
	renameFail bool
}

const readScriptSize = 0x4000 // TReadScriptFile (o léxico guarda o arquivo e a pilha de includes)

// patchObjects gera uma lista de objetos com os tipos de cleanupSrv.
func patchObjects(r *rand.Rand, depth int, bad *bool) string {
	var items []string
	for n := r.IntN(4); n > 0; n-- {
		tp := []int{100, 101, 102, 105, 125, 126}[r.IntN(6)]
		if *bad && r.IntN(4) == 0 {
			tp, *bad = 9999, false // tipo inexistente
		}
		s := fmt.Sprint(tp)
		switch tp {
		case 102:
			s += fmt.Sprintf(" Amount=%d", 1+r.IntN(100))
		case 100, 125:
			if depth < 2 {
				s += " Content=" + patchObjects(r, depth+1, bad)
			}
		}
		items = append(items, s)
	}
	return "{" + strings.Join(items, ", ") + "}"
}

// patchFields gera campos no formato do arquivo de setor (às vezes com um
// erro em algum ponto).
func patchFields(r *rand.Rand, n int, bad bool) string {
	var b strings.Builder
	if bad && r.IntN(5) == 0 {
		b.WriteString("Refresh\n") // sem coordenada
	}
	for ; n > 0; n-- {
		fmt.Fprintf(&b, "%d-%d: ", r.IntN(32), r.IntN(32))
		var parts []string
		for _, f := range []string{"Refresh", "NoLogout", "ProtectionZone"} {
			if r.IntN(4) == 0 {
				parts = append(parts, f)
			}
		}
		if bad && r.IntN(8) == 0 {
			parts, bad = append(parts, "Bogus"), false
		}
		if r.IntN(3) != 0 {
			parts = append(parts, "Content="+patchObjects(r, 0, &bad))
		}
		sep := ", "
		if bad && r.IntN(10) == 0 {
			sep, bad = "; ", false // separador inválido
		}
		b.WriteString(strings.Join(parts, sep))
		b.WriteString("\n")
		if bad && r.IntN(10) == 0 {
			b.WriteString("7\n") // nem coordenada nem flag
			bad = false
		}
	}
	return b.String()
}

func origName(x, y, z int32) string { return fmt.Sprintf("/o/%04d-%04d-%02d.sec", x, y, z) }

func newPatchWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *patchWorld {
	t.Helper()
	cw := newCleanupWorld(t, emu, r)
	w := &patchWorld{cleanupWorld: cw}
	if err := emu.WriteGlobalBytes("ORIGMAPPATH", []byte("/o\x00")); err != nil {
		t.Fatal(err)
	}
	env := w.m.scriptEnv()
	env.Log = w.log.Error
	w.mp = &sectorfile.Map{Path: "/m", Env: env, Log: w.log, Types: w.cat, OrigPath: "/o",
		Remove: func(p string) { delete(w.m.files, p) },
		Rename: func(old, new string) error {
			if w.renameFail {
				return syscall.Errno(13) // EACCES
			}
			data, ok := w.m.files[old]
			if !ok {
				return syscall.ENOENT
			}
			delete(w.m.files, old)
			w.m.files[new] = data
			return nil
		}}
	// o mapa original dos setores que existem (às vezes faltando um)
	files := map[string]any{}
	for _, s := range [][3]int32{{1000, 1000, 7}, {1001, 1000, 7}, {1000, 1001, 7}} {
		if r.IntN(8) == 0 {
			continue
		}
		text := fmt.Sprintf("# Tibia - graphical Multi-User-Dungeon\n# Data for sector %d/%d/%d\n\n", s[0], s[1], s[2]) +
			patchFields(r, r.IntN(12), r.IntN(4) == 0)
		w.m.files[origName(s[0], s[1], s[2])] = []byte(text)
		files[origName(s[0], s[1], s[2])] = hex.EncodeToString([]byte(text))
	}
	if r.IntN(2) == 0 { // um ORIGMAP velho de um setor que ainda não existe
		stale := []byte("# velho\n0-0: Refresh\n")
		w.m.files[origName(1001, 1001, 7)] = stale
		files[origName(1001, 1001, 7)] = hex.EncodeToString(stale)
	}
	if err := emu.OS(map[string]any{"files": files}); err != nil {
		t.Fatal(err)
	}
	return w
}

// patch aplica um patch aleatório a um setor nos dois lados.
func (w *patchWorld) patch(r *rand.Rand, where string) {
	t := w.t
	s := [][3]int32{{1000, 1000, 7}, {1001, 1000, 7}, {1000, 1001, 7}, {1001, 1001, 7}}[r.IntN(4)]
	full, save := r.IntN(3) == 0, r.IntN(2) == 0
	text := patchFields(r, 1+r.IntN(15), r.IntN(3) == 0)
	if len(w.hooks) > 0 && r.IntN(2) == 0 { // um campo com algo pendurado na parede
		h := w.hooks[r.IntN(len(w.hooks))]
		s = [3]int32{h.X / 32, h.Y / 32, h.Z}
		text = fmt.Sprintf("%d-%d: Refresh\n", h.X%32, h.Y%32) + text
	}
	w.m.files["/p/patch.sec"] = []byte(text)
	w.renameFail = r.IntN(10) == 0
	if err := w.emu.OS(map[string]any{"files": map[string]any{"/p/patch.sec": hex.EncodeToString([]byte(text))},
		"rename_errno": map[bool]any{true: 13, false: nil}[w.renameFail]}); err != nil {
		t.Fatal(err)
	}
	where += fmt.Sprintf(" PatchSector(%v, full %v, casas %v)", s, full, save)
	// o léxico do patch, aberto dos dois lados
	rd := script.NewReader(w.mp.Env)
	rd.Open("/p/patch.sec")
	addr, err := w.emu.Alloc(readScriptSize, nil)
	if err != nil {
		t.Fatal(err)
	}
	call(t, w.emu, "_ZN15TReadScriptFileC1Ev", int(addr))
	w.same(where+" open", call(t, w.emu, "_ZN15TReadScriptFile4openEPc", int(addr), emuclient.Str("/p/patch.sec")))
	b2i := map[bool]int{true: 1, false: 0}
	perr := w.mp.PatchSector(w.st, s[0], s[1], s[2], full, rd, save, w.cl.CleanHouseField)
	o := call(t, w.emu, "_Z11PatchSectoriiibR15TReadScriptFileb", int(s[0]), int(s[1]), int(s[2]), b2i[full], int(addr), b2i[save])
	w.slotsDue = true
	w.sameAll(where, perr, o)
	rd.Destroy()
	w.same(where+" ~TReadScriptFile", call(t, w.emu, "_ZN15TReadScriptFileD1Ev", int(addr)))
	w.unlockAll(where)
	w.slotsDue = false
}

func TestPatchSectorAgainstOriginal(t *testing.T) {
	t.Parallel()
	worlds := max(cases(t)/250, 6)
	var ops atomic.Int64
	inShards(t, 3, worlds, 141, 142, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newPatchWorld(t, emu, r)
			for i := range w.reg.Houses {
				w.setLists(r, i)
			}
			w.setDepotNr(r)
			w.furnishHouses(r)
			for n := 3 + r.IntN(6); n > 0; n-- { // criaturas: o patch não as apaga
				w.place(32000+int32(r.IntN(64)), 32000+int32(r.IntN(64)), 7, 99)
			}
			for n := 0; n < 10; n++ {
				where := fmt.Sprintf("mundo %d patch %d", k, n)
				if r.IntN(3) == 0 {
					w.cl.PrepareCleanup()
					w.sameAll(where+" Prepare", nil, call(t, emu, "_Z19PrepareHouseCleanupv"))
				}
				w.patch(r, where)
				if r.IntN(2) == 0 {
					err := w.cl.FinishCleanup()
					w.slotsDue = true
					w.sameAll(where+" Finish", err, call(t, emu, "_Z18FinishHouseCleanupv"))
					w.unlockAll(where)
					w.slotsDue = false
				}
				if r.IntN(3) == 0 {
					w.furnishHouses(r)
				}
				ops.Add(1)
			}
			w.compareSlots(fmt.Sprintf("mundo %d fim", k))
		}
	})
	t.Logf("%d mundos, %d patches", worlds, ops.Load())
}
