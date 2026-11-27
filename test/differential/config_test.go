package differential

import (
	"encoding/binary"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"strings"
	"syscall"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/platform/config"
	"github.com/brunoofgod/go-tibia772/internal/platform/fsutil"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

func TestDisguisePasswordAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(29, 30))
	for i := 0; i < n; i++ {
		password := randFrom(r, anyChars, 10)
		key := config.PasswordKey
		if r.IntN(3) == 0 {
			key = randFrom(r, anyChars, 12)
		}
		o := call(t, emu, "_Z16DisguisePasswordPcPKc", emuclient.Bytes([]byte(password+"\x00")), emuclient.Str(key))
		got, err := config.DisguisePassword(password, key)
		if errText(err) != o.ThrownText() {
			t.Fatalf("Disguise(%q, %q): erro Go %v, original %q", password, key, err, o.ThrownText())
		}
		if err == nil && got != cstr(o.OutBytes(0)) {
			t.Fatalf("Disguise(%q, %q): Go %q, original %q", password, key, got, cstr(o.OutBytes(0)))
		}
	}
}

// Endereço do TReadScriptFile local de ReadConfig (ebp-0x3ff8) quando a
// chamada começa no topo da pilha do emulador sem argumentos. Serve para
// rodar o destrutor depois de uma exceção, que o emulador não desempilha.
const readConfigScriptObj = 0x7F800000 - 0x1000 - 4 - 4 - 0x3FF8

// quoted escapa um texto para o formato de string do script.
func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// fit gera um texto que cabe no vetor char[size] do original.
func fit(r *rand.Rand, size int) string {
	return randFrom(r, alphaMixed+"0123456789 ./:-_"+latin1, size-1)
}

func randomKeyCase(r *rand.Rand, key string) string {
	b := []byte(key)
	for i := range b {
		if r.IntN(3) == 0 && b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 32
		}
	}
	return string(b)
}

// randomConfig gera um .tibia com chaves válidas e, às vezes, erros.
func randomConfig(r *rand.Rand) string {
	var b strings.Builder
	num := func() string {
		if r.IntN(4) == 0 {
			return fmt.Sprintf("-%d", r.IntN(1000))
		}
		return fmt.Sprint(r.IntN(70000))
	}
	pw := func() string {
		if r.IntN(15) == 0 {
			return fit(r, 11) // às vezes longa demais: "key … too short"
		}
		return fit(r, 9)
	}
	entries := r.IntN(14) + 1
	for i := 0; i < entries; i++ {
		var line string
		switch k := r.IntN(14); k {
		case 0:
			path := []string{"binpath", "mappath", "origmappath", "datapath", "monsterpath", "npcpath", "userpath", "logpath", "savepath"}[r.IntN(9)]
			line = randomKeyCase(r, path) + " = " + quoted(fit(r, 60))
		case 1:
			line = randomKeyCase(r, []string{"shm", "adminport", "querymanagerport", "debuglevel", "beat"}[r.IntN(5)]) + " = " + num()
		case 2:
			line = randomKeyCase(r, []string{"adminaddress", "querymanageraddress"}[r.IntN(2)]) + " = " + quoted(fit(r, 16))
		case 3:
			line = randomKeyCase(r, []string{"querymanageradminpw", "querymanagergamepw", "querymanagerwebpw"}[r.IntN(3)]) + " = " + quoted(fit(r, 9))
		case 4:
			line = "State = " + []string{"private", "Private", "public", "x"}[r.IntN(4)]
		case 5:
			line = "World = " + quoted(fit(r, 30))
		case 6, 7:
			db := []string{"admindatabase", "volatiledatabase", "webdatabase", "forumdatabase", "managerdatabase"}[r.IntN(5)]
			line = fmt.Sprintf("%s = (%s, %s, %s, %s, %s, %s)", randomKeyCase(r, db), []string{"mysql", "PostgreSQL", "x"}[r.IntN(3)],
				quoted(fit(r, 30)), quoted(fit(r, 30)), quoted(pw()), quoted(fit(r, 30)), quoted(fit(r, 6)))
		case 8, 9:
			var qs []string
			for q := r.IntN(4) + 1; q > 0; q-- {
				qs = append(qs, fmt.Sprintf("(%s,%s,%s)", quoted(fit(r, 50)), num(), quoted(pw())))
			}
			sep := []string{",", ";", "!", ","}[r.IntN(4)] // QUIRK: qualquer especial separa
			line = "QueryManager = {" + strings.Join(qs, sep) + "}"
		case 10:
			line = "# " + fit(r, 30)
		case 11: // erros: chave desconhecida, sem "=", tipo errado, valor faltando
			line = []string{"GamePort = 7172", "World \"x\"", "Beat = \"50\"", "SHM =", "123 = 4", "World = 5"}[r.IntN(6)]
			if r.IntN(3) != 0 {
				line = "# " + line // na maioria das vezes fica comentado, para o arquivo seguir
			}
		case 12:
			line = `@"extra.cfg"` // include relativo ao .tibia
		default:
			line = ""
		}
		b.WriteString(line)
		b.WriteString([]string{"\n", "\n\n", " ", "\r\n"}[r.IntN(4)])
	}
	return b.String()
}

