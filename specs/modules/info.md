# Módulo original: `info.c` (informações sobre objetos e criaturas)

- **Status da spec:** **completa**, **47 funções**, todas `verified`. O módulo responde perguntas do jogo sobre objetos (nome, peso, onde estão, quantos há), dinheiro, campos livres para criaturas e direitos dos jogadores. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Objetos, peso e dinheiro** | `GetName`, `GetInfo`, `GetWeight`, `GetRowWeight`, `GetCompleteWeight`, `GetObjectCreatureID`, `GetObjectBodyPosition`, `GetObjectRNum`, `GetLiquidName`, `GetLiquidColor`, `ObjectDistance`, `GetTopObject`, `CountObjectsInContainer`, `CountObjects` (×2), `CountMoney`, `CalculateChange`, `GetHeight` | **feita** (2026-11-25) |
| **2. Inventário e acesso** | `GetBodyContainer`, `GetBodyObject`, `GetContainer`, `GetObject`, `GetRowObject`, `GetInventoryObject`, `CountInventoryObjects`, `CountInventoryMoney`, `GetInventoryWeight`, `ObjectInRange`, `ObjectAccessible` | **feita** (2026-11-27) |
| **3a. Campos e arremesso** | `JumpPossible`, `FieldPossible`, `SearchFreeField`, `SearchLoginField`, `SearchSummonField`, `ThrowPossible` | **feita** (2026-11-27) |
| **3b. Spawn, fuga e luz** | `SearchSpawnField`, `SearchFlightField`, `GetCreatureLight`, `matrix<int>`, `RandomShuffle<int>` | **feita** (2026-11-27) |
| **4. Direitos** | `CheckRight`, `CheckBanishmentRight`, `GetBanishmentReason`, `InitInfo`/`ExitInfo` | **feita** (2026-11-27) |

- **Destinos Go:** [`internal/game/domain/objectinfo`](../../internal/game/domain/objectinfo): `Info` (as consultas sobre o `world.Store` e o catálogo) e `Creature` (a parte da criatura que o inventário usa, por `Info.Creature`, o `GetCreature(id)` injetado).
- **Prova:** [`test/differential/objectinfo_test.go`](../../test/differential/objectinfo_test.go) e [`test/differential/inventory_test.go`](../../test/differential/inventory_test.go).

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

## 2. Fatia 2: inventário e acesso

As criaturas ainda não estão portadas: `Info.Creature(id)` é o `GetCreature(id)` de crmain.c e devolve um `objectinfo.Creature` com o objeto da criatura (`CrObject`), se é jogador, o nome, a posição e as 16 janelas abertas (`TPlayer.OpenContainer`, que `TPlayer::GetOpenContainer` lê; as posições 64–79 nunca saem da faixa dele).

| Original | Go | O que faz |
|---|---|---|
| `GetBodyContainer(cr, pos)` | `Info.BodyContainer` | o container da posição do corpo (1–10: o filho `pos−1` do objeto da criatura) ou a janela aberta (64–79, só jogadores); outra posição, criatura que não existe ou não jogador com janela é erro; criatura sem objeto dá NONE sem erro |
| `GetBodyObject(cr, pos)` | `Info.BodyObject` | o primeiro objeto do container do corpo (1–10) |
| `GetContainer(cr, x, y, z)` | `Info.Container` | x 0xffff é `GetBodyContainer(cr, y)`; senão o container do campo |
| `GetObject(cr, x, y, z, rnum, type)` | `Info.Object` | no corpo (x 0xffff, y 1–10), numa janela (y 64–79, o `rnum`-ésimo objeto) ou no campo (`rnum` −1 é o de cima, `GetTopObject`; senão o primeiro cujo tipo mostrado é `type`); com `type` diferente de 0, o tipo mostrado tem de ser `type` |
| `GetRowObject(obj, type, value, recurse)` | `Info.RowObject` | o primeiro objeto do tipo na fila (com `recurse`, dentro dos containers antes); recipiente com o líquido `value`, chave com o número `value` |
| `GetInventoryObject(cr, type, value)` | `Info.InventoryObject` | procura primeiro dentro dos containers que a criatura veste, depois nas posições do corpo |
| `CountInventoryObjects(cr, type, value)` | `Info.CountInventory` | `CountObjects` do que a criatura carrega |
| `CountInventoryMoney(cr)` | `Info.InventoryMoney` | `CountMoney` do que a criatura carrega |
| `GetInventoryWeight(cr)` | `Info.InventoryWeight` | `GetRowWeight` do que a criatura carrega |
| `ObjectInRange(cr, obj, range)` | `Info.InRange` | a até `range` campos em x e em y, no mesmo andar |
| `ObjectAccessible(cr, obj, range)` | `Info.Accessible` | o que a criatura carrega, sempre; o de outra, nunca; um objeto `HANG` num campo com `HOOKSOUTH` só de baixo (y de `y` a `y+range`) e com `HOOKEAST` só da direita (x de `x` a `x+range`); depois, `ObjectInRange` |

