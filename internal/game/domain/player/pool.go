package player

import "fmt"

// PoolSize é o número de slots do pool de jogadores.
const PoolSize = 2000

// Storage são os arquivos de personagem que o pool lê e grava.
//
// origin: PlayerDataExists, LoadPlayerData, SavePlayerData (dbfuncs.c)
type Storage interface {
	Exists(id uint32) bool
	// Load preenche d a partir do arquivo de d.CharacterID; false só se
	// d não tem personagem.
	Load(d *Data) bool
	Save(d *Data)
}

// Locker é o semáforo que protege os campos de controle dos slots (um
// sync.Mutex serve).
//
// origin: Semaphore (threads.c)
type Locker interface {
	Lock()
	Unlock()
}

// Log recebe as mensagens do original: Error é o error(), Print o print()
// e Log o Log(arquivo, …) de writer.c.
type Log interface {
	Error(text string)
	Print(level int32, text string)
	Log(file, text string)
}

// Pool são os dados dos personagens carregados na memória. Um slot é
// travado (Locked) pela thread que o usa e seguro na memória (Sticky)
// enquanto alguém ainda precisa dele; um slot livre pode ser reusado por
// outro personagem, e os dados mudados (Dirty) são gravados antes.
//
// O original guarda em Locked o pid da thread (LinuxThreads dá um pid por
// thread); aqui é o que Thread devolve.
//
// origin: PlayerDataPool, PlayerDataPoolMutex (crplayer.c)
type Pool struct {
	Slots   [PoolSize]Data
	Storage Storage
	Log     Log
	// Thread identifica a thread que chama (getpid).
	Thread func() int32
	// Delay espera (DelayThread de threads.c): segundos e milissegundos.
	Delay func(seconds, milliseconds int32)
	// SendMails entrega as cartas guardadas para o personagem (mail.c).
	SendMails func(d *Data)
	// Now é o time() do original.
	Now func() int32
	// Mutex é o PlayerDataPoolMutex.
	Mutex Locker
}

// minIdle é quanto tempo depois de sair um personagem tem os dados
// gravados por SaveSlots.
const minIdle = 900

func (p *Pool) errorf(format string, args ...any) { p.Log.Error(fmt.Sprintf(format, args...)) }

func (p *Pool) printf(level int32, format string, args ...any) {
	p.Log.Print(level, fmt.Sprintf(format, args...))
}

// Init esvazia todos os slots.
//
// origin: InitPlayerPool @0x080a7f60 (crplayer.c)
func (p *Pool) Init() {
	for i := range p.Slots {
		p.Slots[i].CharacterID = 0
	}
}

// SaveSlot grava os dados do slot se mudaram.
//
// origin: SavePlayerPoolSlot @0x080a7f90 (crplayer.c)
func (p *Pool) SaveSlot(d *Data) {
	if d == nil {
		p.errorf("SavePlayerPoolSlot: Slot existiert nicht.\n")
		return
	}
	if d.Dirty {
		p.Storage.Save(d)
		d.Dirty = false
	}
}

// Free grava (se mudou) e esvazia o slot. Não esvazia um slot que alguém
// ainda segura ou que outra thread travou.
//
// origin: FreePlayerPoolSlot @0x080a7fd0 (crplayer.c)
func (p *Pool) Free(d *Data) {
	if d == nil {
		p.errorf("FreePlayerPoolSlot: Slot ist NULL.\n")
		return
	}
	p.printf(3, "Gebe Slot von Charakter %d frei.\n", int32(d.CharacterID))
	if d.CharacterID == 0 {
		return
	}
	if d.Sticky > 0 {
		p.errorf("FreePlayerPoolSlot: Slot wird noch ben\xf6tigt; darf nicht freigegeben werden.\n")
		return
	}
	if d.Locked != 0 && d.Locked != p.Thread() {
		p.errorf("FreePlayerPoolSlot: Slot ist von einem anderen Thread gesperrt.\n")
		return
	}
	if d.Dirty {
		p.Storage.Save(d)
		d.Dirty = false
	}
	// O original apaga o inventário e os depots sem zerar os ponteiros;
	// ninguém os lê de um slot sem personagem.
	d.Inventory = nil
	d.Depots = [NumDepots][]byte{}
	d.CharacterID = 0
}

