package filestore

import "fmt"

// O processamento das ordens pela thread de escrita (writer.c, fatia 3):
// cada ordem vira a consulta ao QueryManager, e as punições devolvem ao
// jogo as mensagens ao gamemaster e as saídas forçadas.

const (
	logBanish      = "banish"
	printTutor     = 3
	recordReplyLen = 100
	// as ações da punição
	actionNotation  = 0
	actionStatement = 6
	msgNoSuchPlayer = "A player with this name does not exist. Perhaps he/she has been renamed?"
	msgNoGamemaster = "You may not report a god or gamemaster."
)

// QueryManager são as consultas da thread de escrita (a conexão dela).
type QueryManager interface {
	LogoutGame(id uint32, level int32, profession, residence string, lastLogin, tutorPoints int32) int32
	CreatePlayerlist(n int32, names []string, levels []int32, professions []string, record *bool) int32
	LogKilledCreatures(n int32, names []string, killed, killers []int32) int32
	SetNotation(gm uint32, name, ip, reason, comment string, number *uint32) int32
	SetNamelock(gm uint32, name, ip, reason, comment string) int32
	BanishAccount(gm uint32, name, ip, reason, comment string, final *bool, days *int32, number *uint32) int32
	ReportStatement(gm uint32, name, reason, comment string, number, statementID uint32, n int32,
		ids, times, characters []uint32, channels []string, texts []string) int32
	BanishIPAddress(gm uint32, name, ip, reason, comment string) int32
	LogCharacterDeath(id uint32, level int32, offender uint32, remark string, unjustified bool, time int32) int32
	AddBuddy(account, buddy uint32) int32
	RemoveBuddy(account, buddy uint32) int32
	DecrementIsOnline(id uint32) int32
}

// ProcessEnv é o lado de fora do processamento.
type ProcessEnv interface {
	QueryManager() QueryManager
	BanishmentReason(reason int32) string // GetBanishmentReason
	ProfessionName(prof int32) string     // GetProfessionName(…, sem artigo, maiúscula)
	Log(file, text string)
	Print(level int32, text string)
	SavePlayerPoolSlots()
}

// Statement é uma fala denunciada (TReportedStatement): o número, a hora,
// o personagem, o modo, o canal e o texto.
type Statement struct {
	ID, Time, Character uint32
	Mode, Channel       int32
	Text                string
}

// ProcessLogoutOrder manda a saída ao QueryManager (os pontos de tutor vão
// ao print).
//
// origin: ProcessLogoutOrder @0x0806a270 (writer.c)
func (q *Queues) ProcessLogoutOrder(d *LogoutData, env ProcessEnv) {
	if d == nil {
		q.errorf("ProcessLogoutOrder: Keine Daten \xfcbergeben.\n")
		return
	}
	prof := env.ProfessionName(d.Profession)
	if d.TutorPoints > 0 {
		env.Print(printTutor, fmt.Sprintf("%d Tutor-Punkte f\xfcr Spieler %d.\n", d.TutorPoints, d.CharacterID))
	}
	if env.QueryManager().LogoutGame(d.CharacterID, d.Level, prof, d.Residence, d.LastLogin, d.TutorPoints) != 0 {
		q.errorf("ProcessLogoutOrder: Logout f\xfcr Spieler %d fehlgeschlagen.\n", int32(d.CharacterID))
	}
}

