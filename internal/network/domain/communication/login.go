package communication

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
)

// O login (communication.c, fatia 3): o pacote de entrada do cliente (o
// bloco RSA com a chave XTEA, o terminal, a conta, o nome e a senha), a
// fila de espera, o registro no QueryManager e o slot do personagem.

const (
	cmdLogin        = 0x0a
	cmdLoginGame    = 0x0b
	rsaBlock        = 128
	nameSize        = 30
	nameMax         = 29 // o nome é cortado no 30º byte
	numRights       = 12
	maxBuddies      = 100
	rightPremium    = 0 // o direito da conta premium (o bit 0 do byte 0)
	rightNoNewbie   = 70
	lateTolerance   = -60 // segundos de atraso aceitos na fila
	loginMinVersion = 3   // os tipos de terminal com versão mínima
)

// LoginData é o que o QueryManager devolve do login.
type LoginData struct {
	CharacterID        uint32
	Sex                int32
	Guild, Rank, Title string
	BuddyIDs           []uint32
	BuddyNames         []string
	Rights             [numRights]byte
	PremiumActivated   bool
}

// QueryManager é a conexão do pool com o QueryManager.
type QueryManager interface {
	Connected() bool // a conexão do pool existe
	// LoginGame é o loginGame: o código (0 ok; 1 a 15 os motivos; -1 o
	// erro) e os dados do personagem; no 0, name volta como o QueryManager
	// o escreve
	LoginGame(account uint32, name *string, password, ip string, privateWorld, gamemaster bool) (int32, LoginData)
	DecrementIsOnline(id uint32)
	Close() // o destrutor (devolve a conexão ao pool)
}

// Slot é o slot do personagem no pool (o TPlayerData*), visto pelo login.
type Slot interface {
	Locked() int32 // a thread que o usa
	CharacterID() uint32
	AccountID() uint32
	Profession() int32
	Rights() [numRights]byte
	NumBuddies() int32
	// Fill preenche o sexo, a conta, o nome, os direitos, a guilda, o
	// posto e o título
	Fill(sex int32, account uint32, name string, rights [numRights]byte, guild, rank, title string)
	SetBuddies(ids []uint32, names []string)
}

// LoginEnv é o lado de fora do login: o QueryManager, o pool dos
// personagens, o RSA e o estado do jogo.
type LoginEnv interface {
	IOEnv
	QueryManager() QueryManager // o construtor TQueryManagerPoolConnection
	AssignPlayerPoolSlot(id uint32, dontWait bool) Slot
	IncreasePlayerPoolSlotSticky(s Slot)
	DecreasePlayerPoolSlotSticky(s Slot)
	ReleasePlayerPoolSlot(s Slot)
	IsPlayerOnline(name string) bool
	GameStarting() bool
	GameEnding() bool
	// RSADecrypt decifra o bloco com a chave do servidor (com o RSAMutex)
	RSADecrypt(block []byte) error
}

// LoginConfig são os parâmetros do login.
//
// origin: PrivateWorld, TERMINALVERSION
type LoginConfig struct {
	PrivateWorld    bool
	TerminalVersion [loginMinVersion]int32 // a versão mínima de cada tipo
}

var loginFailures = map[int32]struct {
	print, log, msg string
	logIP           int // 0 sem log; 1 nome e IP; 2 IP e nome; 3 só o nome; 4 a conta e o nome
}{
	1:  {print: "Spieler existiert nicht.\n", msg: "Character doesn't exist.\nCreate a new character on the Tibia website\nat \"www.tibia.com\"."},
	2:  {print: "Spieler wurde gel\xf6scht.\n", msg: "Character doesn't exist.\nCreate a new character on the Tibia website."},
	3:  {print: "Spieler lebt nicht auf dieser Welt.\n", msg: "Character doesn't live on this world.\nPlease login on the right world."},
	4:  {print: "Spieler ist nicht eingeladen.\n", msg: "This world is private and you have not been invited to play on it."},
	6:  {log: "Falsches Pa\xdfwort f\xfcr Spieler %s; Login von %s.\n", logIP: 1, msg: "Accountnumber or password is not correct."},
	7:  {log: "Spieler %s blockiert; Login von %s.\n", logIP: 1, msg: "Account disabled for five minutes. Please wait."},
	8:  {log: "Account von Spieler %s wurde gel\xf6scht.\n", logIP: 3, msg: "Accountnumber or password is not correct."},
	9:  {log: "IP-Adresse %s f\xfcr Spieler %s blockiert.\n", logIP: 2, msg: "IP address blocked for 30 minutes. Please wait."},
	10: {print: "Account ist verbannt.\n", msg: "Your account is banished."},
	11: {print: "Character muss umbenannt werden.\n", msg: "Your character is banished because of his/her name."},
	12: {print: "IP-Adresse ist gesperrt.\n", msg: "Your IP address is banished."},
	13: {print: "Schon andere Charaktere desselben Accounts eingeloggt.\n", msg: "You may only login with one character\nof your account at the same time."},
	14: {print: "Login mit Gamemaster-Client auf Nicht-Gamemaster-Account.\n", msg: "You may only login with a Gamemaster account."},
	15: {log: "Falsche Accountnummer %lu f\xfcr %s.\n", logIP: 4, msg: "Login failed due to corrupt data."},
}

