# Módulo original: `crcombat.c` (combate)

- **Status da spec:** completa (2026-11-29). O módulo é o `TCombat` de cada criatura: os modos de ataque, as armas e a munição nas mãos, a armadura, os valores e o sorteio de ataque e defesa, a lista de quem feriu e a experiência dividida na morte, e o ataque em si (de perto e à distância). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Os valores do combate** | `TCombat::TCombat` (×2), `SetAttackMode`, `SetChaseMode`, `SetSecureMode`, `StopAttack`, `DelayAttack`, `CheckCombatValues`, `GetWeapon`, `GetAmmo`, `GetDistance`, `GetArmorStrength`, `AddDamageToCombatList`, `GetDamageByCreature`, `GetMostDangerousAttacker`, `TypeToSkill`, `DistributeExperiencePoints`, `GetAttackValue`, `GetDefendValue`, `GetAttackDamage`, `GetDefendDamage`, `ActivateLearning` | **feita** (2026-11-28) |
| **2a. O ataque** | `CanToDoAttack`, `Attack`, `SetAttackDest`, `CloseAttack` | **feita** (2026-11-29) |
| **2b. O ataque à distância** | `RangeAttack` | **feita** (2026-11-29) |

- **Destino Go:** [`internal/game/domain/creature`](../../internal/game/domain/creature) (`Combat`, embutido em `Creature`; os métodos são do `Registry`, que tem o mapa e o registro). O `Master` do original é a própria criatura.
- **Prova:** [`test/differential/combat_test.go`](../../test/differential/combat_test.go) (fatia 1), [`attack_test.go`](../../test/differential/attack_test.go) (fatias 2a e 2b).

## 1. Fatia 1: os valores do combate

O `CombatEnv` é o que vem de fora: `ServerMilliseconds`, `RoundNr`, o `rand()` da glibc, o catálogo, o `print`, `SendClearTarget`, `GetBodyObject` (info.c), de `TPlayer` `GetEffectiveProfession`, `GetActivePromotion` e `GetPartyLeader`, `TextualEffect` e os dois `Change` (operate.c).

| Original | Go | O que faz |
|---|---|---|
| `TCombat::TCombat` (×2) | `Combat.initCombat` (de `Creature.Init`) | tudo zerado, as armas NONE, os modos equilibrado, sem perseguir e seguro; `Following` fica |
| `SetAttackMode(m)` | `Registry.SetAttackMode` | 1–3 (senão, o erro); a troca atrasa o ataque em 2 s |
| `SetChaseMode`, `SetSecureMode` | os mesmos | 0–1 (senão, o erro) |
| `StopAttack(delay)` | `Registry.StopAttack` | com `delay`, só a última rodada de ataque; sem, solta o alvo (e avisa o jogador) |
| `DelayAttack(ms)` | `Registry.DelayAttack` | o ataque espera até `ms` depois de agora (se já não espera mais) |
| `CheckCombatValues` | `Registry.CheckCombatValues` | refaz armas e munição; uma mudança atrasa o ataque em 2 s |
| `GetWeapon` | `Registry.GetWeapon` | nas duas mãos, o que o nível (`RESTRICTLEVEL`) e a vocação de um jogador (`RESTRICTPROFESSION`) permitem: escudo, arco, varinha, arremesso, arma de perto; sem arma, punhos; sem o objeto da criatura, o erro |
| `GetAmmo` | `Registry.GetAmmo` | a arma de arremesso, a varinha ou, com arco, a munição do tipo dele na posição 10 |
| `GetDistance` | `Registry.GetDistance` | 1 de perto ou com punhos, 2 arremessando, 3 com arco ou varinha, 0 sem nada |
| `GetArmorStrength` | `Registry.GetArmorStrength` | as peças `CLOTHES` e `ARMOR` na posição delas mais a raça, em 16 bits; acima de 1, `metade + rand() % metade` |
| `AddDamageToCombatList(id, dano)` | `Registry.AddDamageToCombatList` | soma na entrada de `id` (com a rodada) ou ocupa a próxima, que dá a volta em 20 |
| `GetDamageByCreature`, `GetMostDangerousAttacker` | os mesmos | o dano de um; quem mais feriu nas últimas 60 rodadas (o primeiro, num empate) |
| `TypeToSkill` | `TypeToSkill` | 1 espada, 2 clava, 3 machado, 4 escudo, 5 e 6 distância, o resto punhos |
| `DistributeExperiencePoints(exp)` | `Registry.DistributeExperiencePoints` | `exp × dano ÷ total` a cada um que feriu e está vivo; jogador morto por jogador: nada na mesma party, nada a quem tem 110% do nível, e menos quanto mais perto; um jogador que ganha pelo menos o próprio nível tem a alma recuperando (ciclos de 15 promovido, 120 senão); o número na tela |
| `GetAttackValue`, `GetDefendValue` | os mesmos | o valor e o skill: da arma de perto, do arremesso, nada da varinha (ataque) ou do arco (defesa), da munição (ataque), do escudo (defesa), ou o da raça |
| `GetAttackDamage` | `Registry.GetAttackDamage` | o ataque com o modo (+20% ofensivo, −40% defensivo), sorteado pelo skill (`ProbeValue`), que aprende com os pontos de aprendizado |
| `GetDefendDamage` | `Registry.GetDefendDamage` | nada antes de 2 s da defesa anterior; a defesa com o modo (−40% ofensivo, +80% defensivo; quem não ataca, ou segue, e já pode atacar, defende como defensivo), sorteada; o escudo aprende e se gasta (um uso, ou vira o tipo gasto, e as armas são refeitas se ele deixa de ser escudo) |
| `ActivateLearning` | `Registry.ActivateLearning` | 30 pontos de aprendizado |

