# tools/emu: emulador de funções do `bin/game` original

Executa **uma função original isolada** do binário de 2006 (ELF i386) no [Unicorn](https://www.unicorn-engine.org/), com entradas controladas, para comparar com a versão Go. É o oráculo dos testes **L2** (`specs/04-verification.md`).

```
teste Go ──JSON──► emu.py serve ──► Unicorn (i386) ──► bin/game original
 (emuclient)        (Python)          stubs de libc determinísticos
```

## Instalação
```powershell
pip install -r tools/emu/requirements.txt
```
O binário original **nunca** entra no repositório. Aponte para a cópia local do tarball:
```powershell
$env:TIBIA_GAME_BIN = "D:\Projetos\Decompilation\tibia-game.tarball\bin\game"
```

## Uso

Chamar uma função pela CLI (nome do DWARF, símbolo mangled ou `0x…`):
```powershell
python tools/emu/emu.py call GetRealTime --now 2006-05-18T15:25:00 --arg out:i32 --arg out:i32
```
Ver quais imports já têm stub:
```powershell
python tools/emu/emu.py imports
```
Num teste Go:
```go
c := emuclient.StartFromEnv(t) // pula o teste sem TIBIA_GAME_BIN
c.SetTime(time.Date(2006, 5, 18, 15, 25, 0, 0, time.UTC), 0)
r, err := c.Call("GetRealTime", emuclient.Out("i32"), emuclient.Out("i32"))
// r.OutInt(0) == 15, r.OutInt(1) == 25
```

Argumentos: inteiros literais, ou `Out("i32"|"u32"|"i16"|"u16"|"i8"|"u8")` (ponteiro de saída, ex.: `int&`), `Str(s)` (string C), `Buf(n)` e `Bytes(b)` (buffers cujo conteúdo final volta em `Outs`).

Mais recursos do resultado:
- `Result.Args`: os valores realmente passados, inclusive os endereços alocados. Serve para converter um ponteiro devolvido em índice: `int(r.EAX - r.Args[1])`.
- `CallString(fn, …)`: para funções que devolvem `char*`; `Result.RetStr` traz o texto (ou `nil` para `NULL`).
- `Result.Errors()`: as mensagens que o original mandou para o seu `error()` (o log de erros), já formatadas.

Textos são **Latin-1**: cada byte vai como um caractere U+0000–U+00FF no JSON, e o servidor lê e escreve UTF-8 explicitamente. Sem isso, o Python no Windows leria stdin como cp1252 e corromperia `ä`, `ü` etc.

### Exceções C++, callbacks e sistema operacional falso
- **QueryManager falso** (`tibiaemu/querymanager.py`): a conexão com o banco (`TQueryManagerConnection`) é substituída por stubs. Cada chamada sai no stream `qm` da saída, em JSON e com os argumentos decodificados; o resultado de cada método vem de `Client.QMSet`. Por enquanto existem `insertHouses`, `getHouseOwners`, `loadPlayers` e os 12 métodos de leilões, transferências e despejos de casas (que devolvem as linhas de `Client.QMData`); `QMSet({"connect": 1})` faz a conexão falhar. Acrescente os métodos conforme os módulos precisarem.
- **Stubs de módulos não portados** (`tibiaemu/gamestubs.py`, `Client.Stub`): `KickGuests`, `CheckRight` (por jogador com `QMData({"CheckRight": ["id:direito", …]})`), `UseObjects`, `Change`, `Create`, `SendMails`, `DelayThread`, `Move`, `GraphicalEffect`, `TFindCreatures` (os IDs de `QMData`), `GetPlayer` (o `TPlayer` de cada ID) `GetCreature(Object)` (o `TCreature` de cada objeto), `TPlayer::CheckState`, `SendPlayerData`, `SendPlayerSkills`, `SendMessage` (com o texto já formatado), `AnnounceChangedCreature` e `TCombat::CheckCombatValues` registram cada chamada no stream `call`, e o resultado vem de `Client.QMSet`. `UseObjects` e `Create` com resultado diferente de 0 lançam `RESULT`; `Create` devolve `Object` por valor (desempilha o ponteiro de retorno). Cada `DelayThread` aplica a próxima lista de escritas `[endereço, valor]` de `QMData({"DelayThread": …})`, para simular outra thread soltando um slot. Para os skills (`crskill.c`): `GetCreature(unsigned long)` (`QMData({"GetCreatureID": {id: endereço}})`), `TCreature::Damage` (registra), `GetFirstObject`, `Object::getNextObject`, `Object::getObjectType`, `ObjectType::getFlag` e `getAttribute` (objetos falsos: `"FirstObject": {"x,y,z": objeto}` e `"Objects": {objeto: [próximo, [flags], {atributo: valor}]}`; o tipo falso é o próprio objeto, e os três primeiros devolvem por valor), `IsProtectionZone` (`"ProtectionZone": ["x,y,z", …]`), `TPlayer::GetActiveProfession` (`"Profession": {jogador: profissão}`), `NotifyAllCreatures` (registra) e `vector<TSkillData>::operator()` (lê o endereço de um arranjo de `TSkillData` no lugar do vetor). Para a lista de jogadores (`crplayer.c`): `SendCloseRequest`, `SendBuddyData`, `SendBuddyStatus`, `SendTalk` (texto e número) e `PlayerlistOrder` registram a chamada; `GetDynamicString` devolve uma cópia de `QMData({"DynamicString": {id: texto}})`. Para o `TPlayer`: `TCreature::BlockLogout`, `IsInvitedToParty` (`"Invited": ["guest:host", …]`), `IncrementNewbiesOnline` e `print` (no lugar do original, registra `{"level", "text"}` em vez de escrever no stdout) registram a chamada. `SendPlayerState` e `DecrementNewbiesOnline` também. Para VIPs e ataques: `TConnection::KnownCreature` (`"Known": {"conn:id": n}`), `SendCreatureSkull`, `PunishmentOrder`, `AddBuddyOrder`, `RemoveBuddyOrder`, `SendResult` e `SendCloseContainer`. Para o inventário e as trocas: `CheckInventoryPlace` (lança o `RESULT`), `SendSetInventory` e `SendCloseTrade`; `Create`, `Move` e `CheckInventoryPlace` aceitam um resultado por chamada (`"CreateSeq"`, `"MoveSeq"`, `"CheckInventoryPlaceSeq"`, listas consumidas na ordem), e `Create` devolve os objetos de `"CreateRet"`. Para o ciclo de vida do jogador: `TCreature::SetInCrList`, `Death`, `ToDoClear`, `ToDoWait`, `ToDoAttack` e `ToDoStart` (estes dois lançam o próximo de `"ToDoAttackSeq"` e `"ToDoStartSeq"`), `TCombat::StopAttack` e `DistributeExperiencePoints`, `TConnection::EnterGame`, `GetIPAddress` (devolve uma cópia de `"IP": {conexão: texto}`) e `Die`, `IsInvited` (`"HouseInvited": ["casa:ID"]`), `IncrementPlayersOnline`, `DecrementPlayersOnline`, `LeaveAllChannels`, `SendFinishRequest`, `DeleteGamemasterRequest`, `SendInitGame`, `SendRights`, `SendFullScreen`, `SendBodyInventory` e `SendAmbiente` registram a chamada. Para as estatísticas de mortes: `KillStatisticsOrder` (os nomes e as duas contagens). Para a criatura: `TConnection::Logout`, `LagDetected` e `GameEnding` (o próximo de `"LagDetectedSeq"` e `"GameEndingSeq"`), `TPlayer::ClearPlayerkillingMarks`, `TCreature::Execute` e o `delete` de `TCreature` (`_ZN9TCreatureD0Ev`, que também tira a criatura de `CreatureList`). Para o login e o logout: `TCreature::SetOnMap` (lança o próximo de `"SetOnMapSeq"`), `NotifyChangeInventory`, o destrutor de `TCreature` (`_ZN9TCreatureD2Ev`), `SendOutfit`, `LogoutOrder`, `LeaveParty`, `GraphicalEffect(int, int, int, int)` e `GetExitPosition` (`"ExitPosition": {casa: [x, y, z]}`); a libc tem `strftime` (locale C) e o `tm_zone` de `localtime`. Para a morte: `CreatePool` (`"CreatePoolSeq"`), `Delete` (`"DeleteSeq"`), `GetBodyObject` (`"BodyObject": {"id:pos": objeto}`), `random` (`"RandomSeq"`), `TPlayer::SaveInventory` e `TCreature::DelOnMap`; `Change` lança o próximo de `"ChangeSeq"`. Para o dano: `SendMarkCreature`, `TCreature::GetMaster` (`"Master": {endereço: ID}`), `DamageStimulus`, `TPlayer::RecordAttack`, `IsAttackJustified` (`"Justified": ["endereço:vítima"]`), `RecordMurder`, `TCombat::GetArmorStrength` (`"ArmorSeq"`), `AddDamageToCombatList`, `GetMostDangerousAttacker` (`"DangerousSeq"`), `Change(Object, ObjectType, …)` (`"ChangeTypeSeq"`), `TextualEffect` e `CharacterDeathOrder`. Para as invasões: `CreateMonster` (`"CreateMonsterSeq"`), `GetBodyContainer` (`"BodyContainer"`), `CreateAtCreature` (`"CreateAtSeq"`, `"CreateAtRet"`) e `BroadcastMessage`; para `InitCr`, `LoadRaces` e `LoadMonsterRaids` (lançam o próximo de `"…Seq"`), `InitPlayer`, `ExitPlayer`, `InitNonplayer`, `ExitNonplayer` e `WriteKillStatistics`. O `random` põe o valor sorteado na faixa (`min + v % (max − min + 1)`). Para os anúncios (operate.c): os envios (`SendMoveCreature`, `SendCreature*`, `Send*Field`, `Send*InContainer`, `SendDeleteInventory`, `SendGraphicalEffect`, `SendTextualEffect`, `SendMissileEffect`, `SendContainer`), `TConnection::IsVisible` (registra; com `"VisibleSeed": s`, vê o campo se `(conexão + 31x + 17y + 7z + s) % 4 != 0`), `TPlayer::InspectTrade` (`"Trade": {endereço: objeto}`), `TPlayer::RejectTrade` e `TCreature::CreatureMoveStimulus`. Para as verificações: `TCreature::MovePossible` (registra; devolve o próximo de `"MovePossibleSeq"`, sem lista 1) e `TCreature::IsPeaceful` (`"Peaceful": [endereço]`). Para as operações sobre os objetos: os eventos de moveuse.c (`MovementEvent`, `CollisionEvent`, `SeparationEvent`: registram os objetos e lançam o próximo de `"<nome>Seq"`) e os avisos `TCreature::NotifyCreate`, `NotifyDelete`, `NotifyGo` e `NotifyTurn`. Para o combate: `SendClearTarget`, `TPlayer::GetEffectiveProfession` (`"EffProfession": {endereço: vocação}`), `GetActivePromotion` (`"Promotion": [endereço]`) e `GetPartyLeader` (`"PartyLeader": {endereço: ID}`).
- **`Log`/`InitLog`** (`writer.c`): o `Log(arquivo, …)` vai para o stream `log:<arquivo>`, e o `InitLog` não faz nada.
- **Exceções:** `__cxa_throw` desempilha como o libgcc (`tibiaemu/unwind.py`): procura o `catch` pelas regras de CFI do `.eh_frame` e pelas LSDA do `.gcc_except_table`, roda as limpezas (destrutores) no caminho e entra no `catch`. `_Unwind_Resume`, `__cxa_begin_catch`, `__cxa_end_catch` e `__cxa_rethrow` têm stub. Os tipos casam pelo typeinfo exato (`char*` casa com `const char*`), e `catch(...)` casa com tudo. Sem `catch` no original, a chamada externa faz o papel do `catch` de quem chamaria a função no jogo: as limpezas rodam e `Result.Thrown` traz o tipo (`_ZTIPKc` = `const char*`) e o texto (`ThrownText()`); para `int` e `RESULT` (`_ZTI6RESULT`), o valor em texto.
- **`exit()`:** volta em `Result.Exit`.
- **Objetos persistentes:** `Alloc(size, data)` reserva memória que sobrevive entre chamadas (ex.: um `TReadBuffer` usado por várias operações); `Read(addr, n)` lê de volta.
- **Callbacks:** `Callback(n, cstr…)` cria um ponteiro de função. As chamadas a ele (inclusive por funções instaladas antes, como `SetPrintFunction`) voltam em `Result.Callbacks`.
- **FakeOS:** `OS(map)` configura arquivos, diretórios e falhas (`stat_errno`, `fclose_errno`, `fork_result`…), e `OSGet()` devolve o que o original fez (arquivos gravados, bytes escritos com `write`, argv de `execlp`). Implementa `__xstat`, `fopen`/`fprintf`/`fclose`, `opendir`/`readdir`/`closedir`, `pipe`, `fork`, `write`, `close`, `dup2` e `execlp`, tudo em memória.

### Funções internas substituídas
`Machine.override(fn, stub)` troca uma função **do próprio binário** por um stub Python, com o mesmo contrato dos stubs de import. Por padrão, `error(char*, ...)` (`_Z5errorPcz`, que no original grava o log) é substituída por um stub que formata e captura a mensagem no stream `"error"`. Assim os testes comparam o texto exato do log sem precisar de arquivos.

## Como funciona
- **Carga:** os segmentos `PT_LOAD` são mapeados nos endereços originais (texto em `0x08048000`, dados e BSS com ~106 MB).
- **x87:** cada chamada começa com a palavra de controle do x87 em 0x37F, como um processo Linux (precisão estendida, arredondamento ao mais próximo). O Unicorn começa com 0, que é precisão simples e arredondaria as contas de ponto flutuante do original para float.
- **Imports:** cada entrada da GOT (156 imports da PLT) aponta para um *thunk*. Um hook intercepta o thunk e executa o stub Python correspondente em `tibiaemu/libc.py`. O `std::ifstream` mínimo da libstdc++ (para ler inteiros, como em `LoadConversionList`) fica em `tibiaemu/libstdcxx.py`. O op `noop` (`Client.Noop`) troca uma função interna por uma vazia, e `Client.MaxInstructions` aumenta o limite de instruções por chamada. Import sem stub **falha com o nome dele**, sem retorno inventado.
- **Convenção:** cdecl do G++ 3.2 em i386. Argumentos na pilha; `this` é o primeiro argumento; referências são ponteiros; retorno em `EAX` (ou `EDX:EAX`). Struct retornada por valor recebe um ponteiro oculto como primeiro argumento.
- **Determinismo:** `time()`/`localtime()` usam o relógio e o fuso injetados; `rand()`/`srand()` usam a reimplementação do `random()` da glibc 2.3 (`tibiaemu/glibc.py`, conferida com a sequência conhecida da glibc). Nada lê o relógio, a rede ou o disco reais.
- **Inicializadores estáticos** (`_GLOBAL__I_*`) **não** rodam. `.data` vem com os valores do arquivo e o BSS zerado. Funções que dependem de objetos globais construídos em runtime precisam de preparação explícita.

## Cobertura atual
64 de 156 imports têm stub: memória, strings, `printf` e família, tempo, RNG, `strtol`, `__divdi3`, `new`/`delete`, mutexes (sem efeito, porque a emulação tem uma thread só), exceções C++ e o FakeOS (arquivos com `fopen`/`getc`/`ungetc`/`fprintf`, diretórios, processos, `getenv`, `strerror` com os textos da glibc). Sockets, threads e iostream ainda não têm. Implemente quando uma função precisar e cubra com teste em `tests/`.

## Testes
```powershell
python -m unittest discover -s tools/emu/tests -t tools/emu
```
```powershell
go test ./tools/emu/...
```
Sem `TIBIA_GAME_BIN`, só rodam os testes que não precisam do binário (glibc e printf). É o que acontece no CI.
- **`rename`** no FakeOS: move o arquivo; `OS({"rename_errno": n})` força a falha.