const msgInternal = "Internal error, closing connection."

func (cm *Comm) loginMessage(c *connection.Conn, typ int32, msg string, wait int32, env IOEnv, sock Socket) {
	cm.SendLoginMessage(c, typ, &msg, wait, env, sock)
}

// alive é o CheckConnection inline: o cliente continua e não mandou nada.
func alive(c *connection.Conn, env IOEnv, sock Socket) bool { return CheckConnection(c, env, sock) }

// PerformRegistration registra o personagem no QueryManager e pega o slot
// dele no pool. O cliente que caiu (ou que mandou mais dados) é largado em
// silêncio; o QueryManager recusa com a mensagem e o print ou o log de cada
// motivo; o slot do pool recebe os dados da conta (o slot de outra thread
// só se ainda não tem conta; os amigos só no slot desta thread sem amigos).
// name volta cortado em 29 bytes.
//
// origin: PerformRegistration @0x080dce70 (communication.c)
func (cm *Comm) PerformRegistration(c *connection.Conn, name *string, account uint32, password string, gamemaster bool, cfg *LoginConfig, env LoginEnv, sock Socket) Slot {
	qm := env.QueryManager()
	defer qm.Close()
	if !qm.Connected() {
		ioErrorf(env, "PerformRegistration: Kann Verbindung zum Query-Manager nicht herstellen.\n")
		cm.loginMessage(c, LoginMsgError, msgInternal, -1, env, sock)
		return nil
	}
	if !alive(c, env, sock) {
		return nil
	}
	env.Print(printWaitLevel, fmt.Sprintf("Spieler \"%s\" loggt ein.\n", *name))
	code, d := qm.LoginGame(account, name, password, c.GetIPAddress(env), cfg.PrivateWorld, gamemaster)
	if code == 0 {
		return cm.registered(c, name, account, d, qm, env, sock)
	}
	f, ok := loginFailures[code]
	if code == -1 {
		f.msg = msgInternal
	} else if !ok {
		ioErrorf(env, "PerformRegistration: Unbekannter R\xfcckgabewert vom QueryManager.\n")
		f.msg = msgInternal
	}
	switch f.logIP {
	case 1:
		env.Log(logGame, fmt.Sprintf(f.log, *name, c.GetIPAddress(env)))
	case 2:
		env.Log(logGame, fmt.Sprintf(f.log, c.GetIPAddress(env), *name))
	case 3:
		env.Log(logGame, fmt.Sprintf(f.log, *name))
	case 4:
		env.Log(logGame, fmt.Sprintf("Falsche Accountnummer %d f\xfcr %s.\n", account, *name))
	}
	if f.print != "" {
		env.Print(printWaitLevel, f.print)
	}
	cm.loginMessage(c, LoginMsgError, f.msg, -1, env, sock)
	return nil
}

