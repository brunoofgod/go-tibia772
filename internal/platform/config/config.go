package config

import (
	"io"
	"os"

	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/platform/fsutil"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

// PasswordKey é a chave fixa com que o original "disfarça" as senhas de
// banco de dados e do QueryManager lidas do .tibia.
//
// origin: PasswordKey (config.c:59)
const PasswordKey = "Pm-,o%yD"

// MaxQueryManagers é o tamanho do vetor QUERY_MANAGER.
//
// origin: MAX_NUMBER_OF_QUERYMANAGERS (config.c:17)
const MaxQueryManagers = 10

// WorldType é o tipo de PvP do mundo.
//
// origin: TWorldType (config.c)
type WorldType int32

const (
	Normal      WorldType = 0
	NonPvP      WorldType = 1
	PvPEnforced WorldType = 2
)

// DatabaseSettings descreve um banco de dados.
//
// origin: TDatabaseSettings (config.c), 156 bytes
type DatabaseSettings struct {
	Product, Database, Login, Password, Host, Port string
}

// QueryManagerSettings descreve um QueryManager.
//
// origin: TQueryManagerSettings (config.c), 88 bytes
type QueryManagerSettings struct {
	Host     string
	Port     int32
	Password string
}

// Config é a configuração do servidor de jogo lida do .tibia (os globais
// de config.c).
//
// Os textos são strings Go. No original eram vetores char de tamanho fixo
// (endereços de 16 bytes, nome do mundo de 30, senhas de 9…) e um valor
// maior estourava para o global seguinte; isso não é reproduzido.
type Config struct {
	BinPath, DataPath, LogPath, MapPath, MonsterPath, NPCPath, OrigMapPath, SavePath, UserPath string

	SHMKey, AdminPort, GamePort, QueryManagerPort  int32
	AdminAddress, GameAddress, QueryManagerAddress string

	QueryManagerAdminPW, QueryManagerGamePW, QueryManagerWebPW string

	DebugLevel   int32
	PrivateWorld bool
	WorldType    WorldType
	WorldName    string

	MaxPlayers, MaxNewbies, PremiumPlayerBuffer, PremiumNewbieBuffer int32
	Beat, RebootTime                                                 int32

	AdminDatabase, VolatileDatabase, WebDatabase, ForumDatabase, ManagerDatabase DatabaseSettings

	// QueryManager guarda as entradas lidas; só as NumberOfQueryManagers
	// primeiras valem. Uma entrada interrompida por erro fica escrita além
	// do contador, como no original.
	QueryManager          [MaxQueryManagers]QueryManagerSettings
	NumberOfQueryManagers int32
}

// Env é o que ReadConfig precisa do sistema.
type Env struct {
	Getenv     func(key string) (string, bool)
	FileExists func(path string) bool
	Script     script.Env
}

// OSEnv usa o sistema operacional real, registrando erros em log.
func OSEnv(log *logging.Logger) Env {
	return Env{
		Getenv:     os.LookupEnv,
		FileExists: func(path string) bool { return fsutil.FileExists(path, log) },
		Script: script.Env{
			Open: func(path string) (io.ReadCloser, error) { return os.Open(path) },
			Log:  log.Error,
			Describe: func(err error) (int, string) {
				e := logging.Errno(err)
				return e, logging.Strerror(e)
			},
		},
	}
}

// resetDefaults aplica os valores iniciais de ReadConfig. Os campos que o
// original não reinicia (WorldName, os outros campos dos bancos, as
// entradas de QueryManager, GamePort…) ficam como estão.
func (c *Config) resetDefaults() {
	c.PrivateWorld = false
	c.AdminAddress, c.GameAddress, c.QueryManagerAddress = "0.0.0.0", "0.0.0.0", "0.0.0.0"
	c.SHMKey, c.AdminPort, c.GamePort, c.QueryManagerPort = 0, 0, 0, 0
	c.DebugLevel = 1
	c.WorldType = Normal
	c.BinPath, c.DataPath, c.LogPath, c.MapPath, c.MonsterPath = "", "", "", "", ""
	c.NPCPath, c.OrigMapPath, c.SavePath, c.UserPath = "", "", "", ""
	c.QueryManagerAdminPW, c.QueryManagerGamePW, c.QueryManagerWebPW = "", "", ""
	c.MaxPlayers, c.MaxNewbies, c.PremiumPlayerBuffer, c.PremiumNewbieBuffer = 0, 0, 0, 0
	c.NumberOfQueryManagers = 0
	c.Beat, c.RebootTime = 200, 540
	for _, db := range []*DatabaseSettings{&c.AdminDatabase, &c.VolatileDatabase, &c.WebDatabase, &c.ForumDatabase, &c.ManagerDatabase} {
		db.Database = ""
	}
}

// FileName é o caminho do .tibia: no diretório atual, ou em $HOME, ou em
// $home (que tem prioridade sobre $HOME).
func FileName(getenv func(string) (string, bool)) string {
	name := ".tibia"
	if home, ok := getenv("HOME"); ok {
		name = home + "/.tibia"
	}
	if home, ok := getenv("home"); ok {
		name = home + "/.tibia"
	}
	return name
}

// Read lê o .tibia para dentro de c. Em caso de erro, devolve o texto da
// exceção do original, e os campos lidos até ali continuam alterados, como
// os globais do original.
//
// origin: ReadConfig @0x08052d00 (config.c:88)
func (c *Config) Read(env Env) error {
	c.resetDefaults()
	r := script.NewReader(env.Script)
	defer r.Destroy() // o destrutor também roda quando uma exceção sai de ReadConfig
	return script.Catch(func() { c.parse(r, env) })
}

func (c *Config) parse(r *script.Reader, env Env) {
	name := FileName(env.Getenv)
	if !env.FileExists(name) {
		script.Throw("cannot find config-file")
	}
	r.Open(name)
	for {
		r.NextToken()
		if r.Token() == script.EndOfFile {
			break
		}
		if r.Token() != script.Identifier {
			r.Fail("Identifier expected")
		}
		ident := r.GetIdentifier()
		r.ReadSymbol('=')
		// QUIRK: chave desconhecida não consome o valor; o próximo token é
		// lido como se fosse a chave seguinte.
		switch ident {
		case "binpath":
			c.BinPath = r.ReadString()
		case "mappath":
			c.MapPath = r.ReadString()
		case "origmappath":
			c.OrigMapPath = r.ReadString()
		case "datapath":
			c.DataPath = r.ReadString()
		case "monsterpath":
			c.MonsterPath = r.ReadString()
		case "npcpath":
			c.NPCPath = r.ReadString()
		case "userpath":
			c.UserPath = r.ReadString()
		case "logpath":
			c.LogPath = r.ReadString()
		case "savepath":
			c.SavePath = r.ReadString()
		case "shm":
			c.SHMKey = r.ReadNumber()
		case "adminport":
			c.AdminPort = r.ReadNumber()
		case "adminaddress":
			c.AdminAddress = r.ReadString()
		case "querymanagerport":
			c.QueryManagerPort = r.ReadNumber()
		case "querymanageraddress":
			c.QueryManagerAddress = r.ReadString()
		case "querymanageradminpw": // sem disfarce, ao contrário das outras senhas
			c.QueryManagerAdminPW = r.ReadString()
		case "querymanagergamepw":
			c.QueryManagerGamePW = r.ReadString()
		case "querymanagerwebpw":
			c.QueryManagerWebPW = r.ReadString()
		case "debuglevel":
			c.DebugLevel = r.ReadNumber()
		case "state":
			c.PrivateWorld = r.ReadIdentifier() == "private"
		case "world":
			c.WorldName = r.ReadString()
		case "beat":
			c.Beat = r.ReadNumber()
		case "admindatabase":
			readDatabase(r, &c.AdminDatabase)
		case "volatiledatabase":
			readDatabase(r, &c.VolatileDatabase)
		case "webdatabase":
			readDatabase(r, &c.WebDatabase)
		case "forumdatabase":
			readDatabase(r, &c.ForumDatabase)
		case "managerdatabase":
			readDatabase(r, &c.ManagerDatabase)
		case "querymanager":
			c.readQueryManagers(r)
		}
	}
	r.Close()
}

// readDatabase lê (produto, "banco", "login", "senha", "host", "porta").
// A senha é gravada crua e só depois disfarçada: se o disfarce falhar, o
// campo fica com o valor cru, como no original.
func readDatabase(r *script.Reader, db *DatabaseSettings) {
	r.ReadSymbol('(')
	db.Product = r.ReadIdentifier()
	r.ReadSymbol(',')
	db.Database = r.ReadString()
	r.ReadSymbol(',')
	db.Login = r.ReadString()
	r.ReadSymbol(',')
	db.Password = r.ReadString()
	db.Password = mustDisguise(db.Password)
	r.ReadSymbol(',')
	db.Host = r.ReadString()
	r.ReadSymbol(',')
	db.Port = r.ReadString()
	r.ReadSymbol(')')
}

// readQueryManagers lê {("host",porta,"senha"), …}.
//
// QUIRK: qualquer caractere especial separa as entradas; só "}" termina.
// Entradas de várias chaves "querymanager" se acumulam.
func (c *Config) readQueryManagers(r *script.Reader) {
	r.ReadSymbol('{')
	for {
		if c.NumberOfQueryManagers > MaxQueryManagers-1 {
			r.Fail("Cannot handle more query managers")
		}
		qm := &c.QueryManager[c.NumberOfQueryManagers]
		r.ReadSymbol('(')
		qm.Host = r.ReadString()
		r.ReadSymbol(',')
		qm.Port = r.ReadNumber()
		r.ReadSymbol(',')
		qm.Password = r.ReadString()
		qm.Password = mustDisguise(qm.Password)
		r.ReadSymbol(')')
		c.NumberOfQueryManagers++
		if r.ReadSpecial() == '}' {
			return
		}
	}
}

func mustDisguise(password string) string {
	s, err := DisguisePassword(password, PasswordKey)
	if err != nil {
		script.Throw(err.Error())
	}
	return s
}
