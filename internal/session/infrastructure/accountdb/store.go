package accountdb

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite" // o driver "sqlite", em Go puro

	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
)

// Store é o banco do QueryManager embutido sobre SQLite.
type Store struct {
	db   *sql.DB
	cost int
}

var _ port.AccountStore = (*Store)(nil)

// Option ajusta o banco.
type Option func(*Store)

// WithBcryptCost troca o custo do bcrypt (os testes usam o mínimo).
func WithBcryptCost(cost int) Option { return func(s *Store) { s.cost = cost } }

// Open abre (ou cria) o banco no arquivo e aplica as migrações que faltam.
// ":memory:" é um banco em memória.
func Open(path string, opts ...Option) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// uma conexão só: o banco em memória é por conexão, e o SQLite serializa
	// as escritas de qualquer jeito
	db.SetMaxOpenConns(1)
	s := &Store{db: db, cost: bcrypt.DefaultCost}
	for _, o := range opts {
		o(s)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Version é a versão do esquema.
func (s *Store) Version() (int, error) {
	var v int
	err := s.db.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_version").Scan(&v)
	return v, err
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec("CREATE TABLE IF NOT EXISTS schema_version (version INTEGER PRIMARY KEY)"); err != nil {
		return err
	}
	v, err := s.Version()
	if err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		err := s.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(migrations[i]); err != nil {
				return fmt.Errorf("migração %d: %w", i+1, err)
			}
			_, err := tx.Exec("INSERT INTO schema_version (version) VALUES (?)", i+1)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) tx(f func(tx *sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Close fecha o banco.
func (s *Store) Close() error { return s.db.Close() }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return port.ErrNotFound
	}
	return err
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// ---- as contas ----

// CreateAccount cria a conta com a senha (com hash).
func (s *Store) CreateAccount(number uint32, password string) error {
	h, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO accounts (number, password_hash) VALUES (?, ?)", number, string(h))
	if isUnique(err) || err != nil && strings.Contains(err.Error(), "PRIMARY KEY") {
		return port.ErrExists
	}
	return err
}

func (s *Store) rights(query string, key any) ([]string, error) {
	rows, err := s.db.Query(query, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Account lê a conta com os direitos.
func (s *Store) Account(number uint32) (account.Account, error) {
	var a account.Account
	var deleted int
	err := s.db.QueryRow(`SELECT number, password_hash, premium_until, deleted, failed_logins, blocked_until
		FROM accounts WHERE number = ?`, number).
		Scan(&a.Number, &a.PasswordHash, &a.PremiumUntil, &deleted, &a.FailedLogins, &a.BlockedUntil)
	if err != nil {
		return a, notFound(err)
	}
	a.Deleted = deleted != 0
	a.Rights, err = s.rights("SELECT name FROM account_rights WHERE account = ? ORDER BY name", number)
	return a, err
}

// VerifyPassword compara a senha com o hash.
func (s *Store) VerifyPassword(number uint32, password string) (bool, error) {
	var h string
	if err := s.db.QueryRow("SELECT password_hash FROM accounts WHERE number = ?", number).Scan(&h); err != nil {
		return false, notFound(err)
	}
	err := bcrypt.CompareHashAndPassword([]byte(h), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}
	return err == nil, err
}

// SetPassword troca a senha.
func (s *Store) SetPassword(number uint32, password string) error {
	h, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return err
	}
	return s.exec1("UPDATE accounts SET password_hash = ? WHERE number = ?", string(h), number)
}

// exec1 executa e exige uma linha alterada.
func (s *Store) exec1(query string, args ...any) error {
	r, err := s.db.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return port.ErrNotFound
	}
	return nil
}

// SaveAccount grava o premium, o apagado e as tentativas.
func (s *Store) SaveAccount(a account.Account) error {
	return s.exec1(`UPDATE accounts SET premium_until = ?, deleted = ?, failed_logins = ?, blocked_until = ?
		WHERE number = ?`, a.PremiumUntil, b2i(a.Deleted), a.FailedLogins, a.BlockedUntil, a.Number)
}

func (s *Store) setRights(table, key string, id any, rights []string) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE "+key+" = ?", id); err != nil {
			return err
		}
		for _, r := range rights {
			if _, err := tx.Exec("INSERT OR IGNORE INTO "+table+" ("+key+", name) VALUES (?, ?)", id, r); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetAccountRights troca os direitos da conta.
func (s *Store) SetAccountRights(number uint32, rights []string) error {
	return s.setRights("account_rights", "account", number, rights)
}

// RecordIPFailure registra uma senha errada vinda do IP.
func (s *Store) RecordIPFailure(ip string, now int64) error {
	_, err := s.db.Exec("INSERT INTO ip_failures (ip, time) VALUES (?, ?)", ip, now)
	return err
}

// IPFailures conta as senhas erradas do IP desde since (e apaga as mais
// velhas).
func (s *Store) IPFailures(ip string, since int64) (int, error) {
	if _, err := s.db.Exec("DELETE FROM ip_failures WHERE time < ?", since); err != nil {
		return 0, err
	}
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM ip_failures WHERE ip = ? AND time >= ?", ip, since).Scan(&n)
	return n, err
}

// ---- os personagens ----

const characterColumns = `id, account, name, world, sex, guild, rank, title, level, profession, residence,
	last_login, last_ip, online_time, online, deleted, hidden, kept, namelock`

type scanner interface{ Scan(dest ...any) error }

func scanCharacter(r scanner) (account.Character, error) {
	var c account.Character
	var online, deleted, hidden, kept, namelock int
	err := r.Scan(&c.ID, &c.Account, &c.Name, &c.World, &c.Sex, &c.Guild, &c.Rank, &c.Title, &c.Level, &c.Profession,
		&c.Residence, &c.LastLogin, &c.LastIP, &c.OnlineTime, &online, &deleted, &hidden, &kept, &namelock)
	c.Online, c.Deleted, c.Hidden, c.Kept, c.Namelock = online != 0, deleted != 0, hidden != 0, kept != 0, namelock != 0
	return c, err
}

func (s *Store) character(where string, arg any) (account.Character, error) {
	c, err := scanCharacter(s.db.QueryRow("SELECT "+characterColumns+" FROM characters WHERE "+where, arg))
	if err != nil {
		return c, notFound(err)
	}
	c.Rights, err = s.rights("SELECT name FROM character_rights WHERE character = ? ORDER BY name", c.ID)
	return c, err
}

func (s *Store) characters(query string, args ...any) ([]account.Character, error) {
	rows, err := s.db.Query("SELECT "+characterColumns+" FROM characters "+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []account.Character
	for rows.Next() {
		c, err := scanCharacter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCharacter cria o personagem (o id é do banco).
func (s *Store) CreateCharacter(c account.Character) (uint32, error) {
	r, err := s.db.Exec(`INSERT INTO characters (account, name, world, sex, guild, rank, title, level, profession,
		residence, hidden, kept) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Account, c.Name, c.World, c.Sex, c.Guild, c.Rank, c.Title, max(c.Level, 1), c.Profession, c.Residence,
		b2i(c.Hidden), b2i(c.Kept))
	if isUnique(err) {
		return 0, port.ErrExists
	}
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY") {
			return 0, port.ErrNotFound
		}
		return 0, err
	}
	id, err := r.LastInsertId()
	return uint32(id), err
}

// CharacterByID lê o personagem pelo id.
func (s *Store) CharacterByID(id uint32) (account.Character, error) { return s.character("id = ?", id) }

// CharacterByName lê o personagem pelo nome (sem caixa).
func (s *Store) CharacterByName(name string) (account.Character, error) {
	return s.character("name = ?", name)
}

// Characters são os personagens da conta, em ordem de nome.
func (s *Store) Characters(number uint32) ([]account.Character, error) {
	return s.characters("WHERE account = ? ORDER BY name COLLATE NOCASE", number)
}

// SaveCharacter grava tudo menos o id, a conta e o nome.
func (s *Store) SaveCharacter(c account.Character) error {
	return s.exec1(`UPDATE characters SET world = ?, sex = ?, guild = ?, rank = ?, title = ?, level = ?,
		profession = ?, residence = ?, last_login = ?, last_ip = ?, online_time = ?, online = ?, deleted = ?,
		hidden = ?, kept = ?, namelock = ? WHERE id = ?`,
		c.World, c.Sex, c.Guild, c.Rank, c.Title, c.Level, c.Profession, c.Residence, c.LastLogin, c.LastIP,
		c.OnlineTime, b2i(c.Online), b2i(c.Deleted), b2i(c.Hidden), b2i(c.Kept), b2i(c.Namelock), c.ID)
}

// SetCharacterRights troca os direitos do personagem.
func (s *Store) SetCharacterRights(id uint32, rights []string) error {
	return s.setRights("character_rights", "character", id, rights)
}

// ClearOnline desmarca os online do mundo e diz quantos eram.
func (s *Store) ClearOnline(world string) (int, error) {
	r, err := s.db.Exec("UPDATE characters SET online = 0 WHERE world = ? AND online <> 0", world)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	return int(n), err
}

// OnlineCharacters são os personagens online da conta.
func (s *Store) OnlineCharacters(number uint32) ([]account.Character, error) {
	return s.characters("WHERE account = ? AND online <> 0 ORDER BY id", number)
}

// LoadPlayers são até limit personagens não apagados do mundo com id >=
// from, em ordem de id.
func (s *Store) LoadPlayers(world string, from uint32, limit int) ([]account.Character, error) {
	return s.characters("WHERE world = ? AND id >= ? AND deleted = 0 ORDER BY id LIMIT ?", world, from, limit)
}

// ---- os amigos ----

// AddBuddy põe o amigo na conta (de novo não é erro).
func (s *Store) AddBuddy(number, buddy uint32) error {
	_, err := s.db.Exec("INSERT OR IGNORE INTO buddies (account, buddy) VALUES (?, ?)", number, buddy)
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return port.ErrNotFound
	}
	return err
}

// RemoveBuddy tira o amigo da conta.
func (s *Store) RemoveBuddy(number, buddy uint32) error {
	_, err := s.db.Exec("DELETE FROM buddies WHERE account = ? AND buddy = ?", number, buddy)
	return err
}

// Buddies são os amigos da conta, em ordem de id.
func (s *Store) Buddies(number uint32) ([]account.Character, error) {
	return s.characters("WHERE id IN (SELECT buddy FROM buddies WHERE account = ?) ORDER BY id", number)
}

// ---- as mortes, as punições e as denúncias ----

// LogDeath guarda a morte.
func (s *Store) LogDeath(d port.Death) error {
	_, err := s.db.Exec(`INSERT INTO deaths (character, level, killer, killer_name, unjustified, time)
		VALUES (?, ?, ?, ?, ?, ?)`, d.Character, d.Level, d.Killer, d.KillerName, b2i(d.Unjustified), d.Time)
	return err
}

// Deaths são as mortes do personagem, na ordem em que aconteceram.
func (s *Store) Deaths(character uint32) ([]port.Death, error) {
	rows, err := s.db.Query(`SELECT character, level, killer, killer_name, unjustified, time FROM deaths
		WHERE character = ? ORDER BY id`, character)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ds []port.Death
	for rows.Next() {
		var d port.Death
		var u int
		if err := rows.Scan(&d.Character, &d.Level, &d.Killer, &d.KillerName, &u, &d.Time); err != nil {
			return nil, err
		}
		d.Unjustified = u != 0
		ds = append(ds, d)
	}
	return ds, rows.Err()
}

// AddPunishment guarda a punição e devolve o número dela.
func (s *Store) AddPunishment(p punishment.Punishment) (uint32, error) {
	r, err := s.db.Exec(`INSERT INTO punishments (kind, account, character, ip, gamemaster, gamemaster_id, reason,
		action, comment, time, until, final_warning) VALUES (?, ?, ?, ?, '', ?, ?, '', ?, ?, ?, ?)`,
		p.Kind, p.Account, p.Character, p.IP, p.Gamemaster, p.Reason, p.Comment, p.Time, p.Until, b2i(p.FinalWarning))
	if err != nil {
		return 0, err
	}
	id, err := r.LastInsertId()
	return uint32(id), err
}

// Punishments são as punições do tipo, filtradas pela conta, pelo
// personagem e pelo IP que não forem zero ou vazios, em ordem.
func (s *Store) Punishments(kind punishment.Kind, number, character uint32, ip string) ([]punishment.Punishment, error) {
	q := `SELECT id, kind, account, character, ip, gamemaster_id, reason, comment, time, until, final_warning
		FROM punishments WHERE kind = ?`
	args := []any{kind}
	if number != 0 {
		q += " AND account = ?"
		args = append(args, number)
	}
	if character != 0 {
		q += " AND character = ?"
		args = append(args, character)
	}
	if ip != "" {
		q += " AND ip = ?"
		args = append(args, ip)
	}
	rows, err := s.db.Query(q+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []punishment.Punishment
	for rows.Next() {
		var p punishment.Punishment
		var final int
		if err := rows.Scan(&p.ID, &p.Kind, &p.Account, &p.Character, &p.IP, &p.Gamemaster, &p.Reason, &p.Comment,
			&p.Time, &p.Until, &final); err != nil {
			return nil, err
		}
		p.FinalWarning = final != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddReport guarda a denúncia e as falas; a mesma fala denunciada de novo
// é ErrExists.
func (s *Store) AddReport(r port.Report) error {
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO statements (gamemaster, reported, reason, comment, punishment, statement, time)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, r.Gamemaster, r.Reported, r.Reason, r.Comment, r.Punishment, r.Statement, r.Time)
		if isUnique(err) {
			return port.ErrExists
		}
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		for i, l := range r.Lines {
			if _, err := tx.Exec(`INSERT INTO statement_lines (report, seq, statement_id, time, character, channel, text)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, id, i, l.ID, l.Time, l.Character, l.Channel, l.Text); err != nil {
				return err
			}
		}
		return nil
	})
}

// Reported diz se a fala já foi denunciada.
func (s *Store) Reported(statement uint32) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM statements WHERE statement = ?", statement).Scan(&n)
	return n > 0, err
}

// ReportLines são as falas guardadas de uma denúncia (pela fala
// denunciada), em ordem.
func (s *Store) ReportLines(statement uint32) ([]port.StatementLine, error) {
	rows, err := s.db.Query(`SELECT l.statement_id, l.time, l.character, l.channel, l.text FROM statement_lines l
		JOIN statements s ON s.id = l.report WHERE s.statement = ? ORDER BY l.seq`, statement)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []port.StatementLine
	for rows.Next() {
		var l port.StatementLine
		if err := rows.Scan(&l.ID, &l.Time, &l.Character, &l.Channel, &l.Text); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ---- o mundo ----

// World lê o mundo.
func (s *Store) World(name string) (port.World, error) {
	var w port.World
	var ip []byte
	err := s.db.QueryRow(`SELECT name, type, reboot_hour, ip, port, max_players, premium_buffer, max_newbies,
		premium_newbies, online_record FROM worlds WHERE name = ?`, name).
		Scan(&w.Name, &w.Type, &w.RebootHour, &ip, &w.Port, &w.MaxPlayers, &w.PremiumBuffer, &w.MaxNewbies,
			&w.PremiumNewbies, &w.OnlineRecord)
	copy(w.IP[:], ip)
	return w, notFound(err)
}

// SaveWorld cria ou troca o mundo.
func (s *Store) SaveWorld(w port.World) error {
	_, err := s.db.Exec(`INSERT INTO worlds (name, type, reboot_hour, ip, port, max_players, premium_buffer,
		max_newbies, premium_newbies, online_record) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET type = excluded.type, reboot_hour = excluded.reboot_hour, ip = excluded.ip,
		port = excluded.port, max_players = excluded.max_players, premium_buffer = excluded.premium_buffer,
		max_newbies = excluded.max_newbies, premium_newbies = excluded.premium_newbies,
		online_record = excluded.online_record`,
		w.Name, w.Type, w.RebootHour, w.IP[:], w.Port, w.MaxPlayers, w.PremiumBuffer, w.MaxNewbies, w.PremiumNewbies,
		w.OnlineRecord)
	return err
}

// SetOnlineList troca a lista de quem está online e diz se ela bate o
// recorde (que é atualizado).
func (s *Store) SetOnlineList(world string, list []port.OnlineEntry, _ int64) (bool, error) {
	record := false
	err := s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM online_list WHERE world = ?", world); err != nil {
			return err
		}
		for i, e := range list {
			if _, err := tx.Exec("INSERT INTO online_list (world, seq, name, level, profession) VALUES (?, ?, ?, ?, ?)",
				world, i, e.Name, e.Level, e.Profession); err != nil {
				return err
			}
		}
		r, err := tx.Exec("UPDATE worlds SET online_record = ? WHERE name = ? AND online_record < ?", len(list), world, len(list))
		if err != nil {
			return err
		}
		n, _ := r.RowsAffected()
		record = n > 0
		return nil
	})
	return record, err
}