// originalConfig lê os globais de config.c do emulador.
func originalConfig(t *testing.T, emu *emuclient.Client) config.Config {
	t.Helper()
	get := func(name string, size int) []byte {
		b, err := emu.ReadGlobalBytes(name, size)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	str := func(name string, size int) string { return cstr(get(name, size)) }
	i32 := func(name string) int32 { return int32(binary.LittleEndian.Uint32(get(name, 4))) }
	db := func(name string) config.DatabaseSettings {
		b := get(name, 156)
		return config.DatabaseSettings{Product: cstr(b[0:30]), Database: cstr(b[30:60]), Login: cstr(b[60:90]),
			Password: cstr(b[90:120]), Host: cstr(b[120:150]), Port: cstr(b[150:156])}
	}
	c := config.Config{
		BinPath: str("BINPATH", 4096), DataPath: str("DATAPATH", 4096), LogPath: str("LOGPATH", 4096),
		MapPath: str("MAPPATH", 4096), MonsterPath: str("MONSTERPATH", 4096), NPCPath: str("NPCPATH", 4096),
		OrigMapPath: str("ORIGMAPPATH", 4096), SavePath: str("SAVEPATH", 4096), UserPath: str("USERPATH", 4096),
		SHMKey: i32("SHMKey"), AdminPort: i32("AdminPort"), GamePort: i32("GamePort"), QueryManagerPort: i32("QueryManagerPort"),
		AdminAddress: str("AdminAddress", 16), GameAddress: str("GameAddress", 16), QueryManagerAddress: str("QueryManagerAddress", 16),
		QueryManagerAdminPW: str("QueryManagerAdminPW", 9), QueryManagerGamePW: str("QueryManagerGamePW", 9),
		QueryManagerWebPW: str("QueryManagerWebPW", 9),
		DebugLevel:        i32("DebugLevel"), PrivateWorld: get("PrivateWorld", 1)[0] != 0,
		WorldType: config.WorldType(i32("WorldType")), WorldName: str("WorldName", 30),
		MaxPlayers: i32("MaxPlayers"), MaxNewbies: i32("MaxNewbies"), PremiumPlayerBuffer: i32("PremiumPlayerBuffer"),
		PremiumNewbieBuffer: i32("PremiumNewbieBuffer"), Beat: i32("Beat"), RebootTime: i32("RebootTime"),
		AdminDatabase: db("ADMIN_DATABASE"), VolatileDatabase: db("VOLATILE_DATABASE"), WebDatabase: db("WEB_DATABASE"),
		ForumDatabase: db("FORUM_DATABASE"), ManagerDatabase: db("MANAGER_DATABASE"),
		NumberOfQueryManagers: i32("NumberOfQueryManagers"),
	}
	qm := get("QUERY_MANAGER", 880)
	for k := range c.QueryManager {
		e := qm[88*k:]
		c.QueryManager[k] = config.QueryManagerSettings{Host: cstr(e[0:50]),
			Port: int32(binary.LittleEndian.Uint32(e[52:])), Password: cstr(e[56:86])}
	}
	return c
}

func TestReadConfigAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(31, 32))
	runs := 600
	if testing.Short() {
		runs = 60
	}
	var g config.Config // persiste entre leituras, como os globais do original
	outcomes := map[string]int{}
	for i := 0; i < runs; i++ {
		// Onde está o .tibia: diretório atual, $HOME ou $home.
		vars := map[string]any{"HOME": nil, "home": nil}
		dir := ""
		switch r.IntN(4) {
		case 1:
			vars["HOME"], dir = "/home/game", "/home/game/"
		case 2:
			vars["home"], dir = "/srv/tibia", "/srv/tibia/"
		case 3:
			vars["HOME"], vars["home"], dir = "/home/x", "/srv/y", "/srv/y/"
		}
		files := memFiles{dir + ".tibia": randomConfig(r), dir + "extra.cfg": randomConfig(r)}
		statErrno := any(nil)
		switch r.IntN(20) {
		case 0:
			delete(files, dir+".tibia") // "cannot find config-file"
		case 1:
			statErrno = 13 // EACCES no stat: registrado e tratado como inexistente
		}
		if err := emu.OS(map[string]any{"clear": true, "files": files.hex(), "env": vars, "stat_errno": statErrno}); err != nil {
			t.Fatal(err)
		}

		var logs []string
		env := config.Env{
			Getenv: func(k string) (string, bool) {
				v, ok := vars[k].(string)
				return v, ok
			},
			FileExists: func(p string) bool {
				var log collectErrors
				var err error
				if statErrno != nil {
					err = syscall.Errno(statErrno.(int))
				} else if _, ok := files[p]; !ok {
					err = fs.ErrNotExist
				}
				ok := fsutil.StatResult(err, &log)
				logs = append(logs, log.msgs...)
				return ok
			},
			Script: files.scriptEnv(&logs),
		}
		gerr := g.Read(env)

		o := call(t, emu, "_Z10ReadConfigv")
		orig := o.Errors()
		// Depois do erro de recursão a profundidade fica em 3 e o destrutor do
		// original faria fclose(File[3]), fora do vetor: indefinido (na glibc
		// real, provável falha). Esse caso não compara o destrutor.
		recursion := o.ThrownText() == "Recursion depth too high"
		if o.Thrown != nil && !recursion { // reproduz o destrutor que o desempilhamento C++ rodaria
			d := call(t, emu, "_ZN15TReadScriptFileD1Ev", uint32(readConfigScriptObj))
			orig = append(orig, d.Errors()...)
		}
		if errText(gerr) != o.ThrownText() {
			t.Fatalf("run %d: erro Go %q, original %q\n--- .tibia ---\n%s", i, errText(gerr), o.ThrownText(), files[dir+".tibia"])
		}
		if recursion { // só os logs até a exceção
			logs = logs[:min(len(logs), len(orig))]
		}
		if strings.Join(logs, "") != strings.Join(orig, "") {
			t.Fatalf("run %d: logs Go %q, original %q", i, logs, orig)
		}
		if want := originalConfig(t, emu); g != want {
			t.Fatalf("run %d (erro %q): config difere\nGo:       %+v\noriginal: %+v\n--- .tibia ---\n%s", i, errText(gerr), g, want, files[dir+".tibia"])
		}
		outcome := "ok"
		if gerr != nil {
			outcome = gerr.Error()
			if j := strings.Index(outcome, ": "); j > 0 && strings.HasPrefix(outcome, "error in script-file") {
				outcome = "script: " + outcome[strings.LastIndex(outcome, ": ")+2:]
			}
		}
		outcomes[outcome]++
	}
	t.Logf("resultados: %v", outcomes)
	if !testing.Short() && outcomes["ok"] < runs/5 {
		t.Fatalf("poucas leituras completas (%d): o gerador erra demais", outcomes["ok"])
	}
}
