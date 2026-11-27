# Testes de equivalência

Ver `specs/04-verification.md`.

| Pasta | Nível | Conteúdo |
|---|---|---|
| `differential/` | L2 | função Go vs função original executada emulada (`tools/emu`), com entradas geradas |
| `replay/` | L3 | sessões de cliente gravadas contra o binário original (`tools/recorder`) e reproduzidas contra o servidor Go |
| `fixtures/` | — | mundo sintético e determinístico. **Nunca** usar dados reais de `usr/`, `save/` ou `log/` (constituição P7) |

## Suíte diferencial em paralelo

Cada teste de `differential/` abre o próprio processo do emulador (`emuclient.StartFromEnv`) e chama `t.Parallel()`, então a suíte roda até `GOMAXPROCS` testes ao mesmo tempo (`-parallel N` muda o limite). Um teste novo tem de seguir a mesma regra: um emulador só dele e nenhuma variável de pacote que mude. Os testes mais longos (`TestHouseCleanup`, `TestPlayerPool`, `TestPatchSector`, `TestSectorFiles`, `TestHouseRents`, `TestObjectTypes`, `TestMapObjectStore`) ainda dividem os seus mundos em pedaços paralelos com `inShards` (`shard_test.go`): cada pedaço tem o próprio emulador e o próprio gerador (semente + número do pedaço) e recebe o índice global dos mundos; os totais conferidos no fim (erros de carga, trocas de setor) são somados depois de todos os pedaços.

Numa máquina de 6 núcleos (12 lógicos), a suíte completa caiu de cerca de 28 min para menos de 5 min (293 s). É o limite da CPU: o trabalho em sequência soma cerca de 1.670 s, ou ~280 s em 6 núcleos. Para ir além, só com menos casos ou um emulador mais rápido.

```sh
TIBIA_GAME_BIN=<caminho do bin/game> go test ./test/differential/ -count=1 -timeout 90m
```
