package filestore

// As ordens para a thread de escrita (writer.c, fatia 2): cada uma monta
// os dados e os põe na fila (InsertOrder inline: sem a thread, os dados se
// perdem; a fila cheia é o erro e a ordem entra).

// Os tipos das ordens.
const (
	OrderTerminate       = 0
	OrderLogout          = 1
	OrderPlayerlist      = 2
	OrderKillStatistics  = 3
	OrderPunishment      = 4
	OrderCharacterDeath  = 5
	OrderAddBuddy        = 6
	OrderRemoveBuddy     = 7
	OrderDecrementOnline = 8
	OrderSavePlayerData  = 9
	nameLen              = 30
	ipLen                = 16
	commentLen           = 200
)

// Creature é o que as ordens leem da criatura (o TCreature/TPlayer):
// o nível e a vocação vêm de TSkill::Get e de GetActiveProfession.
type Creature struct {
	ID                     uint32 // +0x208
	Name                   string // +0x214
	StartX, StartY, StartZ int32  // +0x264
	Type                   int32  // +0x28c (0: jogador)
	Account                uint32 // +0x31c
	HasPlayerData          bool   // +0x3ac != NULL
	LastLogin              int32  // PlayerData +0x24
	TutorPoints            int32  // +0x3cc
	Level, Profession      int32
}

// LogoutData é a ordem da saída do personagem.
type LogoutData struct {
	CharacterID                  uint32
	Level, Profession, LastLogin int32
	TutorPoints                  int32
	Residence                    string
}

// residences são as cidades pela coordenada x do templo.
var residences = map[int32]string{
	32097: "Rookgaard", 32360: "Carlin", 32369: "Thais", 32595: "Port Hope", 32649: "Kazordoon",
	32732: "Ab'Dendriel", 32957: "Venore", 33194: "Ankrahmun", 33213: "Darashia", 33217: "Edron",
}

// TerminateWriterOrder pede o fim da thread de escrita.
//
// origin: TerminateWriterOrder @0x080696b0 (writer.c)
func (q *Queues) TerminateWriterOrder() { q.InsertOrder(OrderTerminate, nil) }

// LogoutOrder manda a saída do personagem: o nível, a vocação, a hora do
// login, os pontos de tutor e a cidade (pela coordenada x do templo;
// desconhecida: o erro e "Unknown").
//
// origin: LogoutOrder @0x08069740 (writer.c)
func (q *Queues) LogoutOrder(p *Creature) {
	if p == nil {
		q.errorf("LogoutOrder: \xdcbergebener Spieler existiert nicht.\n")
		return
	}
	d := &LogoutData{CharacterID: p.ID, Level: p.Level, Profession: p.Profession & 0xff}
	if p.HasPlayerData {
		d.LastLogin = p.LastLogin
	} else {
		q.errorf("LogoutOrder: PlayerData ist NULL.\n")
	}
	d.TutorPoints = p.TutorPoints
	if r, ok := residences[p.StartX]; ok {
		d.Residence = r
	} else {
		q.errorf("LogoutOrder: Unbekannte Startkoordinate [%d,%d,%d] bei Spieler %s.\n", p.StartX, p.StartY, p.StartZ, p.Name)
		d.Residence = "Unknown"
	}
	q.InsertOrder(OrderLogout, d)
}

// ListData é a lista dos jogadores online ou a das mortes: quantos e os
// três vetores (os nomes, os níveis ou as mortes, as vocações ou os
// jogadores mortos), que a ordem guarda sem copiar.
type ListData struct {
	N      int32
	Names  []string
	First  []int32
	Second []int32
}

// PlayerlistOrder manda a lista dos jogadores online.
//
// origin: PlayerlistOrder @0x08069a00 (writer.c)
func (q *Queues) PlayerlistOrder(n int32, names []string, levels, professions []int32) {
	switch {
	case names == nil:
		q.errorf("PlayerlistOrder: PlayerNames ist NULL.\n")
	case levels == nil:
		q.errorf("PlayerlistOrder: PlayerLevels ist NULL.\n")
	case professions == nil:
		q.errorf("PlayerlistOrder: PlayerProfessions ist NULL.\n")
	default:
		q.InsertOrder(OrderPlayerlist, &ListData{n, names, levels, professions})
	}
}

// KillStatisticsOrder manda as estatísticas das mortes.
//
// origin: KillStatisticsOrder @0x08069b20 (writer.c)
func (q *Queues) KillStatisticsOrder(n int32, races []string, killed, killers []int32) {
	switch {
	case races == nil:
		q.errorf("KillStatisticsOrder: RaceNames ist NULL.\n")
	case killed == nil:
		q.errorf("KillStatisticsOrder: KilledPlayers ist NULL.\n")
	case killers == nil:
		q.errorf("KillStatisticsOrder: KilledCreatures ist NULL.\n")
	default:
		q.InsertOrder(OrderKillStatistics, &ListData{n, races, killed, killers})
	}
}

