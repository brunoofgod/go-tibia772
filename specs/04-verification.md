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
Um L2 que passa só prova algo se falharia diante de um erro. A mutação estraga o Go de propósito, uma coisa pequena por vez, e confere que o teste percebe: se o teste passa com o código estragado, ele está cego ali (por exemplo, apagar uma fala da fila só aparece depois da limpeza da tabela de strings, que o teste não olhava). Na prática ela acha mais buracos no **teste** do que erros no **Go**, e é isso que protege as mudanças futuras. Depois de cada fatia (veja a [política de custo](#política-de-custo-por-fatia)):
1. **Lista:** cerca de **20 mutações nos pontos de decisão** da fatia, num JSON, cada uma `[arquivo, trecho, troca]`: um limite trocado (`<` por `<=`), um ramo desligado, uma constante que decide algo, uma chamada ou linha removida, um campo trocado. Não é preciso mutar cada constante nem cada linha: escolha onde um erro mudaria o comportamento.
2. **Rodada:** `python tools/mutate/run.py <mutações.json> <padrão -run> --full` aplica cada uma numa cópia do repositório (`git worktree` em `../tibia-go-mut/wN`, uma por núcleo), roda o teste e restaura. A pasta de trabalho nunca é tocada. Mutantes que não compilam saem como `NÃO COMPILA` e não contam.
3. **Escapes:** as não detectadas vão para `<mutações>.surv.json`. Para cada uma, decida em poucos minutos: é **equivalente** (não muda nada observável: anote o porquê) ou **não detectada** (anote o que faltaria no teste). Reforce o teste só quando o reforço for barato e óbvio; **não persiga cada sobrevivente**.
4. **Spec:** registre "N de M detectadas", as equivalentes e as não detectadas na tabela de verificação do módulo.

## Política de custo por fatia
Leia antes de começar cada fatia. O que custa tempo e tokens é ler o asm, depurar o mundo do teste e perseguir sobreviventes da mutação; esperar testes em segundo plano é barato.

| Etapa | Quando | Por quê |
|---|---|---|
| L2 da fatia (cobertura das funções novas perto de 100%) | sempre | é a prova de que o Go faz o que o original faz |
| Mutação enxuta (~20 mutantes, sem perseguir sobreviventes) | sempre | confere que o L2 não está cego nos pontos de decisão; o resto vira "não detectado" na spec |
| Suíte completa (`go test ./... -count=1`, em segundo plano) | sempre, antes do commit | cada fatia mexe em coisas compartilhadas (stubs do emulador, tipos de teste, mundos), e uma quebra em outro módulo é mais cara de achar depois |
| `gofmt -l` e `go vet ./...` | sempre, antes do commit | baratos, e o CI do GitHub falha sem eles |
| CI Linux local (`make ci` no WSL) | **não**, por fatia | o GitHub roda o mesmo `make ci` a cada push; basta olhar o resultado (`gh run list --limit 3`) no começo da fatia seguinte e corrigir se falhou |

## Definição de pronto
- **Pacote Go:** todas as funções originais mapeadas para ele estão `verified`, e o pacote tem pelo menos um cenário L3 ou L2.
- **Projeto:** critérios S1–S6 de [01-product-spec](01-product-spec.md#critérios-de-sucesso).