// ProcessPlayerlistOrder manda a lista dos jogadores online; o recorde
// novo vira a mensagem a todos.
//
// origin: ProcessPlayerlistOrder @0x0806a340 (writer.c)
func (q *Queues) ProcessPlayerlistOrder(d *ListData, env ProcessEnv) {
	if d == nil {
		q.errorf("ProcessPlayerlistOrder: Keine Daten \xfcbergeben.\n")
		return
	}
	var record bool
	if d.N <= 0 {
		if env.QueryManager().CreatePlayerlist(d.N, nil, nil, nil, &record) != 0 {
			q.errorf("ProcessPlayerlistOrder: Anfrage fehlgeschlagen (1).\n")
			return
		}
	} else {
		profs := make([]string, d.N)
		for i := range profs {
			profs[i] = env.ProfessionName(d.Second[i])
		}
		if env.QueryManager().CreatePlayerlist(d.N, d.Names[:d.N], d.First[:d.N], profs, &record) != 0 {
			q.errorf("ProcessPlayerlistOrder: Anfrage fehlgeschlagen (2).\n")
			return
		}
	}
	if record {
		text := fmt.Sprintf("New record: %d players are logged in.", d.N)
		q.insertReply(ReplyBroadcast, text[:min(len(text), recordReplyLen-1)])
	}
}

// ProcessKillStatisticsOrder manda as estatísticas das mortes.
//
// origin: ProcessKillStatisticsOrder @0x0806a560 (writer.c)
func (q *Queues) ProcessKillStatisticsOrder(d *ListData, env ProcessEnv) {
	if d == nil {
		q.errorf("ProcessKillStatisticsOrder: Keine Daten \xfcbergeben.\n")
		return
	}
	n := max(d.N, 0)
	if env.QueryManager().LogKilledCreatures(d.N, d.Names[:n], d.First[:n], d.Second[:n]) != 0 {
		q.errorf("ProcessKillStatisticsOrder: Anfrage fehlgeschlagen.\n")
	}
}

// statementModes são os nomes dos modos das falas (os do canal ficam com o
// canal).
var statementModes = map[int32]string{
	1: "Say", 2: "Whisper", 3: "Yell", 4: "Private Message", 6: "Gamemaster Request",
	7: "Gamemaster Answer", 8: "Player Answer", 9: "Broadcast", 11: "Private Message",
}

// statementChannels são os nomes dos canais (os outros: o chat privado).
var statementChannels = map[int32]string{
	0: "Guild Channel", 1: "Gamemaster Channel", 2: "Tutor Channel", 4: "Game Chat",
	5: "Trade Channel", 6: "Reallife Chat", 7: "Help Channel",
}

// statementChannel é onde a fala foi dita.
func (q *Queues) statementChannel(s *Statement) string {
	switch s.Mode {
	case 5, 10, 12:
		if c, ok := statementChannels[s.Channel]; ok {
			return c
		}
		return "Private Chat Channel"
	}
	if m, ok := statementModes[s.Mode]; ok {
		return m
	}
	q.errorf("ProcessPunishmentOrder: Ung\xfcltiger Modus %d.\n", s.Mode)
	return "Unknown"
}