func (cm *Comm) registered(c *connection.Conn, name *string, account uint32, d LoginData, qm QueryManager, env LoginEnv, sock Socket) Slot {
	if !alive(c, env, sock) {
		qm.DecrementIsOnline(d.CharacterID)
		return nil
	}
	if account == 0 {
		ioErrorf(env, "PerformRegistration: Spieler %s wurde noch keinem Account zugewiesen.\n", *name)
		cm.loginMessage(c, LoginMsgError, "Character is not assigned to an account.\nPerform this on the Tibia website\nat \"www.tibia.com\".", -1, env, sock)
		return nil
	}
	if len(*name) > nameMax {
		*name = (*name)[:nameMax]
	}
	if d.PremiumActivated {
		cm.loginMessage(c, LoginMsgInfo, "Your Premium Account is now activated.\nHave a lot of fun in Tibia.", -1, env, sock)
	}
	ip := c.GetIPAddress(env)
	env.Log(logGame, fmt.Sprintf("Spieler %s loggt ein an Socket %d von %s.\n", *name, c.GetSocket(env), ip))
	s := env.AssignPlayerPoolSlot(d.CharacterID, true)
	if s == nil {
		ioErrorf(env, "PerformRegistration: Kann keinen Slot f\xfcr Spielerdaten zuweisen.\n")
		qm.DecrementIsOnline(d.CharacterID)
		cm.loginMessage(c, LoginMsgError, "There are too many players online.\nPlease try again later.", -1, env, sock)
		return nil
	}
	mine := s.Locked() == env.GetPID()
	if mine || s.AccountID() == 0 {
		s.Fill(d.Sex, account, *name, d.Rights, d.Guild, d.Rank, d.Title)
	}
	if mine && s.NumBuddies() == 0 {
		s.SetBuddies(d.BuddyIDs, d.BuddyNames)
	}
	return s
}

// HandleLogin é o pacote do login (o comando 0x0a): o bloco RSA (a chave
// XTEA, o terminal, se é o cliente de gamemaster, a conta, o nome e a
// senha), as recusas (sem nome, o terminal velho, o jogo parado, começando
// ou terminando), a fila de espera (quem está nela entra na vez dele; quem
// não está e não cabe entra nela) e o registro. O que entra vira o pacote
// 0x0b do jogo (o terminal e o personagem) no InData, a conexão vai ao
// login e a thread do jogo é avisada.
//
// origin: HandleLogin @0x080dd5b0 (communication.c)
func (cm *Comm) HandleLogin(c *connection.Conn, cfg *LoginConfig, env LoginEnv, sock Socket) bool {
	rb := stream.NewReadBuffer(c.InData[:])
	cmd, _ := rb.ReadByte() // o InData inteiro: não falta
	if cmd != cmdLogin {
		env.Print(printWaitLevel, fmt.Sprintf("Ung\xfcltiges Init-Kommando %d.\n", cmd))
		return false
	}
	var block [rsaBlock]byte
	_ = rb.ReadBytes(block[:])
	if err := env.RSADecrypt(block[:]); err != nil {
		ioErrorf(env, "HandleLogin: Fehler beim Entschl\xfcsseln (%s).\n", err)
		cm.loginMessage(c, LoginMsgError, "Login failed due to corrupt data.", -1, env, sock)
		return false
	}
	l, err := readLogin(c, block[:])
	if err != nil {
		env.Print(printWaitLevel, fmt.Sprintf("Fehler beim Auslesen der Login-Daten (%s).\n", err))
		cm.loginMessage(c, LoginMsgError, "Login failed due to corrupt data.", -1, env, sock)
		return false
	}
	refuse := func(msg string) bool {
		cm.loginMessage(c, LoginMsgError, msg, -1, env, sock)
		return false
	}
	switch {
	case l.name == "":
		return refuse("You must enter a character name.")
	case l.termType > 2 || l.termVersion < cfg.TerminalVersion[l.termType]:
		return refuse("Your terminal version is too old.\nPlease get a new version at\nhttp://www.tibia.com.")
	case !env.GameRunning():
		return refuse("The server is not online.\nPlease try again later.")
	case env.GameStarting():
		return refuse("The game is just starting.\nPlease try again later.")
	case env.GameEnding():
		return refuse("The game is just going down.\nPlease try again later.")
	}
	var s Slot
	for {
		next, free, newbie, queued := cm.GetWaitinglistEntry(l.name)
		if !queued {
			env.Print(printWaitLevel, "Spieler nicht auf Warteliste.\n")
			if s = cm.PerformRegistration(c, &l.name, l.account, l.password, l.gamemaster, cfg, env, sock); s == nil {
				return false
			}
			mine := s.Locked() == env.GetPID()
			r := s.Rights()
			free = r[rightPremium/8]&(1<<(rightPremium%8)) == 0
			newbie = s.Profession() == 0 && r[rightNoNewbie/8]&(1<<(rightNoNewbie%8)) == 0
			if free && (cm.MaxPlayers == cm.PremiumPlayerBuffer || newbie && cm.MaxNewbies == cm.PremiumNewbieBuffer) {
				cm.loginMessage(c, LoginMsgError, "Only players with premium accounts\nare allowed to enter this world.", -1, env, sock)
				cm.dropSlot(s, mine, env)
				return false
			}
			if !env.IsPlayerOnline(l.name) {
				if wait := cm.CheckWaitingTime(l.name, free, newbie, env, cm.waitSender(c, env, sock)); wait > 0 {
					cm.InsertWaitinglistEntry(l.name, env.Round()+uint32(wait), free, newbie, env)
					cm.dropSlot(s, mine, env)
					return false
				}
			}
			break
		}
		env.Print(printWaitLevel, "Spieler auf Warteliste.\n")
		early := int32(next - env.Round())
		if early > 0 {
			env.Log(logQueue, fmt.Sprintf("%s meldet sich %d Sekunden zu fr\xfch an.\n", l.name, early))
			cm.loginMessage(c, LoginMsgWait, "It's not your turn yet.", early, env, sock)
			return false
		}
		if early < lateTolerance {
			env.Log(logQueue, fmt.Sprintf("%s meldet sich %d Sekunden zu sp\xe4t an.\n", l.name, -early))
			cm.DeleteWaitinglistEntry(l.name)
			continue
		}
		if wait := cm.CheckWaitingTime(l.name, free, newbie, env, cm.waitSender(c, env, sock)); wait > 0 {
			cm.InsertWaitinglistEntry(l.name, env.Round()+uint32(wait), free, newbie, env)
			return false
		}
		cm.DeleteWaitinglistEntry(l.name)
		if s = cm.PerformRegistration(c, &l.name, l.account, l.password, l.gamemaster, cfg, env, sock); s == nil {
			return false
		}
		break
	}
	if s.Locked() == env.GetPID() {
		env.IncreasePlayerPoolSlotSticky(s)
		env.ReleasePlayerPoolSlot(s)
	}
	p := c.InData[:0]
	p = append(p, cmdLoginGame, byte(l.termType), byte(l.termType>>8), byte(l.termVersion), byte(l.termVersion>>8))
	id := s.CharacterID()
	p = append(p, byte(id), byte(id>>8), byte(id>>16), byte(id>>24))
	c.Read, c.Commit, c.Write = 0, 0, 0
	c.InDataSize = int32(len(p))
	c.Login(env)
	return cm.CallGameThread(c, env, sock)
}

