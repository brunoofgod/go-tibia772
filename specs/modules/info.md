# Módulo original: `info.c` (informações sobre objetos e criaturas)

- **Status da spec:** em andamento, **47 funções**. O módulo responde perguntas do jogo sobre objetos (nome, peso, onde estão, quantos há), dinheiro, campos livres para criaturas e direitos dos jogadores. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Objetos, peso e dinheiro** | `GetName`, `GetInfo`, `GetWeight`, `GetRowWeight`, `GetCompleteWeight`, `GetObjectCreatureID`, `GetObjectBodyPosition`, `GetObjectRNum`, `GetLiquidName`, `GetLiquidColor`, `ObjectDistance`, `GetTopObject`, `CountObjectsInContainer`, `CountObjects` (×2), `CountMoney`, `CalculateChange`, `GetHeight` | **feita** (2026-11-25) |
| 2. Inventário e acesso | `GetBodyContainer`, `GetBodyObject`, `GetContainer`, `GetObject`, `GetRowObject`, `GetInventoryObject`, `CountInventoryObjects`, `CountInventoryMoney`, `GetInventoryWeight`, `ObjectInRange`, `ObjectAccessible` | a fazer; depende de criaturas (`TCreature`) |
| 3. Campos e movimento | `JumpPossible`, `FieldPossible`, `SearchFreeField`, `SearchLoginField`, `SearchSpawnField`, `SearchFlightField`, `SearchSummonField`, `ThrowPossible`, `GetCreatureLight` | a fazer; depende de criaturas |
| 4. Direitos | `CheckRight`, `CheckBanishmentRight`, `GetBanishmentReason` | a fazer; depende do `TPlayer` |

- **Destinos Go:** [`internal/game/domain/objectinfo`](../../internal/game/domain/objectinfo): `Info` (as consultas sobre o `world.Store` e o catálogo).
- **Prova:** [`test/differential/objectinfo_test.go`](../../test/differential/objectinfo_test.go).

## 1. Fatia 1: objetos, peso e dinheiro

| Original | Go | O que faz |
|---|---|---|
| `GetName` | `Info.Name` | nome do tipo (no plural pela quantidade de um cumulativo), com " of " e o líquido de um recipiente ou de uma poça; de uma criatura, o nome dela (`GetCreature`, injetado), cortado em 49 bytes |
| `GetInfo` | `Info.Description` | a descrição do tipo |
| `GetWeight(obj, count)` | `Info.Weight` | peso do tipo × quantidade (só num cumulativo; −1 = o `Amount`) |
| `GetRowWeight` / `GetCompleteWeight` | `Info.RowWeight` / `CompleteWeight` | o peso de uma lista / de um objeto, com o que há dentro de containers e baús |
| `GetObjectCreatureID` | `Info.CreatureID` | quem carrega o objeto (0 no chão) |
| `GetObjectBodyPosition` | `Info.BodyPosition` | a posição do corpo (1–10) onde o objeto está (0 no chão) |
| `GetObjectRNum` | `Info.RNum` | a posição do objeto no container |
| `GetLiquidName` / `GetLiquidColor` | `Info.LiquidName` / `LiquidColor` | os 13 líquidos (nothing, water, wine, beer, mud, blood, slime, oil, urine, milk, manafluid, lifefluid, lemonade) |
| `ObjectDistance` | `Info.Distance` | a maior das diferenças em x e y; 2³¹−1 em andares diferentes ou sem os objetos |
| `GetTopObject(x, y, z, move)` | `Info.TopObject` | o primeiro objeto que não é chão (`BANK`, `CLIP`, `BOTTOM`, `TOP`) nem, com `move`, criatura |
| `CountObjectsInContainer` | `Info.CountInContainer` | os objetos direto no container |
| `CountObjects(obj)` | `Info.CountAll` | o objeto e tudo dentro dele |
| `CountObjects(first, type, value)` | `Info.Count` | quantos do tipo há na lista e dentro dos containers, só com o líquido ou o número de chave `value` |
| `CountMoney` | `Info.Money` | o dinheiro da lista e dos containers (1, 100 e 10.000 pelas moedas `MONEY_ONE`, `MONEY_HUNDRED`, `MONEY_TENTHOUSAND`) |
| `CalculateChange(amount, &1, &100, &10000)` | `Info.Change` | quantas moedas de cada usar; negativo é troco |
| `GetHeight` | `Info.Height` | a soma de `ELEVATION` dos objetos com `HEIGHT` |

### Quirks preservados
| Quirk | Onde |
|---|---|
| Os corpos 2904, 3458, 3510 e 4311 não se levam, mas pesam 19.500, 50.000, 22.800 e 80.000; qualquer outro que não se leva pesa 0 com erro | `GetWeight` |
| O último objeto do campo é o de cima, mesmo que seja chão | `GetTopObject` |
| Dentro dos containers, a contagem por líquido ou chave usa `value` 0, não o pedido | `CountObjects(first, type, value)` |
| Um container que é do tipo procurado conta ele e o que tem dentro | `CountObjects(first, type, value)` |
| `CountObjects(obj)` só desce em containers (não em baús), ao contrário dos pesos | `CountObjects(obj)` |
| Com moedas pequenas que não cobrem o resto, usa uma moeda a mais da maior e devolve troco nas menores; com poucas moedas da maior, usa todas e cobre o resto com as menores | `CalculateChange` |
| `GetName` não confere se o objeto existe | `GetName` |

### Não reproduzido
- **Nomes longos:** um nome com 50 bytes ou mais, ou com " of " e o líquido, estoura o buffer de `GetName`.

### Emulador
- **`GetCreature(Object)`:** stub que devolve o `TCreature` montado na memória (o nome em +0x214), ou NULL.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| INF-1 | **50 mundos com 200 consultas** (10.000). Campos com chão, tapetes, poças com líquido, pilhas com altura, arcos, moedas de três valores, recipientes com líquido, chaves com número, sacolas e baús aninhados, corpos de peso fixo e criaturas (com e sem `TCreature`, uma com nome longo) com coisas no corpo. Cada função com objetos postos, NONE, inexistentes e containers do mapa, contagens por tipo, líquido e chave, listas de campos, e o troco com valores aleatórios, exatos e nas fronteiras de cada moeda. Compara o retorno, as saídas por referência, os logs e os prints, e o mapa no fim | L2 | pass |
| Cobertura | 97,9%: faltam um objeto fora do container dele, andares diferentes (o mapa sintético só tem o andar 7) e o erro "Fehlerhafte Berechnung", que a conta do troco nunca dispara | L2 | pass |
| Mutação | 31 mutações: o corte do nome, os dois líquidos e o " of ", o plural, os pesos fixos, cumulativo, `count` −1, container e baú, a subida até o mapa e até o corpo, as cores e os nomes dos líquidos, a distância, o último objeto e as flags do topo, `move`, a contagem recursiva (o `value` 0, líquido, chave, cumulativo), as moedas e os containers do dinheiro, cada comparação do troco e a altura. **29 de 29 não equivalentes detectadas**; 6 só depois de reforçar o gerador (contagem negativa e o troco nas fronteiras). Equivalentes: com moedas de 10.000 ou de 100 exatamente iguais ao quociente, `<` e `<=` dão o mesmo resto | L2 | pass |