// ProcessPunishmentOrder faz a punição, em ordem: a anotação (ação 0), o
// nome bloqueado (1, 3, 5), o banimento da conta (2 a 5; o aviso final em
// 4 e 5), a denúncia da fala e o banimento do IP; cada uma com a mensagem
// ao gamemaster, o log "banish" e a saída do punido. A recusa (o jogador
// que não existe, o gamemaster) para o resto.
//
// origin: ProcessPunishmentOrder @0x0806a670 (writer.c)
func (q *Queues) ProcessPunishmentOrder(d *PunishmentData, statements []Statement, env ProcessEnv) {
	if d == nil {
		q.errorf("ProcessPunishmentOrder: Keine Daten \xfcbergeben.\n")
		return
	}
	qm := env.QueryManager()
	reply := func(format string, args ...any) {
		text := fmt.Sprintf(format, args...)
		q.DirectReply(d.GamemasterID, &text)
	}
	banish := func(format string, args ...any) { env.Log(logBanish, fmt.Sprintf(format, args...)) }
	ok := true
	var number uint32
	if d.Action == actionNotation {
		switch qm.SetNotation(d.GamemasterID, d.Name, d.IP, env.BanishmentReason(d.Reason), d.Comment, &number) {
		case 0:
			reply("Notation for player %s inserted.", d.Name)
			banish("%s notiert zu %s: %s.\n", d.Gamemaster, d.Name, d.Comment)
		case 1:
			reply(msgNoSuchPlayer)
			ok = false
		case 2:
			reply(msgNoGamemaster)
			ok = false
		}
	}
	if ok && (d.Action == 1 || d.Action == 3 || d.Action == 5) {
		switch qm.SetNamelock(d.GamemasterID, d.Name, d.IP, env.BanishmentReason(d.Reason), d.Comment) {
		case 0:
			reply("Player %s reported for renaming.", d.Name)
			banish("%s meldet %s zur Namens\xe4nderung.\n", d.Gamemaster, d.Name)
		case 1:
			reply("A player with this name does not exist. Perhaps he/she has already been renamed?")
			ok = false
		case 2, 4:
			reply("This name has already been approved.")
			ok = false
		case 3:
			reply("This player has already been reported.")
		}
	}
	if ok && d.Action >= 2 && d.Action <= 5 {
		final := d.Action == 4 || d.Action == 5
		var days int32
		switch qm.BanishAccount(d.GamemasterID, d.Name, d.IP, env.BanishmentReason(d.Reason), d.Comment, &final, &days, &number) {
		case 0:
			switch {
			case days == -1:
				reply("Account of player %s banished infinitely.", d.Name)
			case final:
				reply("Account of player %s banished for %d days with final warning.", d.Name, days)
			default:
				reply("Account of player %s banished for %d days.", d.Name, days)
			}
			q.LogoutReply(d.Name)
			banish("%s verbannt Account von Spieler %s.\n", d.Gamemaster, d.Name)
		case 1:
			reply(msgNoSuchPlayer)
			ok = false
		case 2:
			reply(msgNoGamemaster)
			ok = false
		case 3:
			reply("Player %s has already been banished.", d.Name)
			q.LogoutReply(d.Name)
		}
	}
	if ok && d.StatementID != 0 {
		if d.Number == 0 || statements == nil {
			q.errorf("ProcessPunishmentOrder: Statements existieren nicht.\n")
			return
		}
		n := d.Number
		ids, times, chars := make([]uint32, n), make([]uint32, n), make([]uint32, n)
		channels, texts := make([]string, n), make([]string, n)
		for i := int32(0); i < n; i++ {
			s := &statements[i]
			ids[i], times[i], chars[i] = s.ID, s.Time, s.Character
			channels[i] = q.statementChannel(s)
			texts[i] = s.Text
		}
		switch qm.ReportStatement(d.GamemasterID, d.Name, env.BanishmentReason(d.Reason), d.Comment, number, d.StatementID, n, ids, times, chars, channels, texts) {
		case 0:
			if d.Action == actionStatement {
				reply("Statement of %s reported.", d.Name)
			}
			banish("%s meldet \xc4u\xdferung von Spieler %s.\n", d.Gamemaster, d.Name)
		case 1:
			if d.Action == actionStatement {
				reply(msgNoSuchPlayer)
			}
			ok = false
		case 2:
			if d.Action == actionStatement {
				reply("Statement has already been reported.")
			}
			ok = false
		}
	}
	if ok && d.IPBanishment {
		switch qm.BanishIPAddress(d.GamemasterID, d.Name, d.IP, env.BanishmentReason(d.Reason), d.Comment) {
		case 0:
			reply("IP address of %s banished.", d.Name)
			q.LogoutReply(d.Name)
			banish("%s sperrt die IP-Adresse von %s.\n", d.Gamemaster, d.Name)
		case 1:
			reply(msgNoSuchPlayer)
		case 2:
			reply(msgNoGamemaster)
		}
	}
}

