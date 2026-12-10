package initworld

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
)

// um bin/game de mentira: só o texto dos dois primos
func fakeGame(t *testing.T) ([]byte, *rsa.PrivateKey) {
	t.Helper()
	for {
		k, err := rsa.GenerateKey(rand.Reader, 1024)
		if err != nil {
			t.Fatal(err)
		}
		p, q := k.Primes[0].String(), k.Primes[1].String()
		if len(p) == 155 && len(q) == 155 {
			return []byte("\x7fELF\x00" + p + "\x00" + q + "\x00"), k
		}
	}
}

func fakeTarball(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "tibia.tar.gz")
	if err := os.WriteFile(name, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func setup(t *testing.T) (Options, *rsa.PrivateKey) {
	t.Helper()
	dir := t.TempDir()
	config, err := os.ReadFile("../../../test/fixtures/world/.tibia")
	if err != nil {
		t.Fatal(err)
	}
	game, key := fakeGame(t)
	tarball := fakeTarball(t, dir, map[string]string{
		"./.tibia":        string(config),
		"./bin/game":      string(game),
		"./dat/map.dat":   "map",
		"./usr/07/7.usr":  "usr",
		"./.ssh/id_rsa":   "segredo",
		"./usr.bak/x.usr": "velho",
		"./../fora":       "fora",
		"./save/game.pid": "1",
	})
	return Options{Tarball: tarball, Dump: filepath.Join(dir, "dump.sql"), World: filepath.Join(dir, "game"),
		PublicIP: "10.0.0.1", GamePort: 7200, Account: 111111, Password: "segredo", Character: "Tibia Player", Stdout: io.Discard}, key
}

func exists(t *testing.T, name string) bool {
	t.Helper()
	_, err := os.Stat(name)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func open(t *testing.T, o Options) *accountdb.Store {
	t.Helper()
	st, err := accountdb.Open(filepath.Join(o.World, "save", "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestRunWithoutDump(t *testing.T) {
	o, key := setup(t)
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	var files []string
	err := filepath.WalkDir(filepath.Dir(o.World), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(filepath.Dir(o.World), p)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"game/.ssh/id_rsa", "game/usr.bak/x.usr", "game/usr/07/7.usr", "game/bin/game", "game/save/game.pid", "fora"} {
		if exists(t, filepath.Join(filepath.Dir(o.World), f)) {
			t.Errorf("%s não podia ter sido gravado (%v)", f, files)
		}
	}
	if !exists(t, filepath.Join(o.World, "dat", "map.dat")) || !exists(t, filepath.Join(o.World, "usr", "99")) {
		t.Errorf("faltam arquivos: %v", files)
	}
	b, err := os.ReadFile(filepath.Join(o.World, "save", "rsa.pem"))
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(b)
	got, err := x509.ParsePKCS1PrivateKey(blk.Bytes)
	if err != nil || got.N.Cmp(key.N) != 0 {
		t.Fatalf("a chave não é a dos primos: %v", err)
	}
	st := open(t, o)
	if ok, err := st.VerifyPassword(111111, "segredo"); !ok || err != nil {
		t.Fatalf("senha: %v %v", ok, err)
	}
	w, err := st.World("Synthetica")
	if err != nil || w.Port != 7200 || w.IP != [4]byte{10, 0, 0, 1} {
		t.Fatalf("mundo: %+v %v", w, err)
	}

	// a segunda subida não precisa do tarball nem da senha e só troca o IP
	st.Close()
	o.Tarball, o.Password, o.PublicIP = "não existe", "", "10.0.0.2"
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	st = open(t, o)
	if w, _ = st.World("Synthetica"); w.IP != [4]byte{10, 0, 0, 2} {
		t.Fatalf("IP: %v", w.IP)
	}
	if cs, err := st.Characters(111111); err != nil || len(cs) != 1 {
		t.Fatalf("personagens: %v %v", cs, err)
	}
}

func TestRunWithDump(t *testing.T) {
	o, _ := setup(t)
	o.Password = ""
	dump := "INSERT INTO `users` VALUES (1,222222,'a','se\\'nha','','','','','','','0',0,30,'','','0');\n" +
		"INSERT INTO `players` VALUES (1,'Com Usr',7,222222,0,100,'1','','none',0,0,8,'Thais','','','1.2.3.4')," +
		"(2,'Sem Usr',8,222222,0,0,'2','','knight',0,0,1,'','','',''),(3,'Sem Conta',7,5,0,0,'1','','',0,0,1,'','','','');\n"
	if err := os.WriteFile(o.Dump, []byte(dump), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	st := open(t, o)
	if ok, err := st.VerifyPassword(222222, "se'nha"); !ok || err != nil {
		t.Fatalf("senha: %v %v", ok, err)
	}
	cs, err := st.Characters(222222)
	if err != nil || len(cs) != 1 || cs[0].ID != 7 || cs[0].Name != "Com Usr" || cs[0].Level != 8 || cs[0].Profession != "" {
		t.Fatalf("personagens: %+v %v", cs, err)
	}
}

func TestRunNeedsPassword(t *testing.T) {
	o, _ := setup(t)
	o.Password = ""
	if err := Run(o); err == nil {
		t.Fatal("sem senha e sem dump devia falhar")
	}
	if exists(t, o.World) {
		t.Fatal("não devia ter extraído nada")
	}
}