### Quirks preservados
| Quirk | Onde |
|---|---|
| No campo, `rnum` só importa se é −1; com `type` 0 e outro `rnum`, procura um objeto do tipo 0 e não acha | `GetObject` |
| O tipo comparado é o mostrado (o `DISGUISETARGET` de um `DISGUISE`); um alvo inválido dá o erro de `setTypeID` a cada comparação | `GetObject` |
| y negativo com x 0xffff não é "ContainerCode" inválido: vai a `GetBodyObject`, que dá o erro de posição | `GetObject` |
| Um objeto de criatura (tipo 99) não tem dono: com a criatura 0, tudo o que está no chão é acessível | `ObjectAccessible` |
| `CountInventoryObjects` passa `value` ao `CountObjects` das posições do corpo, que o perde ao entrar nos containers: o líquido e o número da chave não contam | `CountInventoryObjects` |
| `GetInventoryWeight` não confere o objeto da criatura (NONE dá o erro de `GetFirstContainerObject`); a contagem e o dinheiro conferem | inventário |
| Com o objeto da criatura inexistente, `GetBodyContainer` dá o erro e segue para `GetContainerObject`, que dá o seu | `GetBodyContainer` |

### Emulador
- `GetCreature(unsigned long)` é o stub de `QMData({"GetCreatureID": …})`; as criaturas falsas têm `CrObject`, tipo, nome, posição e `OpenContainer`, e `TPlayer::GetOpenContainer` roda o original.
- O mundo novo do teste reinicia o emulador, então o stub é instalado a cada mundo.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| INF-3 | **60 mundos com 300 consultas** (18.000) sobre o mapa sintético da fatia 1, com paredes `HOOKSOUTH`/`HOOKEAST`, quadros `HANG` e dois disfarces (um com o alvo inválido). Cada criatura posta tem um `TCreature` falso: jogador ou não, às vezes sem objeto ou com um objeto que não existe, numa posição perto do corpo (às vezes noutro andar), com janelas abertas em sacolas e baús. As 11 funções com posições do corpo, janelas e inválidas, IDs de criaturas que existem, que não existem e 0, tipos com e sem líquido, chave e disfarce, valores sorteados, `rnum` −1, 0 e outros, objetos NONE e inexistentes e alcances de −1 a 5. Compara o retorno, os erros e, no fim, o mapa | L2 | pass |
| Cobertura (fatia 2) | 100% de `inventory.go` | L2 | pass |
| Mutação (fatia 2) | 55 mutações: as faixas de posição e de janela, o objeto ausente, só jogadores, o índice da janela e do corpo, o objeto inexistente, o `GetFirstContainerObject` de `GetBodyObject`, o 0xffff, o disfarce, o y 0, o código inválido e os seus argumentos, o `rnum` (−1, a janela, `GetTopObject` sem mover), as duas comparações de tipo, a recursão de `GetRowObject` (condição, só `CONTAINER`, a recursiva), o líquido e a chave, as duas fases de `GetInventoryObject`, os erros e a conferência do objeto da contagem e do dinheiro, o peso, as três condições de `ObjectInRange`, o dono (o tipo 99, a mesma criatura, outra), o `HANG`, os dois ganchos e os seus quatro limites e a criatura ausente. **54 de 54 não equivalentes detectadas**, uma depois de sortear também a criatura 0. Equivalente: `CountInventoryObjects` com `value` 0 (o quirk acima) | L2 | pass |

## 3. Fatia 3a: campos e arremesso

