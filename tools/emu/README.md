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

## Como funciona
- **Carga:** os segmentos `PT_LOAD` são mapeados nos endereços originais (texto em `0x08048000`, dados e BSS com ~106 MB).
- **Imports:** cada entrada da GOT (156 imports da PLT) aponta para um *thunk*. Um hook intercepta o thunk e executa o stub Python correspondente em `tibiaemu/libc.py`. Import sem stub **falha com o nome dele**, sem retorno inventado.
- **Convenção:** cdecl do G++ 3.2 em i386. Argumentos na pilha; `this` é o primeiro argumento; referências são ponteiros; retorno em `EAX` (ou `EDX:EAX`). Struct retornada por valor recebe um ponteiro oculto como primeiro argumento.
- **Determinismo:** `time()`/`localtime()` usam o relógio e o fuso injetados; `rand()`/`srand()` usam a reimplementação do `random()` da glibc 2.3 (`tibiaemu/glibc.py`, conferida com a sequência conhecida da glibc). Nada lê o relógio, a rede ou o disco reais.
- **Inicializadores estáticos** (`_GLOBAL__I_*`) **não** rodam. `.data` vem com os valores do arquivo e o BSS zerado. Funções que dependem de objetos globais construídos em runtime precisam de preparação explícita.

## Cobertura atual
47 de 156 imports têm stub: memória, strings, `printf` e família, tempo, RNG, `strtol`, `__divdi3`, `new`/`delete` e mutexes (sem efeito, porque a emulação tem uma thread só). Sockets, arquivos, threads e iostream ainda não têm. Implemente quando uma função precisar e cubra com teste em `tests/`.

## Testes
```powershell
python -m unittest discover -s tools/emu/tests -t tools/emu
```
```powershell
go test ./tools/emu/...
```
Sem `TIBIA_GAME_BIN`, só rodam os testes que não precisam do binário (glibc e printf). É o que acontece no CI.
