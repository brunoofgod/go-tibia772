package config

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Configuração sintética (sem dados reais).
const sample = `# Tibia - Graphical Multi-User-Dungeon
BINPATH     = "/srv/bin"
MAPPATH     = "/srv/map"
SHM         = 4242
DebugLevel  = 3
Beat        = 50
World       = "Testworld"
State       = private
AdminDatabase = (mysql, "admin", "user", "secret", "db.local", "3306")
QueryManager = {("127.0.0.1",7173,"abc"),("127.0.0.1",7174,"xyz")}
`

func env(files map[string]string, vars map[string]string, logs *[]string) Env {
	return Env{
		Getenv: func(k string) (string, bool) { v, ok := vars[k]; return v, ok },
		FileExists: func(p string) bool {
			_, ok := files[p]
			return ok
		},
		Script: script.Env{
			Open: func(p string) (io.ReadCloser, error) {
				s, ok := files[p]
				if !ok {
					return nil, errors.New("not found")
				}
				return io.NopCloser(bytes.NewReader([]byte(s))), nil
			},
			Log: func(t string) { *logs = append(*logs, t) },
		},
	}
}

func TestRead(t *testing.T) {
	var logs []string
	var c Config
	if err := c.Read(env(map[string]string{"/home/game/.tibia": sample}, map[string]string{"HOME": "/home/game"}, &logs)); err != nil {
		t.Fatal(err)
	}
	if c.BinPath != "/srv/bin" || c.SHMKey != 4242 || c.DebugLevel != 3 || c.Beat != 50 || c.RebootTime != 540 ||
		c.WorldName != "Testworld" || !c.PrivateWorld || c.GameAddress != "0.0.0.0" || c.NumberOfQueryManagers != 2 {
		t.Fatalf("config = %+v", c)
	}
	want, _ := DisguisePassword("secret", PasswordKey)
	if c.AdminDatabase.Product != "mysql" || c.AdminDatabase.Password != want || c.AdminDatabase.Port != "3306" {
		t.Fatalf("banco = %+v", c.AdminDatabase)
	}
	if c.QueryManager[1].Port != 7174 || len(logs) != 0 {
		t.Fatalf("QM = %+v, logs %q", c.QueryManager[1], logs)
	}
}

func TestReadErrors(t *testing.T) {
	var logs []string
	var c Config
	if err := c.Read(env(nil, nil, &logs)); err == nil || err.Error() != "cannot find config-file" {
		t.Fatalf("sem arquivo: %v", err)
	}
	// chave desconhecida: o valor vira a "próxima chave" (QUIRK)
	err := c.Read(env(map[string]string{".tibia": "GamePort = 7172\n"}, nil, &logs))
	if err == nil || err.Error() != `error in script-file ".tibia", line 1: Identifier expected` {
		t.Fatalf("chave desconhecida: %v", err)
	}
	// senha maior que a chave: o campo fica com o valor cru e o arquivo ainda
	// estava aberto, então o destrutor registra isso
	logs = nil
	err = c.Read(env(map[string]string{".tibia": `WebDatabase = (pg, "w", "u", "123456789", "h", "1")`}, nil, &logs))
	if err == nil || err.Error() != "key for disguising password is too short" || c.WebDatabase.Password != "123456789" ||
		len(logs) != 1 || logs[0] != "TReadScriptFile::~TReadScriptFile: Datei ist noch offen.\n" {
		t.Fatalf("senha longa: %v, %+v, %q", err, c.WebDatabase, logs)
	}
}

func TestDisguisePassword(t *testing.T) {
	got, err := DisguisePassword("abc", PasswordKey)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range []byte(got) {
		want := (int32(PasswordKey[i])-int32("abc"[i])+94)%94 + 33
		if int32(c) != want || c < 33 || c > 126 {
			t.Fatalf("caractere %d = %d, esperado %d", i, c, want)
		}
	}
	if _, err := DisguisePassword("123456789", PasswordKey); err != ErrKeyTooShort {
		t.Fatalf("senha de 9: %v", err)
	}
}
