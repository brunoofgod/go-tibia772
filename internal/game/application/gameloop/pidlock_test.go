package gameloop

import (
	"errors"
	"testing"
)

// memPidFile é o arquivo do PID em memória.
type memPidFile struct {
	files  map[string]int32
	pid    int32
	atExit []func()
}

func (m *memPidFile) Read(path string) (int32, bool) {
	v, ok := m.files[path]
	return v, ok
}
func (m *memPidFile) Write(path string, pid int32) bool { m.files[path] = pid; return true }
func (m *memPidFile) Remove(path string)                { delete(m.files, path) }
func (m *memPidFile) Getpid() int32                     { return m.pid }
func (m *memPidFile) AtExit(fn func())                  { m.atExit = append(m.atExit, fn) }

// LockGame e UnlockGame (o original usa o iostream do C++, que o emulador
// não roda): a trava grava o PID e agenda a soltura; outro servidor com o
// arquivo é recusado; o arquivo com 0 deixa entrar sem gravar; a soltura
// só apaga o arquivo do próprio PID.
func TestPidLock(t *testing.T) {
	const path = "/save/game.pid"
	f := &memPidFile{files: map[string]int32{}, pid: 4242}
	l := &PidLock{Files: f, SavePath: "/save"}
	if err := l.LockGame(); err != nil {
		t.Fatal(err)
	}
	if f.files[path] != 4242 || len(f.atExit) != 1 {
		t.Fatalf("trava: %v, %d agendas", f.files, len(f.atExit))
	}
	if err := l.LockGame(); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("segunda trava: %v", err)
	}
	f.atExit[0]() // a saída solta
	if _, ok := f.files[path]; ok {
		t.Fatal("a soltura não apagou o arquivo")
	}
	f.files[path] = 0 // QUIRK: o 0 deixa entrar sem gravar o PID nem agendar
	if err := l.LockGame(); err != nil || f.files[path] != 0 || len(f.atExit) != 1 {
		t.Fatalf("arquivo com 0: %v %v %d", err, f.files, len(f.atExit))
	}
	f.files[path] = 777 // o arquivo de outro processo fica
	l.UnlockGame()
	if f.files[path] != 777 {
		t.Fatal("a soltura apagou o arquivo de outro processo")
	}
	delete(f.files, path)
	l.UnlockGame() // sem o arquivo, nada
}
