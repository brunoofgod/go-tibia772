package shm

import (
	"os"
	"sync"
)

// LocalSysV é uma memória compartilhada dentro do processo (os segmentos
// por chave), para quando o monitor roda no mesmo processo ou nos testes.
// A ligação com a memória SysV do sistema, que um monitor de fora lê, é
// um adaptador da implantação.
type LocalSysV struct {
	mu   sync.Mutex
	next int32
	segs map[int32]*localSeg // por id
	keys map[int32]int32     // chave -> id
}

type localSeg struct {
	key int32
	mem []byte
}

var _ SysV = (*LocalSysV)(nil)

// Os flags do shmget que importam aqui.
const (
	ipcCreat = 0x200
	ipcExcl  = 0x400
	enoent   = 2
)

// Get acha (ou, com IPC_CREAT, cria) o segmento da chave.
func (l *LocalSysV) Get(key, size, flags int32) (int32, int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.segs == nil {
		l.segs, l.keys = map[int32]*localSeg{}, map[int32]int32{}
	}
	if id, ok := l.keys[key]; ok {
		if flags&ipcCreat != 0 && flags&ipcExcl != 0 {
			return -1, errExist
		}
		return id, 0
	}
	if flags&ipcCreat == 0 {
		return -1, enoent
	}
	l.next++
	l.segs[l.next] = &localSeg{key: key, mem: make([]byte, size)}
	l.keys[key] = l.next
	return l.next, 0
}

// Attach devolve a memória do segmento.
func (l *LocalSysV) Attach(id int32) ([]byte, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.segs[id]
	if !ok {
		return nil, false
	}
	return s.mem, true
}

// Detach solta a memória (nada a fazer).
func (l *LocalSysV) Detach([]byte) bool { return true }

// Remove apaga o segmento.
func (l *LocalSysV) Remove(id int32) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.segs[id]
	if !ok {
		return false
	}
	delete(l.segs, id)
	delete(l.keys, s.key)
	return true
}

// Getpid é o pid do processo.
func (l *LocalSysV) Getpid() int32 { return int32(os.Getpid()) }
