package querymanager

// As consultas do login (query.c, fatia 2): a senha da conta, o login do
// admin, a configuração do mundo, a entrada e a saída do personagem.

const (
	cmdCheckPassword = 10
	cmdLoginAdmin    = 12
	cmdLoginGame     = 20
	cmdLogoutGame    = 21
	cmdWorldConfig   = 53
	queryTimeout     = 30
	gameTimeout      = 120
	nameLen          = 30
	maxBuddies       = 100
	numRights        = 12
	rightIgnored     = -2 // o direito que o jogo não usa
	rightUnknown     = -1
	resultRefused    = 1 // a consulta recusada: o motivo vem no byte seguinte
)

// rightNames são os direitos que o QueryManager manda, com o bit de cada um
// no jogo (os do site e das ferramentas são ignorados).
//
// origin: a cadeia de comparações de TQueryManagerConnection::loginGame
var rightNames = map[string]int{
	"PREMIUM_ACCOUNT": 0, "NOTATION": 1, "NAMELOCK": 2, "STATEMENT_REPORT": 3, "BANISHMENT": 4,
	"FINAL_WARNING": 5, "IP_BANISHMENT": 6, "KICK": 7, "HOME_TELEPORT": 8,
	"GAMEMASTER_BROADCAST": 9, "ANONYMOUS_BROADCAST": 10, "NO_BANISHMENT": 11,
	"LOG_COMMUNICATION": 13, "READ_GAMEMASTER_CHANNEL": 14, "READ_TUTOR_CHANNEL": 15,
	"HIGHLIGHT_HELP_CHANNEL": 16, "SEND_BUGREPORTS": 17,
	"NAME_INSULTING": 18, "NAME_SENTENCE": 19, "NAME_NONSENSICAL_LETTERS": 20, "NAME_BADLY_FORMATTED": 21,
	"NAME_NO_PERSON": 22, "NAME_CELEBRITY": 23, "NAME_COUNTRY": 24, "NAME_FAKE_IDENTITY": 25,
	"NAME_FAKE_POSITION": 26, "STATEMENT_INSULTING": 27, "STATEMENT_SPAMMING": 28,
	"STATEMENT_ADVERT_OFFTOPIC": 29, "STATEMENT_ADVERT_MONEY": 30, "STATEMENT_NON_ENGLISH": 31,
	"STATEMENT_CHANNEL_OFFTOPIC": 32, "STATEMENT_VIOLATION_INCITING": 33, "CHEATING_BUG_ABUSE": 34,
	"CHEATING_GAME_WEAKNESS": 35, "CHEATING_MACRO_USE": 36, "CHEATING_MODIFIED_CLIENT": 37,
	"CHEATING_HACKING": 38, "CHEATING_MULTI_CLIENT": 39, "CHEATING_ACCOUNT_TRADING": 40,
	"CHEATING_ACCOUNT_SHARING": 41, "GAMEMASTER_THREATENING": 42, "GAMEMASTER_PRETENDING": 43,
	"GAMEMASTER_INFLUENCE": 44, "GAMEMASTER_FALSE_REPORTS": 45, "KILLING_EXCESSIVE_UNJUSTIFIED": 46,
	"DESTRUCTIVE_BEHAVIOUR": 47, "SPOILING_AUCTION": 48, "INVALID_PAYMENT": 49,
	"TELEPORT_TO_CHARACTER": 50, "TELEPORT_TO_MARK": 51, "TELEPORT_VERTICAL": 52,
	"TELEPORT_TO_COORDINATE": 53, "LEVITATE": 54, "SPECIAL_MOVEUSE": 55, "MODIFY_GOSTRENGTH": 56,
	"SHOW_COORDINATE": 57, "RETRIEVE": 58, "ENTER_HOUSES": 59, "OPEN_NAMEDDOORS": 60,
	"INVULNERABLE": 61, "UNLIMITED_MANA": 62, "KEEP_INVENTORY": 63, "ALL_SPELLS": 64,
	"UNLIMITED_CAPACITY": 65, "ZERO_CAPACITY": 66, "ATTACK_EVERYWHERE": 67, "NO_ATTACK": 68,
	"NO_RUNES": 69, "NO_LOGOUT_BLOCK": 70, "GAMEMASTER_OUTFIT": 71, "ILLUMINATE": 72,
	"CHANGE_PROFESSION": 73, "IGNORED_BY_MONSTERS": 74, "SHOW_KEYHOLE_NUMBERS": 75,
	"CREATE_OBJECTS": 76, "CREATE_MONEY": 77, "CREATE_MONSTERS": 78, "CHANGE_SKILLS": 79,
	"CLEANUP_FIELDS": 80, "NO_STATISTICS": 81,
	// os do site e das ferramentas
	"CLEAR_CHARACTER_INFO": rightIgnored, "CLEAR_GUILDS": rightIgnored, "DELETE_GUILDS": rightIgnored,
	"BOARD_REPORT": rightIgnored, "BOARD_MODERATION": rightIgnored, "BOARD_ANONYMOUS_EDIT": rightIgnored,
	"BOARD_PRECONFIRMED": rightIgnored, "KEEP_ACCOUNT": rightIgnored, "INVITED": rightIgnored,
	"ALLOW_MULTICLIENT": rightIgnored, "CIPWATCH_ADMIN": rightIgnored, "CIPWATCH_USER": rightIgnored,
	"CREATECHAR_GAMEMASTER": rightIgnored, "CREATECHAR_GOD": rightIgnored, "CREATECHAR_TEST": rightIgnored,
	"VIEW_ACCOUNT": rightIgnored, "VIEW_GAMEMASTER_RECORD": rightIgnored, "VIEW_CRIMINAL_RECORD": rightIgnored,
	"VIEW_LOG_FILES": rightIgnored, "MODIFY_BANISHMENT": rightIgnored, "APPOINT_CIP": rightIgnored,
	"APPOINT_SGM": rightIgnored, "APPOINT_JGM": rightIgnored, "APPOINT_SENATOR": rightIgnored,
	"SET_ACCOUNT_RIGHTS": rightIgnored, "SET_CHARACTER_RIGHTS": rightIgnored,
	"SET_ACCOUNTGROUP_RIGHTS": rightIgnored, "SET_CHARACTERGROUP_RIGHTS": rightIgnored,
	"KEEP_CHARACTER": rightIgnored, "EXTRA_CHARACTER": rightIgnored,
}

