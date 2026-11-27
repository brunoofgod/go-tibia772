package differential

import (
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Layout de vector<TObjectType> (ObjectTypes, 368 bytes) e de TObjectType
// (340 bytes), conferidos no assembly de objects.c.
const (
	vecMin, vecMax, vecStart, vecData = 0, 4, 8, 0x16c
	otSize                            = 340
	otName, otDesc, otFlags           = 0, 4, 8
	otAttrs, otOffsets                = 20, 268
)

var boundaryWords = []string{"doom", "fire", "frost"}

var objectWords = []string{"sword", "long sword", "apple", "red apple", "gold coin", "armor", "golden armor",
	"knife", "vial of water", "fish", "torch", "box", "shield", "wooden shield", "deer", "key", "door",
	"\xe4pfel", "Sword", "rope", "dead deer", "bag", "throwing knife"}

func randomObjectTypeName(r *rand.Rand) string {
	w := objectWords[r.IntN(len(objectWords))]
	switch r.IntN(8) {
	case 0:
		return w
	case 1:
		return "some " + w
	case 2:
		return "" // nome vazio
	case 3: // nomes longos para o corte de 49 bytes da busca por palavra
		return "a " + w + " of the " + strings.Repeat("ancient ", 1+r.IntN(4))
	case 4:
		// O nome sem artigo com 47 ou 48 bytes: " nome " cortado em 49 bytes
		// inclui a última palavra só no primeiro caso (QUIRK do corte).
		last := boundaryWords[r.IntN(len(boundaryWords))]
		n := 47 + r.IntN(2) - (len(w) + len(" of ") + 1 + len(last))
		// Sem artigo: com artigo, 50 bytes já caem no QUIRK de text.Plural.
		return w + " of " + strings.Repeat("x", max(n, 1)) + " " + last
	}
	if strings.IndexByte("aeiou", w[0]) >= 0 {
		return "an " + w
	}
	return "a " + w
}

// randomObjectsSrv gera um objects.srv com os tipos ids. Com errKind >= 0,
// injeta esse erro (um de cada tipo que LoadObjects detecta) num tipo
// sorteado.
func randomObjectsSrv(r *rand.Rand, ids []int32, errKind int) string {
	var b strings.Builder
	flagCase := func(s string) string {
		switch r.IntN(3) {
		case 0:
			return strings.ToLower(s)
		case 1:
			return strings.ToUpper(s)
		}
		return s
	}
	meanings, nextMeaning := r.Perm(49), 0
	sep := func() string { return []string{",", ", ", " ", ",,", " , "}[r.IntN(5)] }
	errAt := -1
	if errKind >= 0 {
		errAt = r.IntN(len(ids))
	}
	if errKind == 0 {
		b.WriteString("Name = \"antes\"\n") // chave antes do primeiro TypeID
	}
	for k, id := range ids {
		bad := func(kind int) bool { return k == errAt && errKind == kind }
		fmt.Fprintf(&b, "%s = %d # comentário\n", flagCase("TypeID"), id)
		if r.IntN(5) != 0 {
			fmt.Fprintf(&b, "Name = \"%s\"\n", randomObjectTypeName(r))
		}
		if r.IntN(3) == 0 {
			fmt.Fprintf(&b, "Description = \"%s\"\n", randFrom(r, alphaMixed+" "+latin1, 30))
		}
		for blocks := r.IntN(3); blocks > 0; blocks-- { // QUIRK: vários blocos de flags
			var fs []string
			for n := r.IntN(8); n > 0; n-- {
				fs = append(fs, flagCase(flagNameForTest(r)))
			}
			if bad(1) {
				fs = append(fs, "NoSuchFlag")
			}
			fmt.Fprintf(&b, "Flags = {%s}\n", strings.Join(fs, sep()))
		}
		if r.IntN(4) != 0 || bad(2) || bad(3) {
			var as []string
			hasMeaning := false
			for n := r.IntN(6); n > 0; n-- {
				a := typeAttrNameForTest(r)
				v := int32(r.IntN(2000)) - 100
				if r.IntN(10) == 0 {
					v = int32(r.Uint32())
				}
				if strings.EqualFold(a, "Meaning") {
					if nextMeaning < 49 && meanings[nextMeaning] == 48 {
						nextMeaning++ // 49 fica para o caso explícito abaixo
					}
					if hasMeaning || nextMeaning >= 49 {
						continue
					}
					hasMeaning = true
					v = int32(meanings[nextMeaning] + 1)
					nextMeaning++
				}
				as = append(as, fmt.Sprintf("%s=%d", flagCase(a), v))
			}
			if k == 0 && r.IntN(2) == 0 && !hasMeaning && !bad(2) { // significado 49: QUIRK, além do fim de SpecialObjects
				as = append(as, "Meaning=49")
				hasMeaning = true
			}
			if bad(2) { // significado inválido ou repetido
				as = append(as, fmt.Sprintf("Meaning=%d", []int32{0, 50, -3, int32(meanings[0] + 1)}[r.IntN(4)]))
			}
			if bad(3) {
				as = append(as, "NoSuchAttribute=1")
			}
			fmt.Fprintf(&b, "Attributes = {%s}\n", strings.Join(as, sep()))
		}
		switch {
		case bad(4):
			b.WriteString("Weird = 3\n") // QUIRK: chave desconhecida não consome o valor
		case bad(5):
			b.WriteString("= 3\n")
		case bad(6):
			b.WriteString([]string{"Flags = {Take, 3}\n", "Flags = {Take; Bank}\n"}[r.IntN(2)])
		case bad(7):
			b.WriteString("Description = \"sem fim\n")
		case bad(8):
			b.WriteString("Weird = Take\n") // chave desconhecida cujo valor é um identificador: passa
		}
	}
	return b.String()
}

// errKindFor faz um caso a cada três ter um erro, alternando os 9 tipos.
func errKindFor(c int) int {
	if c%3 != 0 {
		return -1
	}
	return (c / 3) % 9
}

func flagNameForTest(r *rand.Rand) string {
	// Flags que mudam o comportamento observado ficam mais frequentes.
	if r.IntN(3) == 0 {
		return []string{"Container", "Chest", "Unmove", "Take", "Cumulative", "Key", "Text", "Bank"}[r.IntN(8)]
	}
	for f := item.Flag(0); f < item.NumFlags; f++ {
		if r.IntN(int(item.NumFlags-f)) == 0 {
			return flagNameOf(f)
		}
	}
	return "Bank"
}

func typeAttrNameForTest(r *rand.Rand) string {
	if r.IntN(4) == 0 {
		return "Meaning"
	}
	for a := item.TypeAttribute(0); a < item.NumTypeAttributes; a++ {
		if r.IntN(int(item.NumTypeAttributes-a)) == 0 {
			return attrNameOf(a)
		}
	}
	return "Weight"
}

// flagNameOf e attrNameOf usam as buscas por nome do próprio Go: um nome
// inválido aqui faria o gerador produzir "Unknown flag" demais, e o L2 de
// FlagByName confere as tabelas contra o original.
func flagNameOf(f item.Flag) string {
	for _, n := range testFlagNames {
		if item.FlagByName(n) == f {
			return n
		}
	}
	return "Bank"
}

func attrNameOf(a item.TypeAttribute) string {
	for _, n := range testAttrNames {
		if item.TypeAttributeByName(n) == a {
			return n
		}
	}
	return "Weight"
}

var testFlagNames = strings.Fields(`Bank Clip Bottom Top Container Chest Cumulative UseEvent ChangeUse ForceUse
MultiUse DistUse MovementEvent CollisionEvent SeparationEvent Key KeyDoor NameDoor LevelDoor QuestDoor Bed Food
Rune Information Text Write WriteOnce LiquidContainer LiquidSource LiquidPool TeleportAbsolute TeleportRelative
Unpass Unmove Unthrow Unlay Avoid MagicField RestrictLevel RestrictProfession Take Hang HookSouth HookEast Rotate
Destroy Clothes SkillBoost Protection Light RopeSpot Corpse Expire ExpireStop WearOut Weapon Shield Bow Throw Wand
Ammo Armor Height Disguise ShowDetail Special`)

var testAttrNames = strings.Fields(`Waypoints Capacity ChangeTarget KeydoorTarget NamedoorTarget LeveldoorTarget
QuestdoorTarget Nutrition InformationType FontSize MaxLength MaxLengthOnce SourceLiquidType AbsTeleportEffect
RelTeleportDisplacement RelTeleportEffect AvoidDamageTypes MinimumLevel Professions Weight RotateTarget
DestroyTarget BodyPosition SkillNumber SkillModification ProtectionDamageTypes DamageReduction Brightness
LightColor CorpseType TotalExpireTime ExpireTarget TotalUses WearoutTarget WeaponType WeaponAttackValue
WeaponDefendValue ShieldDefendValue BowRange BowAmmoType ThrowRange ThrowAttackValue ThrowDefendValue
ThrowMissile ThrowSpecialEffect ThrowEffectStrength ThrowFragility WandRange WandManaConsumption
WandAttackStrength WandAttackVariation WandDamageType WandMissile AmmoType AmmoAttackValue AmmoMissile
AmmoSpecialEffect AmmoEffectStrength ArmorValue Elevation DisguiseTarget Meaning`)

func randomConversionList(r *rand.Rand, ids []int32) string {
	var b strings.Builder
	ws := func() string { return []string{" ", "  ", "\t", " \t "}[r.IntN(4)] }
	n := r.IntN(60) + 1
	for i := 0; i < n; i++ {
		t := ids[r.IntN(len(ids))]
		if t < 1 || t > 8191 {
			t = 100
		}
		if r.IntN(120) == 0 {
			t = []int32{0, -1, 8192, 9000}[r.IntN(4)] // tipo inválido
		}
		fmt.Fprintf(&b, "%d%s%d%s%d", r.IntN(256), ws(), r.IntN(256), ws(), t)
		if i < n-1 || r.IntN(2) == 0 {
			b.WriteString([]string{"\n", "\r\n", "\n\n", " \n"}[r.IntN(4)])
		}
	}
	if r.IntN(15) == 0 { // QUIRK: linha incompleta no fim
		fmt.Fprintf(&b, "%d %d", r.IntN(256), r.IntN(256))
	}
	return b.String()
}

func randomTypeIDs(r *rand.Rand) []int32 {
	var ids []int32
	for i := r.IntN(10); i >= 0; i-- {
		ids = append(ids, int32(r.IntN(11)))
	}
	if r.IntN(2) == 0 {
		ids = append(ids, item.CreatureContainer)
	}
	for i := r.IntN(60) + 5; i > 0; i-- {
		ids = append(ids, 100+int32(r.IntN(300)))
	}
	switch r.IntN(30) {
	case 0:
		ids = append(ids, 5000+int32(r.IntN(30))) // estende o vetor para cima
	case 1:
		ids = append(ids, -int32(r.IntN(3))-1) // estende para baixo e falha
	}
	r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	return ids
}

func le32(v int32) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(v)) }