// ProcessCharacterDeathOrder manda a morte ao QueryManager.
//
// origin: ProcessCharacterDeathOrder @0x0806b150 (writer.c)
func (q *Queues) ProcessCharacterDeathOrder(d *CharacterDeathData, env ProcessEnv) {
	if d == nil {
		q.errorf("ProcessCharacterDeathOrder: Keine Daten \xfcbergeben.\n")
		return
	}
	if env.QueryManager().LogCharacterDeath(d.CharacterID, d.Level, d.Offender, d.Remark, d.Unjustified, d.Time) != 0 {
		q.errorf("ProcessCharacterDeathOrder: Protokollierung fehlgeschlagen.\n")
	}
}

// ProcessAddBuddyOrder põe o amigo na conta.
//
// origin: ProcessAddBuddyOrder @0x0806b1e0 (writer.c)
func (q *Queues) ProcessAddBuddyOrder(d *BuddyData, env ProcessEnv) {
	if d == nil {
		q.errorf("ProcessAddBuddyOrder: Keine Daten \xfcbergeben.\n")
		return
	}
	if env.QueryManager().AddBuddy(d.Account, d.Buddy) != 0 {
		q.errorf("ProcessAddBuddyOrder: Aufnahme fehlgeschlagen.\n")
	}
}

// ProcessRemoveBuddyOrder tira o amigo da conta.
//
// origin: ProcessRemoveBuddyOrder @0x0806b250 (writer.c)
func (q *Queues) ProcessRemoveBuddyOrder(d *BuddyData, env ProcessEnv) {
	if d == nil {
		q.errorf("ProcessRemoveBuddyOrder: Keine Daten \xfcbergeben.\n")
		return
	}
	if env.QueryManager().RemoveBuddy(d.Account, d.Buddy) != 0 {
		q.errorf("ProcessRemoveBuddyOrder: Entfernen fehlgeschlagen.\n")
	}
}

// ProcessDecrementIsOnlineOrder tira o personagem da contagem de quem está
// online.
//
// origin: ProcessDecrementIsOnlineOrder @0x0806b2c0 (writer.c)
func (q *Queues) ProcessDecrementIsOnlineOrder(id uint32, env ProcessEnv) {
	if env.QueryManager().DecrementIsOnline(id) != 0 {
		q.errorf("ProcessDecrementIsOnlineOrder: Verringerung fehlgeschlagen.\n")
	}
}

// WriterThreadLoop processa as ordens até a do fim. statements dá as falas
// de uma punição (o vetor que a ordem guarda).
//
// origin: WriterThreadLoop @0x0806b300 (writer.c)
func (q *Queues) WriterThreadLoop(env ProcessEnv, statements func(any) []Statement) {
	for {
		typ, data := q.GetOrder()
		switch typ {
		case OrderTerminate:
			return
		case OrderLogout:
			d, _ := data.(*LogoutData)
			q.ProcessLogoutOrder(d, env)
		case OrderPlayerlist:
			d, _ := data.(*ListData)
			q.ProcessPlayerlistOrder(d, env)
		case OrderKillStatistics:
			d, _ := data.(*ListData)
			q.ProcessKillStatisticsOrder(d, env)
		case OrderPunishment:
			d, _ := data.(*PunishmentData)
			var st []Statement
			if d != nil {
				st = statements(d.Statements)
			}
			q.ProcessPunishmentOrder(d, st, env)
		case OrderCharacterDeath:
			d, _ := data.(*CharacterDeathData)
			q.ProcessCharacterDeathOrder(d, env)
		case OrderAddBuddy:
			d, _ := data.(*BuddyData)
			q.ProcessAddBuddyOrder(d, env)
		case OrderRemoveBuddy:
			d, _ := data.(*BuddyData)
			q.ProcessRemoveBuddyOrder(d, env)
		case OrderDecrementOnline:
			id, _ := data.(uint32)
			q.ProcessDecrementIsOnlineOrder(id, env)
		case OrderSavePlayerData:
			env.SavePlayerPoolSlots()
		default:
			q.errorf("WriterThreadLoop: Unbekanntes Kommando %d.\n", typ)
		}
	}
}
