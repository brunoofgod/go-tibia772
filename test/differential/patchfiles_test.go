package differential

import (
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os arquivos do refresh e dos patches de operate.c (fatia 5c):
// ApplyPatches (os patches de SAVEPATH, com o ApplyPatch e o PatchSector
// reais) e RefreshMap (o ORIGMAP dos setores renováveis), no mundo do
// PatchSector.

type pfWorld struct {
	*patchWorld
	rf     *itemaction.Refresher
	dir    []string
	sector [3]int32 // o setor do ApplyPatch em curso // SAVEPATH na ordem do readdir (o Go acompanha o unlink)
}

func newPfWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *pfWorld {
	t.Helper()
	w := &pfWorld{patchWorld: newPatchWorld(t, emu, r)}
	cfg := w.cfg
	reg := creature.NewRegistry(cfg, w.st, w.log) // sem criaturas: o TFindCreatures do original é um stub vazio
	w.rf = &itemaction.Refresher{Op: &itemaction.Operator{Store: w.st, Registry: reg, Log: w.log}, Config: cfg, Houses: pfHouses{w}}
	w.mp.List = func(d string) ([]string, bool) {
		if d != "/sv" {
			return nil, false
		}
		return slices.Clone(w.dir), true
	}
	remove := w.mp.Remove
	w.mp.Remove = func(p string) {
		remove(p)
		if i := slices.Index(w.dir, p[len("/sv/"):]); len(p) > 4 && p[:4] == "/sv/" && i >= 0 {
			w.dir = slices.Delete(w.dir, i, i+1)
		}
	}
	for i := range w.reg.Houses {
		w.setLists(r, i)
	}
	w.setDepotNr(r)
	w.furnishHouses(r)
	return w
}

// pfHouses é a limpeza das casas real; depois do fim, ApplyPatch busca as
// criaturas (o stub do original registra a busca).
type pfHouses struct{ w *pfWorld }

func (h pfHouses) PrepareCleanup() { h.w.cl.PrepareCleanup() }
func (h pfHouses) FinishCleanup() error {
	err := h.w.cl.FinishCleanup()
	if err == nil {
		h.w.players.rec("TFindCreatures 16 16 %d %d 7", h.w.sector[0]*32+16, h.w.sector[1]*32+16)
	}
	return err
}

// patches põe arquivos em SAVEPATH: setores inteiros, partes numeradas
// (com buracos e às vezes um cabeçalho errado), nomes que não contam e o
// save-houses.
func (w *pfWorld) patches(r *rand.Rand) {
	files := map[string]any{}
	add := func(name, text string) {
		p := "/sv/" + name
		if _, ok := w.m.files[p]; !ok {
			w.dir = append(w.dir, name)
		}
		w.m.files[p] = []byte(text)
		files[p] = hex.EncodeToString([]byte(text))
	}
	sectors := [][3]int32{{1000, 1000, 7}, {1001, 1000, 7}, {1000, 1001, 7}, {1001, 1001, 7}, {999, 1000, 7}, {1000, 1000, 6}}
	for n := r.IntN(3); n > 0; n-- {
		s := sectors[r.IntN(len(sectors))]
		add(fmt.Sprintf("%d-%d-%d.sec", s[0], s[1], s[2]), patchFields(r, r.IntN(8), r.IntN(15) == 0))
	}
	for k := 0; k < 5; k++ {
		if r.IntN(2) == 0 {
			continue
		}
		s := sectors[r.IntN(len(sectors))]
		head := []string{"sector", "Sector", "SECTOR"}[r.IntN(3)]
		if r.IntN(15) == 0 {
			head = "sektor" // o erro de script interrompe tudo
		}
		text := fmt.Sprintf("%s %d,%d,%d\n", head, s[0], s[1], s[2]) + patchFields(r, r.IntN(6), r.IntN(15) == 0)
		add(fmt.Sprintf("%03d.pat", k), text)
	}
	for n := r.IntN(3); n > 0; n-- { // números maiores sem o arquivo (só contam para o limite) e nomes que não contam
		junk := []string{"7.pat", "12x.pat", "abc.pat", "x.sec", "1000-1000.sec", ".pat", "notes.txt", "1.pat", "2.pat", "9.pat",
			"5.pat.bak", "1000-1000-7.sec.old", "a.sec"}
		add(junk[r.IntN(len(junk))], "# nada\n")
	}
	if r.IntN(2) == 0 { // uma parte que o readdir não lista: só entra se algum nome .pat chegar ao número dela
		k := 5 + r.IntN(4)
		s := sectors[r.IntN(4)]
		text := fmt.Sprintf("sector %d,%d,%d\n", s[0], s[1], s[2]) + patchFields(r, r.IntN(4), false)
		p := fmt.Sprintf("/sv/%03d.pat", k)
		w.m.files[p] = []byte(text)
		files[p] = hex.EncodeToString([]byte(text))
		for n := r.IntN(3); n > 0; n-- {
			add([]string{"9.pat", "5.pat", "6.pat.bak", "7.pat", "12.pat~", "8.pat"}[r.IntN(6)], "# nada\n")
		}
	}
	if r.IntN(3) == 0 {
		add("save-houses", "")
	}
	r.Shuffle(len(w.dir), func(i, j int) { w.dir[i], w.dir[j] = w.dir[j], w.dir[i] })
	if err := w.emu.OS(map[string]any{"files": files, "dirs": map[string]any{"/sv": w.dir}}); err != nil {
		w.t.Fatal(err)
	}
}

// refreshCase liga o Refresh de um campo do setor 1000/1000/7 com um patch
// e escreve um ORIGMAP com campos renováveis (às vezes vazios) e, às vezes,
// um erro depois deles: o que já foi lido não é aplicado.
func (w *pfWorld) refreshCase(r *rand.Rand, where string) {
	files := map[string]any{}
	put := func(p, text string) {
		w.m.files[p] = []byte(text)
		files[p] = hex.EncodeToString([]byte(text))
	}
	if _, ok := w.m.files["/sv/000.pat"]; !ok {
		w.dir = append(w.dir, "000.pat")
	}
	put("/sv/000.pat", "sector 1000,1000,7\n0-0: Refresh\n")
	var b strings.Builder
	for n := 1 + r.IntN(3); n > 0; n-- {
		fmt.Fprintf(&b, "%d-%d: Refresh, Content=%s\n", r.IntN(32), r.IntN(32), []string{"{118}", "{}", "{100 Content={102}, 118}"}[r.IntN(3)])
	}
	if r.IntN(2) == 0 {
		b.WriteString("3-3: Refresh, Content={9999}\n") // tipo que não existe
	}
	put(origName(1000, 1000, 7), b.String())
	if err := w.emu.OS(map[string]any{"files": files, "dirs": map[string]any{"/sv": w.dir}}); err != nil {
		w.t.Fatal(err)
	}
	w.apply(where + " refresh")
	files = map[string]any{}
	put(origName(1000, 1000, 7), b.String()) // o patch regravou o ORIGMAP
	if err := w.emu.OS(map[string]any{"files": files}); err != nil {
		w.t.Fatal(err)
	}
	w.refreshMap(where + " refresh")
}

// orderCase: "9.pat" vem antes de "000.pat" no readdir, e 005.pat existe
// sem ser listado (o limite é o maior número, não o último); às vezes o
// 000.pat tem erro (o 005 não é aplicado).
func (w *pfWorld) orderCase(r *rand.Rand, where string) {
	files := map[string]any{}
	put := func(p, text string) {
		w.m.files[p] = []byte(text)
		files[p] = hex.EncodeToString([]byte(text))
	}
	head := "sector"
	if r.IntN(2) == 0 {
		head = "sektor"
	}
	limit := "9.pat" // o limite que deixa o 005 entrar; "6.pat.bak" não conta
	if r.IntN(2) == 0 {
		limit = "6.pat.bak"
	}
	put("/sv/"+limit, "# nada\n")
	put("/sv/000.pat", head+" 1000,1000,7\n1-1: NoLogout\n")
	var all strings.Builder // o setor inteiro: os campos de casa também (preservados só com save-houses)
	all.WriteString("sector 1000,1000,7\n")
	for fx := 0; fx < 32; fx++ {
		for fy := 0; fy < 32; fy++ {
			fmt.Fprintf(&all, "%d-%d: Content={118}\n", fx, fy)
		}
	}
	put("/sv/005.pat", all.String())
	names := []string{limit, "000.pat"}
	if r.IntN(2) == 0 {
		put("/sv/save-houses", "")
		names = append(names, "save-houses")
	}
	for _, n := range names {
		if !slices.Contains(w.dir, n) {
			w.dir = append(w.dir, n)
		}
	}
	if err := w.emu.OS(map[string]any{"files": files, "dirs": map[string]any{"/sv": w.dir}}); err != nil {
		w.t.Fatal(err)
	}
	w.apply(where + " ordem")
}

// compareFiles confere os arquivos de SAVEPATH e do ORIGMAP.
func (w *pfWorld) compareFiles(where string) {
	t := w.t
	st, err := w.emu.OSGet()
	if err != nil {
		t.Fatal(err)
	}
	for p, h := range st.Files {
		if len(p) < 3 || (p[:3] != "/sv" && p[:2] != "/o") {
			continue
		}
		g, ok := w.m.files[p]
		if !ok || hex.EncodeToString(g) != h {
			t.Fatalf("%s: arquivo %s Go %q (%v), original %s", where, p, g, ok, h)
		}
	}
	for p := range w.m.files {
		if len(p) >= 3 && (p[:3] == "/sv" || p[:2] == "/o") {
			if _, ok := st.Files[p]; !ok {
				t.Fatalf("%s: arquivo %s só no Go", where, p)
			}
		}
	}
}

func (w *pfWorld) fileExists(p string) bool { _, ok := w.m.files[p]; return ok }

func (w *pfWorld) apply(where string) {
	t := w.t
	w.slotsDue = true
	apply := func(x, y, z int32, patch func() error) error {
		w.sector = [3]int32{x, y, z}
		return w.rf.ApplyPatch(x, y, z, patch)
	}
	err := w.mp.ApplyPatches(w.st, "/sv", w.fileExists, apply, w.cl.CleanHouseField)
	o := call(t, w.emu, "_Z12ApplyPatchesv")
	w.sameAll(where+" ApplyPatches", err, o)
	w.unlockAll(where)
	w.slotsDue = false
	w.compareFiles(where)
}

func (w *pfWorld) refreshMap(where string) {
	t := w.t
	w.slotsDue = true
	w.mp.RefreshMap(w.st, w.fileExists, func(x, y, z int32) bool {
		w.players.rec("TFindCreatures 31 31 %d %d 1", x*32+16, y*32+16)
		return w.rf.Refreshable(x, y, z)
	})
	o := call(t, w.emu, "_Z10RefreshMapv")
	w.sameAll(where+" RefreshMap", nil, o)
	w.slotsDue = false
}

func TestPatchFilesAgainstOriginal(t *testing.T) {
	t.Parallel()
	worlds := 30
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 351, 352, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newPfWorld(t, emu, r)
			for n := 0; n < 4; n++ {
				where := fmt.Sprintf("mundo %d vez %d", k, n)
				if r.IntN(3) != 0 {
					w.patches(r)
					w.apply(where)
				}
				if r.IntN(8) == 0 { // SAVEPATH sem o diretório
					if err := emu.WriteGlobalBytes("SAVEPATH", []byte("/nx\x00")); err != nil {
						t.Fatal(err)
					}
					err := w.mp.ApplyPatches(w.st, "/nx", w.fileExists, w.rf.ApplyPatch, w.cl.CleanHouseField)
					w.sameAll(where+" ApplyPatches sem diretório", err, call(t, emu, "_Z12ApplyPatchesv"))
					if err := emu.WriteGlobalBytes("SAVEPATH", []byte("/sv\x00")); err != nil {
						t.Fatal(err)
					}
				}
				if r.IntN(2) == 0 {
					w.refreshMap(where)
				}
				if r.IntN(3) == 0 {
					w.refreshCase(r, where)
				}
				if r.IntN(4) == 0 {
					w.orderCase(r, where)
				}
				if r.IntN(3) == 0 {
					w.furnishHouses(r)
				}
			}
			w.compareSlots(fmt.Sprintf("mundo %d fim", k))
		}
	})
}
