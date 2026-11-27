# Testes de equivalência

Ver `specs/04-verification.md`.

| Pasta | Nível | Conteúdo |
|---|---|---|
| `differential/` | L2 | função Go vs função original executada emulada (`tools/emu`), com entradas geradas |
| `replay/` | L3 | sessões de cliente gravadas contra o binário original (`tools/recorder`) e reproduzidas contra o servidor Go |
| `fixtures/` | — | mundo sintético e determinístico. **Nunca** usar dados reais de `usr/`, `save/` ou `log/` (constituição P7) |

## Suíte diferencial em paralelo

Cada teste de `differential/` abre o próprio processo do emulador (`emuclient.StartFromEnv`) e chama `t.Parallel()`, então a suíte roda até `GOMAXPROCS` testes ao mesmo tempo (`-parallel N` muda o limite). Um teste novo tem de seguir a mesma regra: um emulador só dele e nenhuma variável de pacote que mude. Numa máquina de 12 núcleos, a suíte completa caiu de cerca de 28 min para 6 min; o teste mais lento (`TestHouseCleanupAgainstOriginal`, cerca de 6 min) é o limite.

```sh
TIBIA_GAME_BIN=<caminho do bin/game> go test ./test/differential/ -count=1 -timeout 90m
```