| Original | Go | O que faz |
|---|---|---|
| `JumpPossible(x, y, z, avoidPlayers)` | `Info.JumpPossible` | o campo tem chão (`BANK`) e nada `UNPASS` e `UNMOVE`; com `avoidPlayers`, nenhum jogador (`GetCreature(obj)` de tipo jogador, por `Info.IsPlayerObject`) |
| `FieldPossible(x, y, z, moveType)` | `Info.FieldPossible` | o objeto de baixo é chão e nada, fora as criaturas, é `UNPASS` ou `UNLAY`; com `moveType` 4 ou 5, nem criatura `UNPASS` |
| `SearchFreeField(&x, &y, &z, max, house, jump)` | `Info.SearchFreeField` | em espiral a partir de x/y (direita, cima, esquerda, baixo, um anel por volta, até `max`): o primeiro campo livre (com `jump`, o de `JumpPossible` sem jogadores; senão chão sem `UNPASS`, e com `AVOID` só se há `BED`) que a casa aceita (0xffff qualquer, 0 fora das casas, outra só ela) |
| `SearchLoginField(&x, &y, &z, max, player)` | `Info.SearchLoginField` | `SearchFreeField` com a casa do campo; um jogador não entra num campo sem logout e então procura, na mesma espiral, um campo com chão, sem criatura, sem `UNPASS`+`UNMOVE` (e, de um não jogador, sem `AVOID`+`UNMOVE`), sem logout e da mesma casa |
| `SearchSummonField(&x, &y, &z, dist)` | `Info.SearchSummonField` | entre os campos a até `dist`, o de maior `random(0, 99)` que é chão sem `UNPASS` nem `AVOID`, fora da zona de proteção e das casas, e que `ThrowPossible` alcança |
| `ThrowPossible(fx, fy, fz, tx, ty, tz, power)` | `Info.ThrowPossible` | sobe até `power` andares (sem passar de um teto, o chão do andar de cima); a cada altura até `min(fz, tz)`, segue a linha reta até o primeiro `UNTHROW`, cai até o primeiro chão (de 14 para baixo) e tem de parar exatamente no alvo; um gancho `HOOKEAST`/`HOOKSOUTH` no ponto de partida não deixa jogar para trás dele |

### Quirks preservados
| Quirk | Onde |
|---|---|
| Num campo com `AVOID`, `SearchFreeField` só aceita o campo se há uma `BED` | `SearchFreeField` |
| A segunda busca de `SearchLoginField` começa no campo que a primeira achou (x/y já mudaram) | `SearchLoginField` |
| Cada campo de `SearchSummonField` tira o número antes de ser conferido e só é conferido se o número passa do melhor | `SearchSummonField` |
| `JumpPossible` não confere o chão de baixo: qualquer objeto `BANK` do campo serve | `JumpPossible` |
| A linha de `ThrowPossible` divide com truncamento; o ponto de queda é o último antes do `UNTHROW` | `ThrowPossible` |
| Acima do andar 14 o objeto não cai | `ThrowPossible` |

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| INF-4 | **30 mundos com 600 consultas** (18.000) num mapa de dois setores em três andares (5–7): chão com densidade sorteada (às vezes dois chãos no mesmo campo; um em cada três mundos com muitos obstáculos), campos sem chão com fogo, mesas e paredes mágicas, tetos nos andares 6 e 5, paredes `UNPASS`/`UNMOVE`/`UNTHROW`, pedras, fogo e veneno (`AVOID`), camas, mesas (`UNLAY`), ganchos, criaturas (jogadores, monstros e sem `TCreature`), flags de campo (zona de proteção, sem logout) e duas casas, às vezes coladas e com campos sem logout. As seis funções nos pontos da área, nas bordas, fora do mapa e noutros andares, com distâncias de −1 a 4, as casas 0xffff, 0, as do mapa e uma que não existe, `moveType` de 0 a 6, o `rand()` semeado igual e arremessos perto e longe, do topo (andar mínimo 0) e de perto do andar 14. Compara o retorno, o x/y/z devolvido, os erros e, no fim, o mapa | L2 | pass |
| Cobertura (fatia 3a) | 100% de `fields.go` | L2 | pass |
| Mutação (fatia 3a) | 66 mutações: cada condição de `JumpPossible` e `FieldPossible`, cada direção e o fim da espiral, as três regras de campo e as três de casa de `SearchFreeField`, a casa, o logout e cada flag da segunda busca de `SearchLoginField`, o melhor, o sorteio e cada condição de `SearchSummonField`, e em `ThrowPossible` o andar mínimo, o teto, o limite das alturas, o mesmo campo, os passos, os ganchos, a linha, o ponto de queda, o limite 14, a queda e a chegada. **61 de 61 não equivalentes detectadas**, três depois de reforçar o gerador (dois chãos num campo, casas coladas com campos sem logout, arremessos perto). Equivalentes: `dist++` na espiral (ali `dx` já é `dist+1`), `houseID != 0` e `house == 0` nas casas (um campo de casa nunca tem `HouseID` 0), `minZ > tz+1` (com `minZ` = `tz+1` o laço já não roda) e o arredondamento do y de queda (a chegada só é possível no fim da linha, onde a conta é exata) | L2 | pass |

## 4. Fatia 3b: spawn, fuga e luz