type logSink struct{ msgs []string }

func (l *logSink) Error(s string) { l.msgs = append(l.msgs, s) }

// objectsEnv é o script.Env sobre arquivos em memória, com os logs no mesmo
// destino que os do catálogo (a ordem importa).
func objectsEnv(files map[string]string, logs *logSink) script.Env {
	return script.Env{
		Open: func(p string) (io.ReadCloser, error) {
			s, ok := files[p]
			if !ok {
				return nil, fmt.Errorf("não existe")
			}
			return io.NopCloser(strings.NewReader(s)), nil
		},
		Log:      logs.Error,
		Describe: func(error) (int, string) { return 2, "No such file or directory" },
	}
}

func TestObjectTypesAgainstOriginal(t *testing.T) {
	t.Parallel()
	cases, opsPer := 80, 200
	if testing.Short() {
		cases, opsPer = 12, 80
	}
	var ops, loadErrors atomic.Int64
	all := inShards(t, 2, cases, 51, 52, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		fresh := true
		var initialHeader []byte
		var touched []int32
		for c := lo; c < hi; c++ {
			if fresh {
				if err := emu.Reset(); err != nil {
					t.Fatal(err)
				}
				call(t, emu, "_GLOBAL__I_FlagNames")
				h, err := emu.ReadGlobalBytes("ObjectTypes", 368)
				if err != nil {
					t.Fatal(err)
				}
				initialHeader, touched, fresh = h, nil, false
			} else { // volta ao estado do início sem recriar o emulador
				if err := emu.WriteGlobalBytes("ObjectTypes", initialHeader); err != nil {
					t.Fatal(err)
				}
				data := binary.LittleEndian.Uint32(initialHeader[vecData:])
				for _, id := range touched {
					if id >= 0 && id <= 5000 {
						if err := writeMem(emu, data+uint32(id)*otSize, make([]byte, otSize)); err != nil {
							t.Fatal(err)
						}
					}
				}
				if err := emu.WriteGlobalBytes("SpecialObjects", make([]byte, 200)); err != nil {
					t.Fatal(err)
				}
			}
			ids := randomTypeIDs(r)
			touched = ids
			files := map[string]string{"/d/objects.srv": randomObjectsSrv(r, ids, errKindFor(c)), "/d/conversion.lst": randomConversionList(r, ids)}
			if err := emu.OS(map[string]any{"clear": true, "files": memFiles(files).hex(), "fopen_fail": false, "fclose_errno": nil}); err != nil {
				t.Fatal(err)
			}
			if err := emu.WriteGlobalBytes("DATAPATH", []byte("/d\x00")); err != nil {
				t.Fatal(err)
			}
			logs := &logSink{}
			cat := item.NewCatalog(logs)
			env := objectsEnv(files, logs)
			where := fmt.Sprintf("caso %d", c)

			o := call(t, emu, "_Z11LoadObjectsv")
			gerr := objecttypes.LoadObjects(env, "/d", cat)
			if errText(gerr) != o.ThrownText() {
				t.Fatalf("%s LoadObjects: erro Go %q, original %q\n%s", where, errText(gerr), o.ThrownText(), files["/d/objects.srv"])
			}
			sameMsgs(t, where+" LoadObjects", logs, o)
			if gerr != nil {
				loadErrors.Add(1)
			}
			logs.msgs = nil
			o = call(t, emu, "_Z18LoadConversionListv")
			gerr = objecttypes.LoadConversionList(env, "/d", cat)
			if errText(gerr) != o.ThrownText() {
				t.Fatalf("%s LoadConversionList: erro Go %q, original %q\n%s", where, errText(gerr), o.ThrownText(), files["/d/conversion.lst"])
			}
			sameMsgs(t, where+" LoadConversionList", logs, o)

			compareCatalog(t, emu, cat, where)
			ops.Add(int64(compareQueries(t, r, emu, cat, logs, where, opsPer, ids)))

			if lo, hi := cat.Range(); lo != 0 || hi != 5000 {
				fresh = true // o vetor foi realocado: recria o emulador no próximo caso
			}
		}
	})
	le := int(loadErrors.Load())
	t.Logf("%d casos (%d com erro em LoadObjects), %d consultas comparadas", cases, le, ops.Load())
	if all && !testing.Short() && (le < cases/8 || le > cases/2) {
		t.Fatalf("distribuição ruim de erros: %d de %d", le, cases)
	}
}