// AddKillStatistics soma as mortes por raça.
func (s *Store) AddKillStatistics(world string, stats []port.KillStatistic) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, k := range stats {
			if _, err := tx.Exec(`INSERT INTO kill_statistics (world, race, killed, killer) VALUES (?, ?, ?, ?)
				ON CONFLICT(world, race) DO UPDATE SET killed = killed + excluded.killed, killer = killer + excluded.killer`,
				world, k.Race, k.Killed, k.Killer); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---- as casas ----

// ReplaceHouses troca as casas do mundo.
func (s *Store) ReplaceHouses(world string, houses []port.House) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM houses WHERE world = ?", world); err != nil {
			return err
		}
		for _, h := range houses {
			if _, err := tx.Exec(`INSERT INTO houses (world, id, name, rent, description, size, x, y, z, town, guildhouse)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, world, h.ID, h.Name, h.Rent, h.Description, h.Size, h.X, h.Y, h.Z,
				h.Town, b2i(h.GuildHouse)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Houses são as casas do mundo, em ordem de id.
func (s *Store) Houses(world string) ([]port.House, error) {
	rows, err := s.db.Query(`SELECT id, name, rent, description, size, x, y, z, town, guildhouse FROM houses
		WHERE world = ? ORDER BY id`, world)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []port.House
	for rows.Next() {
		var h port.House
		var g int
		if err := rows.Scan(&h.ID, &h.Name, &h.Rent, &h.Description, &h.Size, &h.X, &h.Y, &h.Z, &h.Town, &g); err != nil {
			return nil, err
		}
		h.GuildHouse = g != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

// HouseOwners são os donos, com o nome, em ordem de casa.
func (s *Store) HouseOwners(world string) ([]port.HouseOwner, error) {
	rows, err := s.db.Query(`SELECT o.house, o.owner, COALESCE(c.name, ''), o.paid_until FROM house_owners o
		LEFT JOIN characters c ON c.id = o.owner WHERE o.world = ? ORDER BY o.house`, world)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []port.HouseOwner
	for rows.Next() {
		var o port.HouseOwner
		if err := rows.Scan(&o.House, &o.Owner, &o.OwnerName, &o.PaidUntil); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// SetHouseOwner põe ou troca o dono.
func (s *Store) SetHouseOwner(world string, house uint16, owner uint32, paidUntil int64) error {
	_, err := s.db.Exec(`INSERT INTO house_owners (world, house, owner, paid_until) VALUES (?, ?, ?, ?)
		ON CONFLICT(world, house) DO UPDATE SET owner = excluded.owner, paid_until = excluded.paid_until`,
		world, house, owner, paidUntil)
	return err
}

// DeleteHouseOwner tira o dono.
func (s *Store) DeleteHouseOwner(world string, house uint16) error {
	_, err := s.db.Exec("DELETE FROM house_owners WHERE world = ? AND house = ?", world, house)
	return err
}

// StartAuction abre o leilão da casa (se já há um, só troca o fim).
func (s *Store) StartAuction(world string, house uint16, ends int64) error {
	_, err := s.db.Exec(`INSERT INTO house_auctions (world, house, ends) VALUES (?, ?, ?)
		ON CONFLICT(world, house) DO UPDATE SET ends = excluded.ends`, world, house, ends)
	return err
}

// querier é o banco ou uma transação (com uma conexão só, quem está numa
// transação precisa consultar por ela).
type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func auctions(q querier, where string, args ...any) ([]port.Auction, error) {
	rows, err := q.Query(`SELECT a.house, a.ends, a.bidder, COALESCE(c.name, ''), a.bid FROM house_auctions a
		LEFT JOIN characters c ON c.id = a.bidder WHERE `+where+` ORDER BY a.house`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []port.Auction
	for rows.Next() {
		var a port.Auction
		if err := rows.Scan(&a.House, &a.Ends, &a.Bidder, &a.BidderName, &a.Bid); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Auctions são os leilões abertos do mundo.
func (s *Store) Auctions(world string) ([]port.Auction, error) {
	return auctions(s.db, "a.world = ?", world)
}

// FinishAuctions encerra os leilões vencidos até now: os com lance saem e
// voltam como vencedores; os sem lance ficam abertos.
func (s *Store) FinishAuctions(world string, now int64) ([]port.Auction, error) {
	var won []port.Auction
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		won, err = auctions(tx, "a.world = ? AND a.ends <= ? AND a.bidder <> 0", world, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec("DELETE FROM house_auctions WHERE world = ? AND ends <= ? AND bidder <> 0", world, now)
		return err
	})
	return won, err
}

// Bid é um lance no leilão (o site, ou os testes): só vale acima do atual.
func (s *Store) Bid(world string, house uint16, bidder uint32, bid int32) (bool, error) {
	r, err := s.db.Exec("UPDATE house_auctions SET bidder = ?, bid = ? WHERE world = ? AND house = ? AND bid < ?",
		bidder, bid, world, house, bid)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n > 0, nil
}

// ExcludeFromAuctions tira os lances do personagem.
func (s *Store) ExcludeFromAuctions(character uint32) error {
	_, err := s.db.Exec("UPDATE house_auctions SET bidder = 0, bid = 0 WHERE bidder = ?", character)
	return err
}

// AddTransfer marca a transferência da casa (troca a pendente).
func (s *Store) AddTransfer(world string, t port.Transfer) error {
	_, err := s.db.Exec(`INSERT INTO house_transfers (world, house, new_owner, price) VALUES (?, ?, ?, ?)
		ON CONFLICT(world, house) DO UPDATE SET new_owner = excluded.new_owner, price = excluded.price`,
		world, t.House, t.NewOwner, t.Price)
	return err
}

// TakeTransfers tira e devolve as transferências pendentes, com o nome do
// novo dono.
func (s *Store) TakeTransfers(world string) ([]port.Transfer, error) {
	var out []port.Transfer
	err := s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT t.house, t.new_owner, COALESCE(c.name, ''), t.price FROM house_transfers t
			LEFT JOIN characters c ON c.id = t.new_owner WHERE t.world = ? ORDER BY t.house`, world)
		if err != nil {
			return err
		}
		for rows.Next() {
			var t port.Transfer
			if err := rows.Scan(&t.House, &t.NewOwner, &t.Name, &t.Price); err != nil {
				rows.Close()
				return err
			}
			out = append(out, t)
		}
		rows.Close()
		_, err = tx.Exec("DELETE FROM house_transfers WHERE world = ?", world)
		return err
	})
	return out, err
}

// CancelTransfer cancela a transferência pendente da casa.
func (s *Store) CancelTransfer(world string, house uint16) error {
	_, err := s.db.Exec("DELETE FROM house_transfers WHERE world = ? AND house = ?", world, house)
	return err
}