// Get devolve o slot do personagem id, ou nil.
//
// origin: GetPlayerPoolSlot @0x080a80b0 (crplayer.c)
func (p *Pool) Get(id uint32) *Data {
	if id == 0 {
		p.errorf("GetPlayerPoolSlot: CharacterID ist Null.\n")
		return nil
	}
	for i := range p.Slots {
		if p.Slots[i].CharacterID == id {
			return &p.Slots[i]
		}
	}
	return nil
}

// Assign devolve o slot do personagem id travado pela thread que chama,
// carregando os dados do arquivo se ele não estava no pool. Se outra
// thread travou o slot, espera; com dontWait, devolve o slot sem travar
// e o segura (Sticky + 1). Devolve nil se não há slot livre.
//
// Um personagem novo toma o primeiro slot vazio; sem nenhum, o primeiro
// que ninguém segura, trava nem mudou; sem nenhum, o primeiro que ninguém
// segura nem trava (os dados dele são gravados antes).
//
// origin: AssignPlayerPoolSlot @0x080a8100 (crplayer.c)
func (p *Pool) Assign(id uint32, dontWait bool) *Data {
	if id == 0 {
		p.errorf("AssignPlayerPoolSlot: CharacterID ist Null.\n")
		return nil
	}
	p.printf(3, "Reserviere Slot f\xfcr Charakter %d.\n", int32(id))
	for {
		p.Mutex.Lock()
		d := p.Get(id)
		if d == nil {
			break // continua com o mutex
		}
		if d.Locked == 0 {
			d.Locked = p.Thread()
			p.Mutex.Unlock()
			return d
		}
		if dontWait {
			d.Sticky++
		}
		p.Mutex.Unlock()
		if dontWait {
			return d
		}
		p.Delay(0, 100)
	}
	d := p.claim(id)
	p.Mutex.Unlock()
	if d == nil {
		p.errorf("AssignPlayerPoolSlot: Kein Slot mehr frei.\n")
		return nil
	}
	p.printf(3, "Lade Daten f\xfcr Spieler %d.\n", int32(id))
	if !p.Storage.Exists(id) {
		p.Log.Log("game", fmt.Sprintf("Spieler %d loggt sich zum ersten Mal ein.\n", int32(id)))
	}
	if p.Storage.Load(d) {
		return d
	}
	d.CharacterID = 0
	d.Locked = 0
	return nil
}

// claim acha um slot para o personagem id e o deixa zerado e travado.
// Chamado com o mutex.
func (p *Pool) claim(id uint32) *Data {
	take := func(d *Data) *Data {
		*d = Data{CharacterID: id, Locked: p.Thread()}
		return d
	}
	for i := range p.Slots {
		if p.Slots[i].CharacterID == 0 {
			return take(&p.Slots[i])
		}
	}
	for i := range p.Slots {
		if d := &p.Slots[i]; d.Sticky == 0 && !d.Dirty && d.Locked == 0 {
			p.Free(d)
			return take(d)
		}
	}
	for i := range p.Slots {
		if d := &p.Slots[i]; d.Sticky == 0 && d.Locked == 0 {
			p.Free(d) // grava os dados mudados
			return take(d)
		}
	}
	return nil
}

// Attach trava o slot do personagem id, esperando se outra thread o
// travou (com dontWait, devolve nil). Devolve nil se ele não está no pool.
//
// origin: AttachPlayerPoolSlot(unsigned long, bool) @0x080a8410 (crplayer.c)
func (p *Pool) Attach(id uint32, dontWait bool) *Data {
	if id == 0 {
		p.errorf("AttachPlayerPoolSlot: CharacterID ist Null.\n")
		return nil
	}
	p.printf(3, "Attache Slot von Spieler %d.\n", int32(id))
	for {
		p.Mutex.Lock()
		d := p.Get(id)
		if d == nil {
			p.Mutex.Unlock()
			p.errorf("AttachPlayerPoolSlot: Daten des Charakters sind nicht vorhanden.\n")
			return nil
		}
		if d.Locked == 0 {
			d.Locked = p.Thread()
			p.Mutex.Unlock()
			return d
		}
		p.Mutex.Unlock()
		if dontWait {
			return nil
		}
		p.Delay(0, 100)
	}
}