func writeMem(emu *emuclient.Client, addr uint32, data []byte) error {
	return emu.Write(addr, data)
}

func sameMsgs(t *testing.T, where string, logs *logSink, o emuclient.Result) {
	t.Helper()
	if strings.Join(logs.msgs, "") != strings.Join(o.Errors(), "") {
		t.Fatalf("%s: logs Go %q, original %q", where, logs.msgs, o.Errors())
	}
	logs.msgs = nil
}

func readCStr(t *testing.T, emu *emuclient.Client, p uint32) (string, bool) {
	t.Helper()
	if p == 0 {
		return "", false
	}
	b, err := emu.Read(p, 4000)
	if err != nil {
		t.Fatal(err)
	}
	return cstr(b), true
}

// compareCatalog confere a faixa, os tipos especiais e, para cada tipo, o
// que é observável: nome, descrição, flags, atributos com a flag certa e
// posições dos atributos de instância.
func compareCatalog(t *testing.T, emu *emuclient.Client, cat *item.Catalog, where string) {
	t.Helper()
	h, err := emu.ReadGlobalBytes("ObjectTypes", 368)
	if err != nil {
		t.Fatal(err)
	}
	i32 := func(b []byte, off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
	min, max, start := i32(h, vecMin), i32(h, vecMax), i32(h, vecStart)
	data := binary.LittleEndian.Uint32(h[vecData:])
	if lo, hi := cat.Range(); lo != min || hi != max {
		t.Fatalf("%s: faixa Go %d..%d, original %d..%d", where, lo, hi, min, max)
	}
	from, to := min, max
	if to > 450 { // os tipos gerados ficam abaixo de 400; o resto do fim é conferido em separado
		to = 450
	}
	raw, err := emu.Read(data+uint32(from-start)*otSize, int(to-from+1)*otSize)
	if err != nil {
		t.Fatal(err)
	}
	if max > 5000 {
		tail, err := emu.Read(data+uint32(5000-start)*otSize, int(max-5000+1)*otSize)
		if err != nil {
			t.Fatal(err)
		}
		compareTypes(t, emu, cat, where, 5000, max, tail)
	}
	compareTypes(t, emu, cat, where, from, to, raw)

	sp, err := emu.ReadGlobalBytes("SpecialObjects", 200) // QUIRK: inclui a posição 49, além do fim
	if err != nil {
		t.Fatal(err)
	}
	for m := int32(1); m <= 49; m++ {
		want := i32(sp, int(m)*4)
		got := cat.SpecialObject(item.SpecialMeaning(m)).ID()
		if got != want {
			t.Fatalf("%s: SpecialObjects[%d] Go %d, original %d", where, m, got, want)
		}
	}

	og, _ := emu.ReadGlobalBytes("OldGroup", 8192)
	on, _ := emu.ReadGlobalBytes("OldNumber", 8192)
	nt, _ := emu.ReadGlobalBytes("NewType", 65536*4)
	for g := 0; g < 256; g++ {
		for n := 0; n < 256; n++ {
			want := i32(nt, (g<<8|n)*4)
			if got := cat.OldTypeExists(byte(g), byte(n)); got != (want >= 0) {
				t.Fatalf("%s: NewType[%d/%d] existe Go %v, original %d", where, g, n, got, want)
			}
			if want >= 0 && cat.Exists(want) {
				if got := cat.NewType(byte(g), byte(n)).ID(); got != want {
					t.Fatalf("%s: NewType[%d/%d] Go %d, original %d", where, g, n, got, want)
				}
			}
		}
	}
	for id := int32(0); id <= 8191 && id <= max; id++ {
		if id < min {
			continue
		}
		g, n, _ := cat.OldType(cat.Type(id))
		if g != og[id] || n != on[id] {
			t.Fatalf("%s: OldType(%d) Go %d/%d, original %d/%d", where, id, g, n, og[id], on[id])
		}
	}
}

func compareTypes(t *testing.T, emu *emuclient.Client, cat *item.Catalog, where string, from, to int32, raw []byte) {
	t.Helper()
	for id := from; id <= to; id++ {
		b := raw[int(id-from)*otSize:][:otSize]
		ty := cat.Type(id)
		name, _ := readCStr(t, emu, binary.LittleEndian.Uint32(b[otName:]))
		if id != item.CreatureContainer && len(name) < 64 {
			if got, _ := ty.Name(1); got != name {
				t.Fatalf("%s: nome do tipo %d Go %q, original %q", where, id, got, name)
			}
		}
		desc, hasDesc := readCStr(t, emu, binary.LittleEndian.Uint32(b[otDesc:]))
		if got, ok := ty.Description(); got != desc || ok != hasDesc {
			t.Fatalf("%s: descrição do tipo %d Go %q/%v, original %q/%v", where, id, got, ok, desc, hasDesc)
		}
		flag := func(f item.Flag) bool { return b[otFlags+int(f)/8]&(1<<(f%8)) != 0 }
		for f := item.Flag(0); f < item.NumFlags; f++ {
			if ty.HasFlag(f) != flag(f) {
				t.Fatalf("%s: flag %d do tipo %d Go %v, original %v", where, f, id, ty.HasFlag(f), flag(f))
			}
		}
		for a := item.InstanceAttribute(0); a < item.NumInstanceAttributes; a++ {
			want := int32(-1)
			if flag(instanceFlagForTest(a)) || (a == item.InstanceContent && flag(item.FlagChest)) {
				want = int32(binary.LittleEndian.Uint32(b[otOffsets+4*int(a):]))
			}
			if got := ty.AttributeOffset(a); got != want {
				t.Fatalf("%s: offset %d do tipo %d Go %d, original %d", where, a, id, got, want)
			}
		}
		for a := item.TypeAttribute(0); a < item.NumTypeAttributes; a++ {
			if !flag(typeFlagForTest(a)) {
				continue
			}
			if got, want := ty.Attribute(a), binary.LittleEndian.Uint32(b[otAttrs+4*int(a):]); got != want {
				t.Fatalf("%s: atributo %d do tipo %d Go %d, original %d", where, a, id, got, want)
			}
		}
	}
}

// As tabelas de dependência de flag vêm do original (InstanceAttributeFlags e
// TypeAttributeFlags), lidas pelo teste de consultas abaixo; aqui são
// descobertas pelo próprio Go, que o L2 de getAttribute/getAttributeOffset
// confere chamada a chamada.
func instanceFlagForTest(a item.InstanceAttribute) item.Flag { return instanceFlags[a] }
func typeFlagForTest(a item.TypeAttribute) item.Flag         { return typeFlags[a] }

var instanceFlags = [item.NumInstanceAttributes]item.Flag{4, 5, 6, 15, 16, 18, 19, 19, 22, 24, 24, 27, 29, 30, 37, 52, 53, 54}
var typeFlags = [item.NumTypeAttributes]item.Flag{0, 4, 8, 16, 17, 18, 19, 21, 23, 24, 25, 26, 28, 30, 31, 31, 36,
	38, 39, 40, 44, 45, 46, 47, 47, 48, 48, 49, 49, 51, 52, 52, 54, 54, 55, 55, 55, 56, 57, 57, 58, 58, 58, 58, 58,
	58, 58, 59, 59, 59, 59, 59, 59, 60, 60, 60, 60, 60, 61, 62, 63, 0}

// compareQueries chama as funções de consulta do original e do Go com
// argumentos aleatórios e compara resultado e logs.
func compareQueries(t *testing.T, r *rand.Rand, emu *emuclient.Client, cat *item.Catalog, logs *logSink, where string, n int, ids []int32) int {
	t.Helper()
	lo, hi := cat.Range()
	randID := func() int32 {
		switch r.IntN(6) {
		case 0:
			return lo - 1 - int32(r.IntN(3))
		case 1:
			return hi + 1 + int32(r.IntN(3))
		case 2:
			return int32(r.IntN(11))
		}
		return ids[r.IntN(len(ids))]
	}
	validID := func() int32 {
		for {
			if id := randID(); cat.Exists(id) {
				return id
			}
		}
	}
	searchNames := []string{"sword", "SWORD", "long sword", "apple", "gold coin", "coin", "armor", "knife",
		"vial", "of", "ancient", "deer", "\xe4pfel", "", "nothing", "a sword", "swords", "the ancient",
		"doom", "fire", "frost", "doom", "fire", "frost"}
	for k := 0; k < n; k++ {
		logs.msgs = nil
		var desc string
		var o emuclient.Result
		var mismatch string
		switch op := r.IntN(12); op {
		case 0:
			id, cnt := validID(), int32(r.IntN(5))-1
			if name, _ := cat.Type(id).Name(1); len(name) >= 64 {
				continue
			}
			logs.msgs = nil
			desc = fmt.Sprintf("getName(%d, %d)", id, cnt)
			o = callString(t, emu, "_ZN10ObjectType7getNameEi", emuclient.Bytes(le32(id)), cnt)
			name, ok := cat.Type(id).Name(cnt)
			if (o.RetStr != nil) != ok || (ok && *o.RetStr != name) {
				mismatch = fmt.Sprintf("Go %q/%v, original %v", name, ok, o.RetStr)
			}
		case 1:
			id := validID()
			desc = fmt.Sprintf("getFlag(%d)", id)
			f := item.Flag(r.IntN(int(item.NumFlags)))
			o = call(t, emu, "_ZN10ObjectType7getFlagE4FLAG", emuclient.Bytes(le32(id)), int32(f))
			if got := cat.Type(id).HasFlag(f); got != (o.EAX != 0) {
				mismatch = fmt.Sprintf("flag %d Go %v, original %d", f, got, o.EAX)
			}
		case 2:
			id, a := validID(), item.TypeAttribute(r.IntN(int(item.NumTypeAttributes)))
			desc = fmt.Sprintf("getAttribute(%d, %d)", id, a)
			o = call(t, emu, "_ZN10ObjectType12getAttributeE13TYPEATTRIBUTE", emuclient.Bytes(le32(id)), int32(a))
			if got := cat.Type(id).Attribute(a); got != o.EAX {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAX)
			}
		case 3:
			id, a := validID(), item.InstanceAttribute(r.IntN(int(item.NumInstanceAttributes)))
			desc = fmt.Sprintf("getAttributeOffset(%d, %d)", id, a)
			o = call(t, emu, "_ZN10ObjectType18getAttributeOffsetE17INSTANCEATTRIBUTE", emuclient.Bytes(le32(id)), int32(a))
			if got := cat.Type(id).AttributeOffset(a); got != o.EAXI32 {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.EAXI32)
			}
		case 4:
			id := validID()
			desc = fmt.Sprintf("getDescription(%d)", id)
			o = callString(t, emu, "_ZN10ObjectType14getDescriptionEv", emuclient.Bytes(le32(id)))
			d, ok := cat.Type(id).Description()
			if (o.RetStr != nil) != ok || (ok && *o.RetStr != d) {
				mismatch = fmt.Sprintf("Go %q/%v, original %v", d, ok, o.RetStr)
			}
		case 5:
			m := int32(r.IntN(53)) - 1
			desc = fmt.Sprintf("GetSpecialObject(%d)", m)
			o = call(t, emu, "_Z16GetSpecialObject14SPECIALMEANING", emuclient.Out("i32"), m)
			if got := cat.SpecialObject(item.SpecialMeaning(m)).ID(); int64(got) != o.OutInt(0) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		case 6:
			s, movable := searchNames[r.IntN(len(searchNames))], r.IntN(2) == 0
			desc = fmt.Sprintf("GetObjectTypeByName(%q, %v)", s, movable)
			o = call(t, emu, "_Z19GetObjectTypeByNamePcb", emuclient.Out("i32"), emuclient.Str(s), map[bool]int{true: 1}[movable])
			if got := cat.TypeByName(s, movable).ID(); int64(got) != o.OutInt(0) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		case 7:
			g, nn := byte(r.IntN(256)), byte(r.IntN(256))
			if r.IntN(2) == 0 {
				g = 0
			}
			desc = fmt.Sprintf("GetNewObjectType(%d, %d)", g, nn)
			o = call(t, emu, "_Z16GetNewObjectTypehh", emuclient.Out("i32"), int(g), int(nn))
			if got := cat.NewType(g, nn).ID(); int64(got) != o.OutInt(0) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		case 8:
			// Em Go não existe ObjectType com TypeID inválido (Type o troca por 0).
			id := validID()
			if id > 8191 || id < 0 {
				continue // fora de OldGroup no original (indefinido)
			}
			desc = fmt.Sprintf("GetOldObjectType(%d)", id)
			o = call(t, emu, "_Z16GetOldObjectType10ObjectTypeRhS0_", emuclient.Bytes(le32(id)), emuclient.OutInit("u8", 0x55), emuclient.OutInit("u8", 0x66))
			g, nn, _ := cat.OldType(cat.Type(id))
			if int64(g) != o.OutInt(1) || int64(nn) != o.OutInt(2) {
				mismatch = fmt.Sprintf("Go %d/%d, original %d/%d", g, nn, o.OutInt(1), o.OutInt(2))
			}
		case 9:
			id := randID()
			desc = fmt.Sprintf("setTypeID(%d)", id)
			o = call(t, emu, "_ZN10ObjectType9setTypeIDEi", emuclient.OutInit("i32", 777), id)
			if got := cat.Type(id).ID(); int64(got) != o.OutInt(0) {
				mismatch = fmt.Sprintf("Go %d, original %d", got, o.OutInt(0))
			}
		case 10:
			id := randID()
			desc = fmt.Sprintf("ObjectTypeExists(%d)", id)
			o = call(t, emu, "_Z16ObjectTypeExistsi", id)
			if got := cat.Exists(id); got != (o.EAX&0xff != 0) {
				mismatch = fmt.Sprintf("Go %v, original %d", got, o.EAX)
			}
		default:
			names := append(append([]string{}, testFlagNames...), testAttrNames...)
			s := names[r.IntN(len(names))]
			switch r.IntN(3) {
			case 0:
				s = strings.ToUpper(s)
			case 1:
				s += "x"
			}
			desc = fmt.Sprintf("GetFlagByName/GetTypeAttributeByName(%q)", s)
			of := call(t, emu, "_Z13GetFlagByNamePc", emuclient.Str(s))
			oa := call(t, emu, "_Z22GetTypeAttributeByNamePc", emuclient.Str(s))
			if int32(item.FlagByName(s)) != of.EAXI32 || int32(item.TypeAttributeByName(s)) != oa.EAXI32 {
				mismatch = fmt.Sprintf("Go %d/%d, original %d/%d", item.FlagByName(s), item.TypeAttributeByName(s), of.EAXI32, oa.EAXI32)
			}
			o = of
		}
		if mismatch != "" {
			t.Fatalf("%s %s: %s", where, desc, mismatch)
		}
		if strings.Join(logs.msgs, "") != strings.Join(o.Errors(), "") {
			t.Fatalf("%s %s: logs Go %q, original %q", where, desc, logs.msgs, o.Errors())
		}
	}
	logs.msgs = nil
	return n
}

func callString(t *testing.T, emu *emuclient.Client, fn string, args ...any) emuclient.Result {
	t.Helper()
	r, err := emu.CallString(fn, args...)
	if err != nil {
		t.Fatalf("%s: %v", fn, err)
	}
	return r
}