// waitSender é o SendLoginMessage da espera (CheckWaitingTime).
func (cm *Comm) waitSender(c *connection.Conn, env IOEnv, sock Socket) func(string, int32) {
	return func(text string, wait int32) { cm.loginMessage(c, LoginMsgWait, text, wait, env, sock) }
}

// dropSlot devolve o personagem que não entrou: o QueryManager o tira do
// jogo e o slot é solto (o de outra thread perde um sticky).
func (cm *Comm) dropSlot(s Slot, mine bool, env LoginEnv) {
	qm := env.QueryManager()
	if qm.Connected() {
		qm.DecrementIsOnline(s.CharacterID())
	} else {
		ioErrorf(env, "HandleLogin: Kann Verbindung zum Query-Manager nicht herstellen.\n")
	}
	if mine {
		env.ReleasePlayerPoolSlot(s)
	} else {
		env.DecreasePlayerPoolSlotSticky(s)
	}
	qm.Close()
}

type loginData struct {
	termType, termVersion int32
	gamemaster            bool
	account               uint32
	name, password        string
}

// readLogin lê o bloco decifrado: um byte, a chave XTEA(16), o tipo(2) e a
// versão(2) do terminal, o gamemaster(1), a conta(4) (os campos fixos
// sempre cabem nos 128 bytes), o nome e a senha (até 29 bytes cada; o
// tamanho que passa do bloco é o erro).
func readLogin(c *connection.Conn, block []byte) (l loginData, err error) {
	copy(c.Key[:], block[1:17])
	l.termType = int32(block[17]) | int32(block[18])<<8
	l.termVersion = int32(block[19]) | int32(block[20])<<8
	l.gamemaster = block[21] != 0
	l.account = uint32(block[22]) | uint32(block[23])<<8 | uint32(block[24])<<16 | uint32(block[25])<<24
	rb := stream.NewReadBuffer(block)
	_ = rb.Skip(26)
	if l.name, err = stream.ReadString(rb, nameSize); err != nil {
		return
	}
	l.password, err = stream.ReadString(rb, nameSize)
	return
}