### Quirks preservados
| Quirk | Onde |
|---|---|
| `Following` não é tocado pelo construtor | `TCombat` |
| A armadura soma em 16 bits (dá a volta) | `GetArmorStrength` |
| A defesa marca o próximo tempo a partir da defesa anterior, não de agora | `GetDefendDamage` |
| O desgaste do escudo não é pego (sobe para quem chamou) | `GetDefendDamage` |
| O ataque e a defesa da raça são lidos em 16 bits | `GetAttackValue`, `GetDefendValue` |

### Emulador
- O mundo é o da CRM-3, sem o stub de `TCombat::StopAttack`, com espadas, clavas (com vocação), machados (com nível), escudos que se gastam (com usos), arcos, flechas e virotes, lanças, varinhas e armaduras (sem `CLOTHES`, com valor que estoura 16 bits) no chão, e as raças com ataque, defesa e armadura; o `rand()` semeado igual dos dois lados. Cada operação sorteia o combate inteiro, o corpo, o objeto da criatura (às vezes inexistente), o nível, a vocação, a promoção e o líder da party. Stubs novos: `SendClearTarget`, `TPlayer::GetEffectiveProfession` (`"EffProfession"`), `GetActivePromotion` (`"Promotion"`) e `GetPartyLeader` (`"PartyLeader"`).

## 1a. Fatia 2a: o ataque

Os métodos são do `Registry` (em [`attack.go`](../../internal/game/domain/creature/attack.go)) e recebem um `AttackEnv`, que estende o `CombatEnv` com o tipo do mundo, os direitos, a distância e a fuga (info.c), o andar (`TCreature::ToDoGo`, de cract.c), as zonas protegidas, os testes dos jogadores (`IsAttackJustified`, `GetRealProfession`, `RecordAttack`), o `BlockLogout`, os virtuais (`IsPeaceful`, `AttackStimulus`), o dano (`TCreature::Damage`) e, para o ataque à distância, o mapa (as coordenadas, o campo, `ThrowPossible`, `CoordinateFlag`), as magias (`CheckMana`, `ComputeDamage`, `CircleShapeSpell` com um `DamageImpact`) e operate.c (`Missile`, `Delete`, `Move`, `GraphicalEffect`).

