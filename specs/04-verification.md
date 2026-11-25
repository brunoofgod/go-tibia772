# 04 — Verificação

Base: [ADR-002](decisions/ADR-002-nivel-de-fidelidade.md). Com Go, a única prova é **comportamental**: mesmas entradas, mesmas saídas observáveis.

## Estados (coluna `status` de `inventory/tracking.csv`)

```
todo → analyzed → named → ported → verified
                                     ▲
                            L1 + (L2 ou L3)
```

| Estado | Significado | Evidência exigida |
|---|---|---|
| `todo` | não iniciado | — |
| `analyzed` | sabemos o que a função faz | resumo em linguagem de domínio na spec do módulo: entradas, saídas, efeitos, quirks |
| `named` | destino Go decidido | `mapping`, `go_package` e `go_symbol` preenchidos; revisado contra as convenções do [ADR-005](decisions/ADR-005-nomes-e-rastreabilidade.md) |
| `ported` | código Go escrito | compila; tem o comentário `origin:` |
| `verified` | equivalência provada | L1 **e** pelo menos um entre L2/L3 cobrindo a função |
| *(drop)* | sem equivalente | `mapping = drop` com justificativa; vai direto para `verified` após L1 |

## L1: revisão (sempre)
- [ ] Todos os caminhos do CFG original estão representados no Go, ou a ausência está justificada
- [ ] Constantes, strings e mensagens de log idênticas
- [ ] Mesma ordem de efeitos observáveis (eventos/pacotes, escrita em arquivo)
- [ ] Inteiros com o mesmo tamanho e sinal do original
- [ ] Nenhuma "melhoria" (P2); quirks preservados e marcados

## L2: diferencial de função (preferido para lógica pura)
Para fórmulas, parsers, crypto, utilitários e regras de domínio sem I/O:
1. `tools/emu` carrega o `bin/game` no Unicorn e chama a função pelo endereço.
2. As entradas são geradas (property-based, `testing/quick` ou `rapid`) e serializadas na estrutura original usando os layouts de `gen_layouts.py`.
3. A mesma entrada vai para a função Go. As saídas e a memória afetada precisam ser iguais.
4. Mínimo de 10.000 casos por função, mais os casos de borda (0, máximos, negativos).

Fica em `test/differential/<pacote>_test.go`.

## L3: replay de sistema
Para o que depende de estado do mundo, rede e tempo:
1. Mundo sintético e determinístico (`test/fixtures/`), com seed de RNG fixa e `Clock` injetado.
2. Uma sessão do cliente é gravada contra o **original** pelo `tools/recorder`.
3. A sessão é reproduzida contra o **servidor Go**, tick a tick.
4. Compara-se: pacotes enviados a cada cliente (bytes decifrados), arquivos salvos e linhas de log.
5. Cenários mínimos: login/logout, andar, empurrar, mover item, usar item, combate corpo a corpo e à distância, magia e runa, PK/skull, morte, NPC trade, chat e canais, casa, save/load.

Fica em `test/replay/`.

## Mutação: o teste do próprio teste
Um L2 que passa só prova algo se falharia diante de um erro. Depois de cada fatia:
1. **Lista:** escreva as mutações num JSON, cada uma `[arquivo, trecho, troca]`: um limite trocado (`<` por `<=`), um ramo desligado, uma constante mudada, uma linha removida.
2. **Rodada:** `python tools/mutate/run.py <mutações.json> <padrão -run>` aplica cada uma numa cópia do repositório (`git worktree` em `../tibia-go-mut/wN`, uma por núcleo), roda o teste no modo curto e restaura. A pasta de trabalho nunca é tocada.
3. **Escapes:** as não detectadas vão para `<mutações>.surv.json`. Rode de novo com `--full`; as que ainda escaparem ou são equivalentes (anote o porquê na spec) ou mostram um gerador fraco, a ser reforçado.
4. **Spec:** registre "N de N não equivalentes detectadas" e as equivalentes na tabela de verificação do módulo.

## Definição de pronto
- **Pacote Go:** todas as funções originais mapeadas para ele estão `verified`, e o pacote tem pelo menos um cenário L3 ou L2.
- **Projeto:** critérios S1–S6 de [01-product-spec](01-product-spec.md#critérios-de-sucesso).