O `objectinfo.Creature` ganha o skill de luz (`Skills[SKILL_SHINING]`, um `skill.Skill`), o direito `ILLUMINATE` e o `MovePossible` virtual da criatura.

| Original | Go | O que faz |
|---|---|---|
| `matrix<int>::matrix(xmin, xmax, ymin, ymax)` | `newMatrix` | a matriz da busca; uma faixa vazia é erro e vira tamanho 1; um índice fora dela é erro e dá o primeiro elemento |
| `RandomShuffle<int>(buf, n)` | `randomShuffle` | troca cada posição i com `random(i, n−1)` |
| `SearchSpawnField(&x, &y, &z, dist, player)` | `Info.SearchSpawnField` | ondas de distância numa matriz de `−|dist|` a `|dist|` (diagonal custa 2), passando só por campos com chão e sem `UNPASS`+`UNMOVE` nem `AVOID`+`UNMOVE` (o centro sempre expande); em cada onda, entre os campos sem criatura, ganha o maior `random(0, 99)`, com 100 a mais sem nada `UNPASS` ou `AVOID`; fora das casas (ou na casa do centro), da zona de proteção (não jogador) e dos campos sem logout (jogador); com `dist` negativo, todas as ondas antes de escolher |
| `SearchFlightField(fleeing, pursuer, &x, &y, &z)` | `Info.SearchFlightField` | as direções de fuga: a oposta ao perseguidor, as quatro retas que não se aproximam (embaralhadas) e as quatro diagonais (embaralhadas); a primeira que o `MovePossible` virtual da criatura aceita |
| `GetCreatureLight(id, &brightness, &color)` | `Info.CreatureLight` | o brilho é o maior entre o `TimerValue` do skill de luz, 7 com `ILLUMINATE` e o dos objetos `LIGHT` das posições do corpo; a cor é a média, pesada pelo brilho, das componentes (6 níveis de vermelho, verde e azul, a luz própria como 5·brilho em cada uma) |

### Quirks preservados
| Quirk | Onde |
|---|---|
| A distância de um vizinho é trocada sempre que é maior que a onda atual, mesmo que a nova seja maior que a antiga; isso nunca acontece, porque a distância de um campo tem a paridade de x+y (reto custa 1, diagonal 2) | `SearchSpawnField` |
| `|dist|` de `INT_MIN` dá a volta: a matriz tem um campo e o centro é um índice inválido (erro, e o 0 vai para o único elemento) | `SearchSpawnField` |
| Sem saída, x/y ficam na última direção tentada e z no andar do fugitivo | `SearchFlightField` |
| `ILLUMINATE` é lido direto de `TPlayer.Rights` depois de um `GetPlayer` que não pode falhar (o erro é o de `CheckRight`) | `GetCreatureLight` |
| Um objeto `LIGHT` com brilho 0 não muda nada; a luz própria entra na cor como branco (5 em cada componente) | `GetCreatureLight` |

### Emulador
- `TPlayer::MovePossible` tem stub (registra e aceita os campos de `QMData({"MovePossible": ["x,y,z", …]})`); as criaturas falsas têm uma vtable cujo slot 3 aponta para ele, um `TSkillLight` nativo em `Skills[15]` e o byte 9 de `Rights`.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| INF-5 | **24 mundos com 500 consultas** (12.000), em 3 pedaços paralelos, no mapa da fatia 3a com posições do corpo e tochas, velas, lâmpadas e uma pedra escura (`LIGHT` com brilho 0) e uma corda. Cada criatura posta tem um `TCreature` falso: jogador ou não, às vezes noutro andar ou sem objeto, com o skill de luz (`Cycle` de −2 a 10) ou sem ele, com ou sem `ILLUMINATE` (e outro bit no mesmo byte), e com metade dos campos vizinhos aceitos pelo `MovePossible`. `SearchSpawnField` com `dist` de −4 a 4 e `INT_MIN`, jogador ou não, dentro e na beira das casas; `SearchFlightField` entre criaturas que existem ou não; `GetCreatureLight`. O `rand()` é semeado igual. Compara o retorno, o x/y/z, as chamadas a `MovePossible`, os erros e, no fim, o mapa | L2 | pass |
| Cobertura (fatia 3b) | 100% de `spawn.go`, menos o erro de tamanho da matriz e o buffer nulo de `RandomShuffle`, que nenhum chamador alcança | L2 | pass |
| Mutação (fatia 3b) | 64 mutações: o índice e o limite da matriz, `RandomShuffle` (a faixa do sorteio, o laço), cada flag do campo de spawn (criatura, `UNPASS`+`UNMOVE`, `UNPASS` movível, `AVOID`+`UNMOVE` e o jogador), a primeira onda, o valor inicial e o centro da matriz, o melhor inicial, a onda conferida, a casa, a zona de proteção, a expansão (a condição, os limites, a troca e o custo), o `expanded`, o sem-logout, o bônus de 100, o sorteio igual, o fim das ondas, x/y trocados; na fuga, os passos de cada direção, os andares, as quatro condições da direção oposta, as oito das retas e diagonais, os dois embaralhamentos, o z e o sinal de dx; na luz, o `TimerValue`, o `ILLUMINATE` (o jogador e o 7), as três componentes iniciais, as 10 posições, o `LIGHT`, o brilho, as três componentes e a cor final. **59 de 59 não equivalentes detectadas**, três depois de reforçar o gerador (o corpo com as 10 posições em ordem, `ILLUMINATE` também em monstros, mais obstáculos e distâncias até 6), e uma que deixa o Go num laço sem fim, pega pelo novo `--timeout` do `tools/mutate`. Equivalentes: a matriz guardada transposta (é quadrada), `>` no lugar de `>=` no limite do índice (nunca é igual ao tamanho), a primeira onda com `dist > 0` (com 0 só há o centro), a troca da distância só quando a nova é maior (a distância tem a paridade de x+y) e o z do perseguidor (os dois estão no mesmo andar) | L2 | pass |