| Original | Go | O que faz |
|---|---|---|
| `SetAttackDest(alvo, seguir)` | `Registry.SetAttackDest` | escolhe o alvo (ou só segui-lo): sem alvo, a si mesmo ou quem não existe, o alvo fica 0; para atacar, confere o modo seguro, as zonas protegidas, o direito de não atacar, a vocação, a paz, o NPC, a invisibilidade e a distância (8); depois estimula o alvo, bloqueia o logout e registra o ataque |
| `CanToDoAttack()` | `Registry.CanToDoAttack` | confere o alvo e anda: perseguindo (até 1 campo) ou mantendo a distância (foge a 3 campos ou menos, chega a 4) |
| `Attack()` | `Registry.Attack` | confere tudo de novo (com o tempo do último ataque), bloqueia o logout dos dois e ataca de perto (alcance 1) ou à distância (7×5) pela arma; os tempos de 200 ms e 2 s; o alvo morto se perde |
| `RangeAttack(alvo)` | `Registry.RangeAttack` | a arma, nesta ordem: a varinha (o alcance dela, o tipo do dano, o míssil; gasta a mana: sem mana, `OUTOFAMMO`), o arco (a munição na posição 10, do tipo do arco, senão `OUTOFAMMO`; quebra sempre) ou a de arremesso (alcance, míssil, efeito especial e fragilidade dela); o alvo visível (`TARGETHIDDEN`); o acerto pelo skill de distância (15 por campo, no mínimo 5 campos, contra 90 com arco e 75 arremessando); o dano (a varinha: força ± variação; senão o dano de ataque); quem erra joga a munição num campo vizinho do alvo (com chão, que não seja macio, e alcançável) ou no do alvo; o míssil; o veneno (quando acerta) ou a explosão em volta; a munição se quebra (pela fragilidade) ou cai no campo, e o erro de mover ou apagar só vai para o log |
| `CloseAttack(alvo)` | `Registry.CloseAttack` | o dano do ataque menos a defesa do alvo; o veneno da raça (quando acerta, ou uma vez em cinco quando a defesa não segura); a arma se gasta |

### Quirks preservados (fatia 2a)
| Quirk | Onde |
|---|---|
| O alvo perdido sem o `RESULT`: o tempo do último ataque passado e o alvo que morreu | `Attack` |
| O alvo invisível só conta para o jogador atacando quem não é jogador; a criatura disfarçada de objeto (ID 0, tipo ≠ 0) não é invisível | `SetAttackDest`, `CanToDoAttack`, `Attack` |
| Na paz (mundo 1), os dois pacíficos só se atacam com o direito 67 | `SetAttackDest`, `CanToDoAttack` |
| O veneno chama `GetRacePoison` três vezes | `CloseAttack` |
| A defesa do alvo é sorteada (com o tempo, o aprendizado e o desgaste do escudo) quando o atacante tem escudo, mas o valor não é descontado do dano | `RangeAttack` |
| A varinha guarda-se como a munição (`Ammo`), e a munição inválida do arco o zera | `RangeAttack` |
| O erro de mover ou apagar a munição (menos `DESTROYED`) é escrito com o campo onde ela caiu e o ataque segue | `RangeAttack` |

### Emulador (fatias 2a e 2b)
- O mundo da fatia 1 com seis criaturas no hash, os venenos das raças e, como stubs, `SearchFlightField`, `ToDoGo`, `AttackStimulus`, `GetRealProfession`, `IsProtectionZone`, `IsAttackJustified`, `IsPeaceful`, `BlockLogout`, `RecordAttack`, `TCreature::Damage` (com o dano devolvido sorteado e às vezes lançando) e `SendMessage`. Sorteia o alvo (o certo, nenhum, ele mesmo, um que não existe), os modos, o tempo do último ataque, os objetos perto e longe, o alvo morto, invisível ou disfarçado, o tipo do mundo, as zonas, a paz, a vocação, os direitos 67 e 68 e as respostas dos stubs. Para o ataque à distância (fatia 2b), o mapa ganha chão (às vezes macio), colunas que barram o arremesso e as armas no chão (varinha, arco, flechas venenosas e explosivas, virotes, lança, estrela), e stubs para `CheckMana` (às vezes lançando `NOTENOUGHMANA` ou outro), `ComputeDamage`, `TDamageImpact`, `CircleShapeSpell`, `Missile`, `Delete`, `Move` e `GraphicalEffect` (os três às vezes lançando `DESTROYED` ou outro). Sorteia a arma (às vezes duas), a munição no corpo, o skill de distância, as posições (perto, longe, em outro andar) e o objeto do alvo.

