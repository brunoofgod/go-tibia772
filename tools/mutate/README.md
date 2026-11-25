# tools/mutate

Mutação em paralelo para os testes diferenciais (ver [specs/04-verification.md](../../specs/04-verification.md#mutação-o-teste-do-próprio-teste)).

```
TIBIA_GAME_BIN=…/bin/game python tools/mutate/run.py muts.json TestHouseRents [--full] [--workers N]
```

- **Mutações:** `muts.json` é uma lista de `[arquivo, trecho, troca]` (trecho trocado na primeira ocorrência).
- **Cópias:** uma por worker em `../tibia-go-mut/wN` (`git worktree`), sincronizadas a cada rodada com a pasta de trabalho, inclusive o que não foi commitado. Para tirá-las: `git worktree remove --force ../tibia-go-mut/wN`.
- **Workers:** por padrão, metade dos núcleos lógicos menos um. Cada worker roda um emulador e um `go test`, ambos de um núcleo só.
- **Saída:** uma linha por mutação, com o primeiro motivo da falha quando detectada, e `muts.surv.json` com as que escaparam.