// AttachSlot trava o slot d, esperando se outra thread o travou (com
// dontWait, desiste).
//
// origin: AttachPlayerPoolSlot(TPlayerData*, bool) @0x080a84e0 (crplayer.c)
func (p *Pool) AttachSlot(d *Data, dontWait bool) {
	if d == nil {
		p.errorf("AttachPlayerPoolSlot: Slot ist NULL.\n")
		return
	}
	p.printf(3, "Attache Slot von Spieler %d.\n", int32(d.CharacterID))
	for {
		p.Mutex.Lock()
		if d.Locked == 0 {
			d.Locked = p.Thread()
			p.Mutex.Unlock()
			return
		}
		p.Mutex.Unlock()
		if dontWait {
			return
		}
		p.Delay(0, 100)
	}
}

// IncreaseSticky segura o slot na memória.
//
// origin: IncreasePlayerPoolSlotSticky @0x080a8580 (crplayer.c)
func (p *Pool) IncreaseSticky(d *Data) {
	if d == nil {
		p.errorf("IncreasePlayerPoolSlotSticky: Slot ist NULL.\n")
		return
	}
	p.Mutex.Lock()
	d.Sticky++
	p.Mutex.Unlock()
}

// DecreaseSticky solta o slot.
//
// origin: DecreasePlayerPoolSlotSticky(TPlayerData*) @0x080a85d0 (crplayer.c)
func (p *Pool) DecreaseSticky(d *Data) {
	if d == nil {
		p.errorf("DecreasePlayerPoolSlotSticky: Slot ist NULL.\n")
		return
	}
	p.Mutex.Lock()
	d.Sticky--
	p.Mutex.Unlock()
}

// DecreaseStickyID solta o slot do personagem id.
//
// origin: DecreasePlayerPoolSlotSticky(unsigned long) @0x080a8620 (crplayer.c)
func (p *Pool) DecreaseStickyID(id uint32) {
	if id == 0 {
		p.errorf("DecreasePlayerPoolSlotSticky: CharacterID ist Null.\n")
		return
	}
	p.Mutex.Lock()
	if d := p.Get(id); d != nil {
		d.Sticky--
	} else {
		p.errorf("DecreasePlayerPoolSlotSticky: Slot von Spieler %d nicht gefunden.\n", int32(id))
	}
	p.Mutex.Unlock()
}

// Release destrava o slot travado pela thread que chama.
//
// origin: ReleasePlayerPoolSlot @0x080a8690 (crplayer.c)
func (p *Pool) Release(d *Data) {
	if d == nil {
		p.errorf("ReleasePlayerPoolSlot: Slot ist NULL.\n")
		return
	}
	p.printf(3, "Gebe Slot von Spieler %d frei.\n", int32(d.CharacterID))
	switch {
	case d.Locked == 0:
		p.errorf("ReleasePlayerPoolSlot: Slot ist nicht gesperrt.\n")
	case d.Locked != p.Thread():
		p.errorf("ReleasePlayerPoolSlot: Slot ist von einem anderen Thread gesperrt.\n")
	default:
		d.Locked = 0
	}
}

// SaveSlots grava os dados mudados dos personagens que saíram há pelo
// menos 15 minutos e que ninguém segura nem trava.
//
// origin: SavePlayerPoolSlots @0x080a8710 (crplayer.c)
func (p *Pool) SaveSlots() {
	p.printf(3, "Speichere alle Spielerdaten...\n")
	for i := range p.Slots {
		d := &p.Slots[i]
		if d.CharacterID == 0 || d.Sticky > 0 || d.Locked != 0 || !d.Dirty {
			continue
		}
		if d.LastLogoutTime > p.Now()-minIdle {
			continue
		}
		p.AttachSlot(d, true)
		if d.Locked != p.Thread() {
			continue
		}
		p.SaveSlot(d)
		p.Release(d)
	}
}

// Exit esvazia o pool no fim do jogo: espera cada slot ser destravado,
// entrega as cartas enquanto alguém o segura, e grava e esvazia o slot.
//
// origin: ExitPlayerPool @0x080a8860 (crplayer.c)
func (p *Pool) Exit() {
	for i := range p.Slots {
		d := &p.Slots[i]
		if d.CharacterID == 0 {
			continue
		}
		for d.Locked != 0 {
			p.printf(2, "Warte auf Freigabe von Slot %d...\n", i)
			p.Delay(1, 0)
		}
		for d.Sticky > 0 {
			p.Delay(1, 0)
			p.AttachSlot(d, false)
			p.SendMails(d)
			p.DecreaseSticky(d)
			p.Release(d)
		}
		p.AttachSlot(d, false)
		p.Free(d)
		p.Release(d)
	}
	p.printf(1, "Alle Spielerdaten gespeichert.\n")
}
