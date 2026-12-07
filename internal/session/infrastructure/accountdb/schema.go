package accountdb

// migrations são os esquemas do banco, em ordem. Cada uma roda numa
// transação e a versão fica em schema_version; uma migração já aplicada
// nunca muda (as mudanças entram como uma nova no fim).
var migrations = []string{
	// 1: o esquema inicial (specs/modules/queryserver.md, seção 6)
	`
CREATE TABLE worlds (
	name            TEXT PRIMARY KEY COLLATE NOCASE,
	type            INTEGER NOT NULL DEFAULT 0,
	reboot_hour     INTEGER NOT NULL DEFAULT 9,
	ip              BLOB    NOT NULL DEFAULT x'7f000001',
	port            INTEGER NOT NULL DEFAULT 7172,
	max_players     INTEGER NOT NULL DEFAULT 1000,
	premium_buffer  INTEGER NOT NULL DEFAULT 0,
	max_newbies     INTEGER NOT NULL DEFAULT 1000,
	premium_newbies INTEGER NOT NULL DEFAULT 0,
	online_record   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE accounts (
	number        INTEGER PRIMARY KEY,
	password_hash TEXT    NOT NULL,
	premium_until INTEGER NOT NULL DEFAULT 0,
	deleted       INTEGER NOT NULL DEFAULT 0,
	failed_logins INTEGER NOT NULL DEFAULT 0,
	blocked_until INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE account_rights (
	account INTEGER NOT NULL REFERENCES accounts(number) ON DELETE CASCADE,
	name    TEXT    NOT NULL,
	PRIMARY KEY (account, name)
);
CREATE TABLE ip_failures (
	ip   TEXT    NOT NULL,
	time INTEGER NOT NULL
);
CREATE INDEX ip_failures_ip ON ip_failures(ip, time);
CREATE TABLE characters (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	account     INTEGER NOT NULL REFERENCES accounts(number),
	name        TEXT    NOT NULL UNIQUE COLLATE NOCASE,
	world       TEXT    NOT NULL COLLATE NOCASE,
	sex         INTEGER NOT NULL,
	guild       TEXT    NOT NULL DEFAULT '',
	rank        TEXT    NOT NULL DEFAULT '',
	title       TEXT    NOT NULL DEFAULT '',
	level       INTEGER NOT NULL DEFAULT 1,
	profession  TEXT    NOT NULL DEFAULT '',
	residence   TEXT    NOT NULL DEFAULT '',
	last_login  INTEGER NOT NULL DEFAULT 0,
	last_ip     TEXT    NOT NULL DEFAULT '',
	online_time INTEGER NOT NULL DEFAULT 0,
	online      INTEGER NOT NULL DEFAULT 0,
	deleted     INTEGER NOT NULL DEFAULT 0,
	hidden      INTEGER NOT NULL DEFAULT 0,
	kept        INTEGER NOT NULL DEFAULT 0,
	namelock    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX characters_account ON characters(account);
CREATE TABLE character_rights (
	character INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
	name      TEXT    NOT NULL,
	PRIMARY KEY (character, name)
);
CREATE TABLE buddies (
	account INTEGER NOT NULL REFERENCES accounts(number) ON DELETE CASCADE,
	buddy   INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
	PRIMARY KEY (account, buddy)
);
CREATE TABLE deaths (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	character   INTEGER NOT NULL,
	level       INTEGER NOT NULL,
	killer      INTEGER NOT NULL,
	killer_name TEXT    NOT NULL,
	unjustified INTEGER NOT NULL,
	time        INTEGER NOT NULL
);
CREATE TABLE punishments (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	kind          INTEGER NOT NULL,
	account       INTEGER NOT NULL DEFAULT 0,
	character     INTEGER NOT NULL DEFAULT 0,
	ip            TEXT    NOT NULL DEFAULT '',
	gamemaster    TEXT    NOT NULL,
	reason        TEXT    NOT NULL,
	action        TEXT    NOT NULL,
	comment       TEXT    NOT NULL,
	time          INTEGER NOT NULL,
	until         INTEGER NOT NULL DEFAULT 0,
	final_warning INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX punishments_kind ON punishments(kind, account, character, ip);
CREATE TABLE statements (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	reported   INTEGER NOT NULL,
	reason     TEXT    NOT NULL,
	comment    TEXT    NOT NULL,
	gamemaster TEXT    NOT NULL,
	reporter   INTEGER NOT NULL,
	statement  INTEGER NOT NULL,
	time       INTEGER NOT NULL,
	UNIQUE (reported, statement)
);
CREATE TABLE statement_lines (
	report    INTEGER NOT NULL REFERENCES statements(id) ON DELETE CASCADE,
	seq       INTEGER NOT NULL,
	time      INTEGER NOT NULL,
	character INTEGER NOT NULL,
	channel   INTEGER NOT NULL,
	name      TEXT    NOT NULL,
	text      TEXT    NOT NULL,
	PRIMARY KEY (report, seq)
);
CREATE TABLE kill_statistics (
	world  TEXT    NOT NULL COLLATE NOCASE,
	race   TEXT    NOT NULL,
	killed INTEGER NOT NULL DEFAULT 0,
	killer INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (world, race)
);
CREATE TABLE online_list (
	world      TEXT    NOT NULL COLLATE NOCASE,
	seq        INTEGER NOT NULL,
	name       TEXT    NOT NULL,
	level      INTEGER NOT NULL,
	profession TEXT    NOT NULL,
	PRIMARY KEY (world, seq)
);
CREATE TABLE houses (
	world       TEXT    NOT NULL COLLATE NOCASE,
	id          INTEGER NOT NULL,
	name        TEXT    NOT NULL,
	rent        INTEGER NOT NULL,
	description TEXT    NOT NULL,
	size        INTEGER NOT NULL,
	x           INTEGER NOT NULL,
	y           INTEGER NOT NULL,
	z           INTEGER NOT NULL,
	town        TEXT    NOT NULL,
	guildhouse  INTEGER NOT NULL,
	PRIMARY KEY (world, id)
);
CREATE TABLE house_owners (
	world      TEXT    NOT NULL COLLATE NOCASE,
	house      INTEGER NOT NULL,
	owner      INTEGER NOT NULL,
	paid_until INTEGER NOT NULL,
	PRIMARY KEY (world, house)
);
CREATE TABLE house_auctions (
	world  TEXT    NOT NULL COLLATE NOCASE,
	house  INTEGER NOT NULL,
	ends   INTEGER NOT NULL,
	bidder INTEGER NOT NULL DEFAULT 0,
	bid    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (world, house)
);
CREATE TABLE house_transfers (
	world     TEXT    NOT NULL COLLATE NOCASE,
	house     INTEGER NOT NULL,
	new_owner INTEGER NOT NULL,
	price     INTEGER NOT NULL,
	PRIMARY KEY (world, house)
);
`, // 2: as punições guardam o id do gamemaster que puniu; as denúncias
	// seguem o reportStatement do jogo (o número da punição, a fala
	// denunciada única, as falas com o número e o canal pelo nome)
	`
ALTER TABLE punishments ADD COLUMN gamemaster_id INTEGER NOT NULL DEFAULT 0;
DROP TABLE statement_lines;
DROP TABLE statements;
CREATE TABLE statements (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	gamemaster INTEGER NOT NULL,
	reported   INTEGER NOT NULL,
	reason     TEXT    NOT NULL,
	comment    TEXT    NOT NULL,
	punishment INTEGER NOT NULL,
	statement  INTEGER NOT NULL UNIQUE,
	time       INTEGER NOT NULL
);
CREATE TABLE statement_lines (
	report       INTEGER NOT NULL REFERENCES statements(id) ON DELETE CASCADE,
	seq          INTEGER NOT NULL,
	statement_id INTEGER NOT NULL,
	time         INTEGER NOT NULL,
	character    INTEGER NOT NULL,
	channel      TEXT    NOT NULL,
	text         TEXT    NOT NULL,
	PRIMARY KEY (report, seq)
);
`,
}