// PunishmentData é a ordem da punição.
type PunishmentData struct {
	GamemasterID     uint32
	Gamemaster, Name string // char[30]
	IP               string // char[16]
	Reason, Action   int32
	Comment          string // char[200]
	Number           int32
	Statements       any // o vetor das falas denunciadas (o ponteiro)
	StatementID      uint32
	IPBanishment     bool
}

func cut(s string, n int) string { return s[:min(len(s), n-1)] }

// PunishmentOrder manda a punição: quem pune (sem: "automatic"), o nome,
// o IP, o motivo, a ação, o comentário, o número, as falas, a fala
// denunciada e se bane o IP.
//
// origin: PunishmentOrder @0x08069c40 (writer.c)
func (q *Queues) PunishmentOrder(gm *Creature, name, ip *string, reason, action int32, comment *string,
	number int32, statements any, statementID uint32, ipBanishment bool) {
	if name == nil {
		q.errorf("PunishmentOrder: Name ist NULL.\n")
		return
	}
	if comment == nil {
		q.errorf("PunishmentOrder: Comment ist NULL.\n")
		return
	}
	d := &PunishmentData{Gamemaster: "automatic", Name: cut(*name, nameLen), Reason: reason, Action: action,
		Comment: cut(*comment, commentLen), Number: number, Statements: statements, StatementID: statementID, IPBanishment: ipBanishment}
	if gm != nil {
		d.GamemasterID, d.Gamemaster = gm.ID, cut(gm.Name, nameLen)
	}
	if ip != nil {
		d.IP = cut(*ip, ipLen)
	}
	q.InsertOrder(OrderPunishment, d)
}

// CharacterDeathData é a ordem da morte.
type CharacterDeathData struct {
	CharacterID uint32
	Level       int32
	Offender    uint32
	Remark      string // char[30]
	Unjustified bool
	Time        int32
}

// CharacterDeathOrder manda a morte: o nível, o assassino, a observação, se
// foi injusta e a hora.
//
// origin: CharacterDeathOrder @0x08069df0 (writer.c)
func (q *Queues) CharacterDeathOrder(cr *Creature, level int32, offender uint32, remark *string, unjustified bool, now int32) {
	if cr == nil {
		q.errorf("CharacterDeathOrder: cr ist NULL.\n")
		return
	}
	if remark == nil {
		q.errorf("CharacterDeathOrder: Remark ist NULL.\n")
		return
	}
	q.InsertOrder(OrderCharacterDeath, &CharacterDeathData{cr.ID, level, offender, cut(*remark, nameLen), unjustified, now})
}

// BuddyData é a ordem de um amigo: a conta e o amigo.
type BuddyData struct {
	Account, Buddy uint32
}

func (q *Queues) buddyOrder(fn string, typ int32, cr *Creature, buddy uint32) {
	if cr == nil {
		q.errorf("%s: cr ist NULL.\n", fn)
		return
	}
	if cr.Type != 0 {
		q.errorf("%s: Kreatur ist kein Spieler.\n", fn)
		return
	}
	q.InsertOrder(typ, &BuddyData{cr.Account, buddy})
}

// AddBuddyOrder põe o amigo na conta do jogador.
//
// origin: AddBuddyOrder @0x08069f20 (writer.c)
func (q *Queues) AddBuddyOrder(cr *Creature, buddy uint32) {
	q.buddyOrder("AddBuddyOrder", OrderAddBuddy, cr, buddy)
}

// RemoveBuddyOrder tira o amigo da conta do jogador.
//
// origin: RemoveBuddyOrder @0x0806a030 (writer.c)
func (q *Queues) RemoveBuddyOrder(cr *Creature, buddy uint32) {
	q.buddyOrder("RemoveBuddyOrder", OrderRemoveBuddy, cr, buddy)
}

// DecrementIsOnlineOrder tira o personagem da contagem de quem está online.
//
// origin: DecrementIsOnlineOrder @0x0806a140 (writer.c)
func (q *Queues) DecrementIsOnlineOrder(id uint32) { q.InsertOrder(OrderDecrementOnline, id) }

// SavePlayerDataOrder pede a gravação dos personagens.
//
// origin: SavePlayerDataOrder @0x0806a1e0 (writer.c)
func (q *Queues) SavePlayerDataOrder() { q.InsertOrder(OrderSavePlayerData, nil) }