// refused é o motivo da recusa (resultado 1) entre lo e hi; fora disso, o
// erro e -1.
func (q *Connection) refused(fn string, lo, hi int32) int32 {
	code := int32(q.GetByte())
	if code < lo || code > hi {
		q.errorf("TQueryManagerConnection::%s: Ung\xfcltiger Fehlercode %d.\n", fn, code)
		return -1
	}
	return code
}

// CheckAccountPassword confere a senha da conta: 0 certa, 1 a 4 os motivos
// da recusa, -1 a falha.
//
// origin: TQueryManagerConnection::checkAccountPassword @0x080e1440 (query.c)
func (q *Connection) CheckAccountPassword(account uint32, password, ip string) int32 {
	q.PrepareQuery(cmdCheckPassword)
	q.SendQuad(account)
	q.SendString(password)
	q.SendString(ip)
	switch q.ExecuteQuery(queryTimeout, true) {
	case ResultOK:
		return 0
	case resultRefused:
		return q.refused("checkAccountPassword", 1, 4)
	}
	return -1
}

// AdminWorld é um mundo da resposta do login do admin.
type AdminWorld struct {
	Name, Host string
	IP         [4]byte
	Port       uint16
}

// LoginAdmin é o login do admin: os mundos (o nome, o host, o IP e a
// porta) e um número no fim; 1 a recusa; -1 a falha. worlds recebe até
// len(worlds) mundos (o original escreve além, se vierem mais).
//
// origin: TQueryManagerConnection::loginAdmin @0x080e1610 (query.c)
func (q *Connection) LoginAdmin(account uint32, flag bool, n *int32, worlds []AdminWorld, last *uint16) int32 {
	q.PrepareQuery(cmdLoginAdmin)
	q.SendQuad(account)
	b := byte(0)
	if flag {
		b = 1
	}
	q.SendByte(b)
	switch q.ExecuteQuery(queryTimeout, true) {
	case ResultOK:
		*n = int32(q.GetByte())
		for i := int32(0); i < *n; i++ {
			w := &worlds[i]
			w.Name = q.GetString(nameLen)
			w.Host = q.GetString(nameLen)
			q.GetBytes(w.IP[:])
			w.Port = q.GetWord()
		}
		*last = q.GetWord()
		return 0
	case resultRefused:
		return q.refused("loginAdmin", 1, 1)
	}
	return -1
}

// WorldConfig é a configuração do mundo.
type WorldConfig struct {
	Type, RebootTime int32 // RebootTime em minutos (o byte vezes 60)
	Address          [4]int32
	Port, MaxPlayers int32
	PremiumBuffer    int32
	MaxNewbies       int32
	PremiumNewbies   int32
}

