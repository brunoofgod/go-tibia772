# tools/mutate

Mutação em paralelo para os testes diferenciais (ver [specs/04-verification.md](../../specs/04-verification.md#mutação-o-teste-do-próprio-teste)).

```
TIBIA_GAME_BIN=…/bin/game python tools/mutate/run.py muts.json TestHouseRents [--full] [--workers N] [--timeout 3m]
```

- **Mutações:** `muts.json` é uma lista de `[arquivo, trecho, troca]` (trecho trocado na primeira ocorrência).
- **Cópias:** uma por worker em `../tibia-go-mut/wN` (`git worktree`), sincronizadas a cada rodada com a pasta de trabalho, inclusive o que não foi commitado. Para tirá-las: `git worktree remove --force ../tibia-go-mut/wN`.
- **Workers:** por padrão, metade dos núcleos lógicos menos um. Cada worker roda um emulador e um `go test`, ambos de um núcleo só.
- **Timeout:** `--timeout` é o `go test -timeout` de cada mutação (padrão 60m). Uma mutação que deixa o Go num laço sem fim estoura o tempo e conta como detectada (o motivo é o `test timed out`); com um teste de segundos, 3m basta e a rodada não empaca.
- **Parada antecipada:** o runner põe `TIBIA_FAILFAST=1` (e `go test -failfast`): o primeiro pedaço de um teste em `inShards` que falha para os outros na próxima chamada ao emulador. Um mutante detectado custa segundos, não a rodada inteira; só os que escapam rodam tudo.
- **Emulador que não sobe:** com `TIBIA_MUT_STRICT=1` (também do runner), um emulador indisponível é erro marcado, não um teste pulado (que contaria como "não detectada"); o runner tenta de novo até 3 vezes e, se não der, a mutação sai como `ERRO` (e vai para o `.surv.json`).
- **Saída:** uma linha por mutação, com o tempo e o primeiro motivo da falha quando detectada, e `muts.surv.json` com as que escaparam.