## 2. Dependências
- **Chama:** `GetBodyObject` (info.c), `GetCreature` (crmain.c), os skills (crskill.c), `TextualEffect`, `Change` (operate.c), `SendClearTarget` (sending.c), o `TPlayer` (crplayer.c).
- **É chamado por:** o dano (`TCreature::Damage`), a morte, o login, as magias, o movimento e a IA dos monstros.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRC-1 | **Os valores do combate:** 40 mundos com 150 operações (6.000, dois terços do combate), em 2 pedaços, sobre o mundo da CRM-3: os três modos (inclusive inválidos), `StopAttack` com e sem atraso, `DelayAttack`, `CheckCombatValues` e o alcance (antes e depois), a armadura, a lista de quem feriu (entradas novas, existentes, a volta, quem não está, os limites de 60 rodadas), `TypeToSkill` de −1 a 7, a experiência (vivos e mortos, jogadores e monstros, parties, níveis em volta de 110%, a alma), os valores, o dano de ataque (com aprendizado) e o de defesa (com o escudo que se gasta e `Change` lançando), `ActivateLearning`, e criaturas novas (o construtor). Compara o resultado, o `RESULT` lançado, as chamadas, os erros, os `print`, o `TCombat` inteiro, as criaturas e os skills. Cobertura de `combat.go`: 100%, menos o skill 0 (`TypeToSkill` nunca o dá) e o escudo que deixa de ser escudo (o stub de `Change` não troca o tipo) | L2 | pass |
| CRC-2a | **O ataque:** 40 mundos com 200 operações (8.000), em 2 pedaços. Cobertura de `attack.go`: só o modo seguro no `SetAttackDest` e o erro do dano do veneno ficam de fora | L2 | pass |
| CRC-2b | **O ataque à distância:** no mesmo teste (agora um quarto das operações é `RangeAttack`, e `Attack` também chega a ele). Cobertura de `RangeAttack`: 100% | L2 | pass |
| Mutação (fatia 2b) | 73 mutantes de `RangeAttack` (as constantes, cada arma no preparo, o alcance, a munição do arco, o alvo escondido, a mana, o teste de acerto, os danos, o desvio de quem erra, o chão, o míssil, o veneno, a explosão, o destino da munição e o erro); **71 detectados**, três depois de reforçar o teste (o skill de distância alto, mais `RangeAttack` e o alvo em outro andar). Equivalentes: `Exists` no lugar de comparar com `NONE` (a munição que não existe não tem `AMMO` e já virou `NONE`) e não recalcular as coordenadas do campo do alvo (são as do objeto) | L2 | pass |
| Mutação (fatia 2a) | 62 mutantes de `attack.go`; todos detectados (um depois de pôr a criatura disfarçada de objeto) | L2 | pass |
| Mutação (fatia 1) | 141 mutações: os três modos, os atrasos de 2 s, as 60 rodadas, os 30 pontos, a cor, os ciclos da alma; cada campo do construtor (e o construtor chamado pela criatura); o atraso (o limite e a condição); os três modos (a faixa, a troca, o atraso, o campo); `StopAttack` (a condição, a rodada, o alvo, o aviso); `DelayAttack`; `CheckCombatValues` (a munição, os punhos, as armas comparadas); `GetWeapon` (os punhos, o erro, as duas mãos, o nível, a vocação e o bit, cada tipo de arma); `GetAmmo` (o arco, o arremesso, a varinha, a posição, as duas condições); `GetDistance` (cada caso e o 0); a armadura (as posições, `CLOTHES`, a posição, `ARMOR`, o valor, a raça, o limite, o sorteio); a lista (o total, a soma, a rodada, a entrada nova, a volta, o dano, as 60 rodadas e o empate); `TypeToSkill` (cada tipo e o padrão); a experiência (o `print`, o total zero, os mortos, a divisão, os dois tipos, a party, os 110%, a fórmula, o `print`, o zero, a alma: o limite, o tipo, a promoção, a contagem, o temporizador; o nível e o número na tela); os valores (cada arma, o skill, o da raça); o ataque (as duas porcentagens, o aprendizado e o gasto); a defesa (o tempo, a próxima defesa, a última, o modo defensivo nas quatro formas, as duas porcentagens, o aprendizado e o gasto, o desgaste, os usos, o tipo gasto) e `ActivateLearning`. **136 de 137 não equivalentes detectadas**, dezessete depois de reforçar o gerador (o construtor de `TCombat` sobre lixo, a experiência dos skills comparada, `GetAmmo` sozinho, as armaduras nas posições 1, 4, 7 e 10 e um amuleto sem `ARMOR`, o atraso negativo, a experiência igual ao nível, a alma com temporizador, criaturas sem arma e o tempo de ataque exato). A que fica: refazer as armas depois de o escudo gasto deixar de ser escudo (o stub de `Change` não troca o tipo). Equivalentes: o ciclo da alma 241 (a divisão inteira dá o mesmo), o atraso com `<=` (o máximo é o mesmo), o arremesso com o tipo 5 e o arco com o 6 (os dois dão o skill de distância) | L2 | pass |