## 5. Fatia 4: direitos

`Info.PlayerRights(id)` é o `GetPlayer(id)` de crplayer.c (já portado em `player.List.ByID`, com o erro de uma criatura que não é jogador) e o `TPlayer.Rights` (12 bytes, 96 bits) do jogador.

| Original | Go | O que faz |
|---|---|---|
| `CheckRight(id, right)` | `Info.CheckRight` | o bit `right` de `Rights`; sem jogador ou com `right` fora de 0–95 é erro e dá falso |
| `CheckBanishmentRight(id, reason, action)` | `Info.CheckBanishmentRight` | o gamemaster precisa do direito do motivo (`reason`+18) e dos da ação: 0 `NOTATION`; 1 `NAMELOCK` (só motivo de nome, 0–8); 2 `BANISHMENT` (só os outros); 3 `NAMELOCK` e `BANISHMENT` (nome); 4 `BANISHMENT` e `FINAL_WARNING` (não nome); 5 os três (nome); 6 `STATEMENT_REPORT` (motivos 9–27 e o 29); motivo fora de 0–31 ou ação fora de 0–6 é erro |
| `GetBanishmentReason(reason)` | `Info.BanishmentReason` | o nome do motivo 0–31 (os nomes de `RIGHT` de 18 a 49); outro é erro e dá "" |
| `InitInfo` / `ExitInfo` | — | vazias |

### Quirks preservados
| Quirk | Onde |
|---|---|
| O relatório das falas vale para os motivos 9–27 e também para o 29 (`DESTRUCTIVE_BEHAVIOUR`), mas não para o 28 (`KILLING_EXCESSIVE_UNJUSTIFIED`), o 30 e o 31 | `CheckBanishmentRight` |
| `CheckRight` aceita os bits 82–95, que não têm nome | `CheckRight` |
| As mensagens de erro imprimem o ID com `%ld`: acima de 2³¹ sai negativo | `CheckBanishmentRight` |

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| INF-6 | **100 mundos com 300 consultas** (30.000): de 2 a 9 criaturas (jogadores e monstros, IDs abaixo e acima de 2³¹) com todos os direitos, nenhum ou sorteados (com os de punição mais vezes), e IDs que não existem; `CheckRight` com direitos de −4 a 99, `CheckBanishmentRight` com motivos de −2 a 33 e ações de −1 a 7, `GetBanishmentReason` de −2 a 33 e extremos. Compara o retorno, o texto e os erros (inclusive o de `GetPlayer`) | L2 | pass |
| Cobertura (fatia 4) | 100% de `rights.go` | L2 | pass |
| Mutação (fatia 4) | 38 mutações: os cinco direitos de ação, o primeiro direito de motivo, o tamanho de `Rights`, a ordem e o texto dos nomes, cada erro e limite de `CheckRight` (sem jogador, negativo, fora dos 12 bytes), a ordem dos bits, cada limite e erro de `CheckBanishmentRight` (o `%ld`), o direito do motivo, os limites dos motivos de nome, cada ação e cada direito conferido nela, os limites do relatório e o motivo 29, o limite e o texto padrão de `GetBanishmentReason`. **38 de 38 detectadas**, uma depois de pôr IDs acima de 2³¹ | L2 | pass |