// LoadWorldConfig lê a configuração do mundo: o tipo, a hora do reinício,
// o IP, a porta e os limites; -1 a falha.
//
// origin: TQueryManagerConnection::loadWorldConfig @0x080e1950 (query.c)
func (q *Connection) LoadWorldConfig(c *WorldConfig) int32 {
	q.PrepareQuery(cmdWorldConfig)
	if q.ExecuteQuery(queryTimeout, true) != ResultOK {
		return -1
	}
	c.Type = int32(q.GetByte())
	c.RebootTime = int32(q.GetByte()) * 60
	for i := range c.Address {
		c.Address[i] = int32(q.GetByte())
	}
	c.Port = int32(q.GetWord())
	c.MaxPlayers = int32(q.GetWord())
	c.PremiumBuffer = int32(q.GetWord())
	c.MaxNewbies = int32(q.GetWord())
	c.PremiumNewbies = int32(q.GetWord())
	return 0
}

// GameLogin é a resposta do login do personagem.
type GameLogin struct {
	CharacterID        uint32
	Sex                int32
	Guild, Rank, Title string
	NumBuddies         int32
	BuddyIDs           [maxBuddies]uint32
	BuddyNames         [maxBuddies]string
	Rights             [numRights]byte // não é zerado: os direitos lidos são somados
	PremiumActivated   bool
}

// LoginGame é a entrada do personagem: a conta, o nome, a senha, o IP, se
// o mundo é privado e se é o cliente de gamemaster. 0: o personagem (o
// nome volta como o QueryManager o escreve), o sexo, a guilda, o posto, o
// título, os amigos (até 100; os outros são lidos e descartados), os
// direitos e se a conta premium acabou de ser ativada; 1 a 15 os motivos
// da recusa; -1 a falha.
//
// origin: TQueryManagerConnection::loginGame @0x080e1c10 (query.c)
func (q *Connection) LoginGame(account uint32, name *string, password, ip string, private, zero, gamemaster bool, out *GameLogin) int32 {
	q.PrepareQuery(cmdLoginGame)
	q.SendQuad(account)
	q.SendString(*name)
	q.SendString(password)
	q.SendString(ip)
	for _, f := range []bool{private, zero, gamemaster} {
		b := byte(0)
		if f {
			b = 1
		}
		q.SendByte(b)
	}
	switch q.ExecuteQuery(gameTimeout, true) {
	case ResultOK:
	case resultRefused:
		return q.refused("loginGame", 1, 15)
	default:
		return -1
	}
	out.CharacterID = q.GetQuad()
	*name = q.GetString(nameLen)
	out.Sex = int32(q.GetByte())
	out.Guild = q.GetString(nameLen)
	out.Rank = q.GetString(nameLen)
	out.Title = q.GetString(nameLen)
	out.NumBuddies = int32(q.GetByte())
	if out.NumBuddies > maxBuddies {
		q.errorf("TQueryManagerConnection::loginGame: zu viele Buddys (%d) f\xfcr %s.\n", out.NumBuddies, *name)
	}
	for i := int32(0); i < min(out.NumBuddies, maxBuddies); i++ {
		out.BuddyIDs[i] = q.GetQuad()
		out.BuddyNames[i] = q.GetString(nameLen)
	}
	for i := int32(maxBuddies); i < out.NumBuddies; i++ {
		q.GetQuad()
		q.GetString(nameLen)
	}
	n := int32(q.GetByte())
	for i := int32(0); i < n; i++ {
		right := q.GetString(nameLen)
		bit, ok := rightNames[right]
		switch {
		case !ok:
			q.errorf("TQueryManagerConnection::loginGame: Unbekanntes Recht %s.\n", right)
		case bit != rightIgnored:
			out.Rights[bit/8] |= 1 << (bit % 8)
		}
	}
	out.PremiumActivated = q.GetByte() != 0
	return 0
}

// LogoutGame é a saída do personagem: o nível, a vocação, a cidade, a hora
// do login e os pontos de tutor; 0 ok, -1 a falha.
//
// origin: TQueryManagerConnection::logoutGame @0x080e3010 (query.c)
func (q *Connection) LogoutGame(id uint32, level int32, profession, residence string, lastLogin int32, tutorPoints int32) int32 {
	q.PrepareQuery(cmdLogoutGame)
	q.SendQuad(id)
	q.SendWord(uint16(level))
	q.SendString(profession)
	q.SendString(residence)
	q.SendQuad(uint32(lastLogin))
	q.SendWord(uint16(tutorPoints))
	if q.ExecuteQuery(gameTimeout, true) != ResultOK {
		return -1
	}
	return 0
}
