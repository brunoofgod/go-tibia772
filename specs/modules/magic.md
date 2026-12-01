# Módulo original: `magic.c` (as magias)

- **Status da spec:** completo (2026-12-01). O módulo são as magias e as runas: a lista delas (`SpellList`, com as palavras, os círculos, os requisitos), as verificações antes de conjurar (o livro, a conta, o nível, a mana), os impactos (dano, cura, velocidade, bebedeira, força, roupa, campo, invocação), as formas (no próprio, na vítima, num círculo, num ângulo), os campos, e cada magia (teletransporte, criar coisas, curar, invisibilidade, ilusão, as de administração). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. As verificações** | `Direction`, `CheckSpellbook`, `CheckAccount`, `CheckLevel`, `CheckRuneLevel`, `CheckMagicItem`, `CheckRing`, `CheckAffectedPlayers`, `CheckMana`, `ComputeDamage`, `IsAggressiveSpell` | **feita** (2026-11-30) |
| **2. Os impactos** | `TImpact` e `TDamageImpact`, `TFieldImpact`, `THealingImpact`, `TSpeedImpact`, `TDrunkenImpact`, `TStrengthImpact`, `TOutfitImpact`, `TSummonImpact` | **feita** (2026-11-30) |
| **3. As formas** | `ActorShapeSpell`, `VictimShapeSpell`, `OriginShapeSpell`, `DestinationShapeSpell`, `CircleShapeSpell`, `AngleShapeSpell`, `MassCombat`, `AngleCombat`, `Combat` | **feita** (2026-11-30) |
| **4. Os campos** | `CreateField` (×3), `MassCreateField`, `CreateFieldWall`, `DeleteField`, `CleanupField` (×2) | **feita** (2026-11-30) |
| **5a. Mover** | `Teleport`, `TeleportToCreature`, `TeleportPlayerToMe`, `MagicRope`, `MagicClimbing` (×2) | **feita** (2026-11-30) |
| **5b. Criar** | `CreateThing`, `CreateMoney`, `CreateFood`, `CreateArrows`, `SummonCreature` (×2), `StartMonsterraid`, `RaiseDead`, `MassRaiseDead`, `KillAllMonsters` | **feita** (2026-11-30) |
| **6a. Curar** | `Heal`, `MassHeal`, `HealFriend`, `RefreshMana`, `MagicGoStrength`, `Shielding`, `NegatePoison`, `Enlight`, `Invisibility`, `CancelInvisibility` | **feita** (2026-12-01) |
| **6b. Mudar** | `CreatureIllusion`, `ObjectIllusion`, `ChangeData`, `EnchantObject`, `Convince`, `Challenge` | **feita** (2026-12-01) |
| **7. Informação e administração** | `FindPerson`, `GetPosition`, `GetQuestValue`, `SetQuestValue`, `ClearQuestValues`, `CreateKnowledge`, `ChangeProfession`, `EditGuests`, `EditSubowners`, `KickGuest`, `EditNameDoor`, `Notation`, `NameLock`, `BanishAccount`, `DeleteAccount`, `BanishCharacter`, `DeleteCharacter`, `IPBanishment`, `SetNameRule`, `KickPlayer`, `HomeTeleport` | **feita** (2026-12-01) |
| **8a. O apoio de conjurar** | `SpellFailed`, `CharacterRightSpell`, `AccountRightSpell`, `TypeOfSpell`, `FindSpell` (×2), `GetSpellString`, `GetMagicItemDescription`, `GetSpellbook`, `GetSpellLevel`, `DeleteRune`, `DrinkPotion` | **feita** (2026-12-01) |
| **8b. Conjurar** | `CastSpell`, `RuneSpell`, `CheckForSpell`, `UseMagicItem` | **feita** (2026-12-01) |
| **9. A lista** | `InitCircles`, `CreateSpell`, `InitSpells`, `InitMagic`, `ExitMagic` | **feita** (2026-12-01) |

- **Destino Go:** [`internal/game/domain/spell`](../../internal/game/domain/spell) (o estado do módulo é `spell.Magic`: a `SpellList` e o mapa).
- **Prova:** [`test/differential/magic_test.go`](../../test/differential/magic_test.go) (fatia 1), [`impact_test.go`](../../test/differential/impact_test.go) (fatia 2), [`shape_test.go`](../../test/differential/shape_test.go) (fatia 3), [`magicfield_test.go`](../../test/differential/magicfield_test.go) (fatia 4), [`magicmove_test.go`](../../test/differential/magicmove_test.go) (fatia 5a), [`magiccreate_test.go`](../../test/differential/magiccreate_test.go) (fatia 5b), [`magicheal_test.go`](../../test/differential/magicheal_test.go) (fatia 6a), [`magicchange_test.go`](../../test/differential/magicchange_test.go) (fatia 6b), [`magicadmin_test.go`](../../test/differential/magicadmin_test.go) (fatia 7), [`magicbook_test.go`](../../test/differential/magicbook_test.go) (fatia 8a), [`magiccast_test.go`](../../test/differential/magiccast_test.go) (fatia 8b), [`magiclist_test.go`](../../test/differential/magiclist_test.go) (fatia 9).

## 1. Fatia 1: as verificações

Em [`checks.go`](../../internal/game/domain/spell/checks.go). A `SpellList` (`0x081c11d0`) tem 36 bytes por magia (1 a 255); esta fatia lê o nível (`+0`), o nível mágico da runa (`+2`) e as flags (`+4`: 1 agressiva, 2 premium, 4 teto 100 no fator do dano, 8 piso 100). As verificações recebem um `spell.Env`: os direitos, o `TPlayer::SpellKnown` e `IsAttackJustified`, o `CountInventoryObjects` (info.c), o tipo de mundo, a hora e o rand. Os `RESULT` lançados são o resultado das funções.

| Original | Go | O que faz |
|---|---|---|
| `Direction(dx, dy)` | `spell.Direction` | a direção de 1 a 8 (0 sem deslocamento) pela tangente dy·256/dx contra os limites de 0,4 e 2,4 (−618, −106, 105, 617); no eixo vertical, 7 para baixo e 3 para cima |
| `CheckSpellbook(c, nr)` | `Magic.CheckSpellbook` | jogadores sem o direito 64 precisam conhecer a magia (`SPELLUNKNOWN`) |
| `CheckAccount(c, nr)` | `Magic.CheckAccount` | o número de 1 a 255 (senão o erro e -1); a magia premium pede a conta premium (direito 0) de um jogador (`NOPREMIUMACCOUNT`) |
| `CheckLevel(c, nr)` | `Magic.CheckLevel` | jogadores sem o direito 64 precisam do nível da magia (`LOWLEVEL`) |
| `CheckRuneLevel(c, nr)` | `Magic.CheckRuneLevel` | e do nível mágico da runa (`LOWMAGICLEVEL`) |
| `CheckMagicItem(c, tipo)` | `Magic.CheckMagicItem` | e de um objeto do tipo no inventário (`MAGICITEM`) |
| `CheckRing(c, nr)` | `Magic.CheckRing` | nada (pergunta o direito 64 e o ignora) |
| `CheckAffectedPlayers(c, x, y, z)` | `Magic.CheckAffectedPlayers` | um jogador em modo seguro num mundo normal não atinge outro jogador do campo sem justificativa (`SECUREMODE`) |
| `CheckMana(c, mana, alma, atraso)` | `Magic.CheckMana` | de um jogador com mana ≥ 0: sem o direito 62, gasta a mana e a alma (sem elas, `NOTENOUGHMANA` e `NOTENOUGHSOULPOINTS`); a mana gasta (mesmo com o direito) vira experiência do nível mágico (`Increase`); a próxima magia fica para depois do atraso (se já não está) |
| `ComputeDamage(c, nr, dano, variação)` | `Magic.ComputeDamage` | o dano com a variação sorteada (`random(-v, v)`); de um jogador, × (2·nível + 3·nível mágico)/100, com o teto e o piso de 100 que a magia pede (a magia 0 não tem) |
| `IsAggressiveSpell(nr)` | `Magic.IsAggressiveSpell` | a flag 1; fora de 1 a 255, o erro e falso |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| `CheckLevel` e `CheckRuneLevel` não conferem o número da magia | `CheckLevel`, `CheckRuneLevel` |
| O erro de `CheckRuneLevel` sem o skill diz `CheckLevel`; o de `CheckMagicItem` diz `CheckMagicObject` | `CheckRuneLevel`, `CheckMagicItem` |
| `CheckRing` não confere nada | `CheckRing` |
| Com o direito 62 a mana não é gasta, mas ainda vira experiência do nível mágico | `CheckMana` |
| Monstros, NPCs e mana negativa passam sem marcar a próxima magia | `CheckMana` |
| A variação do dano é sorteada mesmo quando o fator não se aplica | `ComputeDamage` |

### Não reproduzido (fatia 1)
| Diferença | Por quê |
|---|---|
| Os nomes dos direitos 62 e 64 (no Go, `rightUnlimitedMana` e `rightAllSpells`) são pelo uso | o binário não tem os nomes |

### Emulador (fatia 1)
- O mundo do ataque, com `CheckMana` e `ComputeDamage` de verdade (que eram stubs nos testes do ataque), objetos de criatura no mapa com os IDs das criaturas do hash, e `TPlayer::SpellKnown` e `CountInventoryObjects` como stubs. A `SpellList` é sorteada nos dois lados (às vezes com o nível igual ao da criatura). Sorteia o nível, o nível mágico, a mana, a alma, a próxima magia (às vezes na hora do atraso), o modo seguro, o tipo de mundo, os direitos 0, 62 e 64, o livro, o inventário, as justificativas, a criatura NULL, as direções (com a tangente nos limites) e os números fora da faixa. Compara o resultado, o `RESULT` lançado, as chamadas, os erros, a criatura e os skills.

## 1a. Fatia 2: os impactos

Em [`impacts.go`](../../internal/game/domain/spell/impacts.go). Um `Impact` é o `TImpact`: `HandleField`, `HandleCreature` (que devolvem o `RESULT` que o original lança) e `IsAggressive`; a base não faz nada e ataca. Os construtores (as duas cópias de cada um, C1 e C2, são iguais) recebem o `ImpactEnv`: o `CombatEnv`, o tipo de mundo, os direitos, o `IsPeaceful` virtual, o `TCreature::Damage`, o `CreateField` (a fatia dos campos), o `SearchSummonField` (info.c) e o `CreateMonster` (crnonpl.c). O `DamageImpact` simples do ataque (em `creature`) continua até a fatia das formas.

| Original | Go | O que faz |
|---|---|---|
| `TImpact::handleField`, `handleCreature`, `isAggressive` | `baseImpact` | nada; ataca |
| `TDamageImpact(ator, tipo, força, defesa)` | `Magic.NewDamageImpact`, `DamageImpact.HandleCreature` | fere a vítima (não o ator; num mundo sem PvP, não entre dois pacíficos); o físico com defesa tira a defesa da vítima (`GetDefendDamage`, 16 bits com sinal); o `Damage` |
| `TFieldImpact(ator, tipo)` | `Magic.NewFieldImpact`, `FieldImpact.HandleField` | cria o campo do ator, pacífico se o ator é pacífico num mundo sem PvP; o erro é engolido (`catch (...)`) |
| `THealingImpact(ator, força)` | `Magic.NewHealingImpact`, `HealingImpact.HandleCreature` | cura uma vítima viva (com ator e força ≥ 0) e tira a paralisia (para o temporizador da velocidade com `MDAct` negativo); não ataca. A força negativa dá o erro (com o nome do ator ou "(unknown)") |
| `TSpeedImpact(ator, pct, tempo)` | `Magic.NewSpeedImpact`, `SpeedImpact.HandleCreature` | o `MDAct` da velocidade em pct% do `Act` (abaixo de −100%, −20 − `Act`) e o temporizador; negativo, não contra si, entre pacíficos sem PvP, raças sem paralisia e jogadores invulneráveis (direito 61) |
| `TDrunkenImpact(ator, força, tempo)` | `Magic.NewDrunkenImpact`, `DrunkenImpact.HandleCreature` | a bebedeira (força até 6, acima o erro) por um tempo, nas mesmas condições da paralisia, se a vítima não está mais bêbada |
| `TStrengthImpact(ator, skills, pct, tempo)` | `Magic.NewStrengthImpact`, `StrengthImpact.HandleCreature` | os skills de luta pelos bits (1 corpo a corpo 8–11, 2 distância 7, 4 escudo 6) em pct%, como a velocidade |
| `TOutfitImpact(ator, roupa, tempo)` | `Magic.NewOutfitImpact`, `OutfitImpact.HandleCreature` | a roupa e o temporizador da ilusão |
| `TSummonImpact(ator, raça, máximo)` | `Magic.NewSummonImpact`, `SummonImpact.HandleField` | com o ator abaixo do máximo de invocações e a raça de 1 a 511 (senão o erro no construtor), num campo livre a até 2, o `CreateMonster` |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| Abaixo de −100% o skill vai a −20 − `Act` (não a −100%) | velocidade, força |
| A roupa não confere o ator | `TOutfitImpact` |
| O campo engole qualquer exceção do `CreateField` | `TFieldImpact` |
| A defesa é truncada em 16 bits com sinal | `TDamageImpact` |
| O construtor guarda os valores inválidos (a força negativa, a raça fora da faixa) depois do erro; a bebedeira é cortada em 6 | construtores |

### Emulador (fatia 2)
- O mundo das verificações, com os construtores e os métodos de verdade (chamados direto, sobre uma memória alocada; os dois construtores sorteados), `GetDefendDamage`, `SearchSummonField` e `GetRaceNoParalyze` de verdade (a flag `NoParalyze` escrita na `RaceData` dos dois lados), e `Damage`, `IsPeaceful`, `CreateField` e `CreateMonster` como stubs. O `IsProtectionZone` do mundo do ataque é um stub: na invocação, ele recebe as zonas do mapa em volta (que o Go lê direto). Sorteia o ator (às vezes NULL, às vezes a vítima), a vítima (às vezes NULL), o tipo de mundo, os pacíficos, a invulnerabilidade, a vida, a velocidade (com paralisia), os skills de luta, a bebedeira, as invocações e os argumentos. Compara os campos do impacto construído, o resultado, as chamadas, os erros, as duas criaturas e os skills (`MDAct`, `Act` e o temporizador).

## 1b. Fatia 3: as formas

Em [`shapes.go`](../../internal/game/domain/spell/shapes.go). A tabela dos círculos (`0x081c0780`, lida de `circles.dat` pelo `InitCircles`, fatia 9) tem 10 anéis, cada um com até 32 deslocamentos e a contagem (`Magic.Circles`). As formas recebem um `ShapeEnv`: o `ImpactEnv`, o `spell.Env` e o mapa (`IsProtectionZone`, `ThrowPossible`, `GetMapContainer`, `GetObjectCoordinates`) e os efeitos (`Missile`, `GraphicalEffect`). Um impacto que ataca não cai num campo protegido; num campo, o impacto cai no campo, depois em cada criatura (o objeto seguinte é lido antes de cada uma), e o efeito aparece.

| Original | Go | O que faz |
|---|---|---|
| `ActorShapeSpell(ator, impacto, efeito)` | `Magic.ActorShapeSpell` | no próprio ator |
| `VictimShapeSpell(ator, vítima, alcance, projétil, impacto, efeito)` | `Magic.VictimShapeSpell` | na vítima, no mesmo andar, a até o alcance (o maior dos eixos) e à vista; o projétil do ator à vítima, se não estão no mesmo campo |
| `OriginShapeSpell(ator, raio, impacto, efeito)` | `Magic.OriginShapeSpell` | nos anéis 0 a raio em volta do ator, nos campos à vista dele |
| `DestinationShapeSpell(ator, vítima, alcance, projétil, raio, impacto, efeito)` | `Magic.DestinationShapeSpell` | o círculo em volta da vítima |
| `CircleShapeSpell(ator, x, y, z, alcance, projétil, raio, impacto, efeito)` | `Magic.CircleShapeSpell` | no andar do ator, a até o alcance e à vista; o projétil até o container do centro; nos anéis 0 a raio em volta do centro, nos campos à vista do centro |
| `AngleShapeSpell(ator, ângulo, alcance, impacto, efeito)` | `Magic.AngleShapeSpell` | o leque à frente: em cada distância d de 1 ao alcance, os campos de −ângulo·d/90 a ângulo·d/90 de lado, na direção do ator (0 norte, 1 leste, 2 sul, 3 oeste; outra, o erro), à vista do ator |
| `MassCombat(ator, alvo, mana, alma, dano, efeito, raio, tipo, projétil)` | `Magic.MassCombat` | a runa de área: o alvo existe e o ator também (senão o erro e -1); os jogadores do campo (`CheckAffectedPlayers`); à vista (`CANNOTTHROW`); a mana (próxima magia em 2 s, 1 s num mundo de PvP sem punição); o dano sem defesa nos anéis em volta |
| `AngleCombat(ator, mana, alma, dano, efeito, alcance, ângulo, tipo)` | `Magic.AngleCombat` | a magia de leque: a mana (1 s com alcance 1 e ângulo 0) e o dano no leque |
| `Combat(ator, alvo, mana, alma, dano, efeito, projétil, tipo)` | `Magic.Combat` | a runa de alvo: a primeira criatura do campo do alvo, se o alvo não é uma (sem ela, `NOCREATURE`); como `MassCombat`, só no anel 0 |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| Os campos dos anéis são vistos do centro, não do ator | `CircleShapeSpell` |
| O alcance é o maior dos eixos (o quadrado, não o círculo) | `VictimShapeSpell`, `CircleShapeSpell` |
| A direção do ator é lida de novo a cada campo; uma inválida dá o erro e para tudo (os campos de antes já sofreram) | `AngleShapeSpell` |
| O impacto dos combates é montado sem o construtor (sem o erro do ator nulo) e sem defesa | `MassCombat`, `AngleCombat`, `Combat` |
| O alcance dos combates de alvo é ilimitado (a linha de tiro decide) | `MassCombat`, `Combat` |

### Não reproduzido (fatia 3)
| Diferença | Por quê |
|---|---|
| Um raio acima de 9 lê fora da tabela no original; aqui, o Go entra em pânico | as magias usam raios até 9 |

### Emulador (fatia 3)
- O mundo dos impactos, com as nove funções de verdade (o `CircleShapeSpell` deixa de ser stub), a tabela dos círculos sorteada nos dois lados (anéis com até 32 campos), um impacto de verdade construído no original (dano, cura, campo, velocidade), os objetos de criatura no stub do `GetCreature(Object)`, e as zonas de proteção do stub iguais às do mapa (às vezes uma a mais). Sorteia as posições (a vítima às vezes noutro andar), a direção (às vezes inválida), o modo seguro, os pacíficos, a mana, o tipo de mundo, o alcance, o raio, o ângulo, o projétil, o efeito, o alvo (a vítima, um objeto de criatura, o chão, um que não existe) e o ator e a vítima NULL.

## 1c. Fatia 4: os campos

Em [`fields.go`](../../internal/game/domain/spell/fields.go). Os campos recebem um `FieldEnv`: o `ShapeEnv`, o `FieldPossible` (info.c), `Create` e `Delete` (operate.c) e o `BlockLogout` (crmain.c). Os tipos de campo são 1 fogo, 2 veneno, 3 energia (os três ferem, têm a versão pacífica e bloqueiam a saída de quem os cria por 60 rodadas, com a zona), 4 parede mágica e 5 mato. Um campo é pacífico num mundo sem PvP, com um ator pacífico. Com o ator NULL ou o alvo que não existe, o erro (o ator é conferido antes).

| Original | Go | O que faz |
|---|---|---|
| `CreateField(x, y, z, tipo, dono, pacífico)` | `Magic.CreateField` | o objeto especial do tipo (41 a 48; outro tipo, o erro); se cabe o campo (`FieldPossible`), apaga os campos mágicos que estão ali (o seguinte é lido antes de cada um) e cria o novo no container do campo, com o dono; `DESTROYED` não é erro |
| `CreateField(ator, alvo, mana, alma, tipo)` | `Magic.CreateFieldRune` | se não cabe o campo, `NOROOM`; os jogadores atingidos, à vista (`CANNOTTHROW`), a mana (2 s, 1 s no PvP sem punição), o projétil (4 no fogo, 5 nos outros; mesmo no campo do ator), o campo, o bloqueio |
| `CreateField(ator, mana, alma, tipo)` | `Magic.CreateFieldAhead` | o campo à frente (sem direção válida, o do ator); um jogador sem o direito 67 não o põe numa zona protegida (`PROTECTIONZONE`); o resto é a runa |
| `MassCreateField(ator, alvo, mana, alma, tipo, raio)` | `Magic.MassCreateField` | como a runa, sem o `FieldPossible`; o projétil só fora do campo do ator; os campos nos anéis 0 a raio−1, à vista do centro e fora das zonas protegidas (o pacífico é perguntado a cada campo) |
| `CreateFieldWall(ator, alvo, mana, alma, tipo, largura)` | `Magic.CreateFieldWall` | como a runa em volta; a direção do ator ao alvo (`Direction`; no campo do ator, `NOROOM` depois da mana); o campo no alvo e largura campos de cada lado, perpendiculares; numa diagonal, mais os campos do meio; à vista do ator e fora das zonas protegidas |
| `DeleteField(ator, alvo, mana, alma)` | `Magic.DeleteField` | se ali não cabe um campo, `NOROOM`; a mana (1 s), apaga os campos mágicos, o efeito 3 |
| `CleanupField(ator, alvo, mana, alma)` | `Magic.CleanupField` | só um campo vizinho no andar (`OUTOFRANGE`); a mana (1 s); apaga o que não é fixo (`UNMOVE`), nem criatura, nem cadáver sem `CORPSETYPE`; o efeito 3 e o bloqueio |
| `CleanupField(ator)` | `Magic.CleanupFieldAhead` | só jogadores (senão o erro); sem o direito 80 ou sem direção válida, nada; senão limpa o campo da frente, sem mana |

### Quirks preservados (fatia 4)
| Quirk | Onde |
|---|---|
| O `CheckAffectedPlayers` vale para qualquer campo, mesmo a parede mágica e o mato | as runas |
| O projétil da runa sai mesmo no campo do ator; nas outras, não | `CreateFieldRune` |
| Os anéis vão até raio−1 (nas formas, até raio) | `MassCreateField` |
| O `NOROOM` da parede no campo do ator vem depois de gastar a mana | `CreateFieldWall` |
| `DeleteField` e `CleanupField` não conferem a linha de tiro | `DeleteField`, `CleanupField` |
| Sem direção válida, o campo da frente é o do próprio ator | `CreateFieldAhead` |

### Emulador (fatia 4)
- O mundo das formas sem o stub do `CreateField` de baixo, com `Create` como stub (`CreateSeq` e `CreateRet`), e os onze tipos novos no catálogo (os oito campos 41 a 48, os dois cadáveres e a pedra), 60 deles no chão. Sorteia o tipo de campo (às vezes 0 ou 6), o raio (0 a 10), a largura, os direitos 67 e 80, as zonas de proteção, os pacíficos, o tipo de mundo, a direção, os resultados de `Create` (`DESTROYED`, `NOROOM`) e de `Delete`, o alvo e o ator NULL.

## 1d. Fatia 5a: mover

Em [`movement.go`](../../internal/game/domain/spell/movement.go). As magias de mover recebem um `MoveEnv`: o `FieldEnv`, o `SearchFreeField` (info.c), `Move` (operate.c), `IdentifyPlayer` (crplayer.c: `0` achou, `-1` nenhum, `-2` mais de um), `GetMarkPosition` (map.c), o virtual `MovePossible`, `SendMessage`, `AnnounceChangedCreature`, o efeito num objeto e o `Log`. Comparar palavras é o `stricmp` (`text.CompareFold`). Mover é sempre `Move(0, objeto, container do campo, -1, false, NONE)`, com o efeito 11. As magias dos administradores são só de jogadores (senão o erro) e, sem o direito, não fazem nada.

| Original | Go | O que faz |
|---|---|---|
| `Teleport(ator, param)` | `Magic.Teleport` | param NULL, o erro. `up`/`down` (direito 52): um andar acima ou abaixo, no campo livre mais perto (a até 1 campo, pulando, qualquer casa; senão `NOROOM`). `fast`, `fastest`, `slow`, `normal` (direito 56): o `MDAct` da velocidade 100, 200 ou 0, o anúncio 4 e o efeito 13. `x,y,z` ou `[x,y,z]` (direito 53): absolutas se as três são positivas e estão no mapa; senão relativas ao ator (fora do mapa, a mensagem "Invalid coordinates."). Outro texto (direito 51): a marca de nome param (sem ela, "There is no mark of this name."), na casa do campo dela |
| `TeleportToCreature(ator, nome)` | `Magic.TeleportToCreature` | direito 50; sem nome, "You must enter a name."; o jogador (`IdentifyPlayer` não exato, com os escondidos só com o direito 14; `PLAYERNOTONLINE`, `NAMEAMBIGUOUS`, outro código o erro); a si mesmo, só o efeito 11; senão o efeito 3 no ator, o campo livre perto do jogador (na casa do campo dele) e o log `banish` |
| `TeleportPlayerToMe(ator, nome)` | `Magic.TeleportPlayerToMe` | direito 58; o jogador vai para o campo livre perto do ator (sem pular), com o efeito 3 onde estava |
| `MagicRope(ator, mana, alma)` | `Magic.MagicRope` | só num buraco de corda (`ROPESPOT`; senão `NOTACCESSIBLE`); a mana (1 s); o ator vai para o campo ao sul, um andar acima; o efeito onde estava |
| `MagicClimbing(ator, mana, alma, dir)` | `Magic.MagicClimbing` | dir NULL, o erro; o campo da frente (sem direção válida, o próprio); `up` (acima do andar 0): o campo de cima do ator sem chão nem `UNPASS` e o `MovePossible` no campo da frente, um acima; `down` (até o andar 14): o campo da frente sem chão nem `UNPASS` e o `MovePossible` um abaixo; nada disso, `NOTACCESSIBLE`; a mana (1 s) e o movimento, com o efeito onde estava |
| `MagicClimbing(ator, dir)` | `Magic.MagicClimbingCommand` | direito 54; a escalada sem mana |

### Quirks preservados (fatia 5a)
| Quirk | Onde |
|---|---|
| Coordenadas com uma delas zero ou negativa são relativas, mesmo as outras sendo absolutas | `Teleport` |
| O `sscanf` aceita espaços antes de cada número e o sinal, e satura no limite do int; o que vem depois do terceiro número é ignorado | `Teleport` |
| Sem campo livre fora de uma zona protegida, o administrador vai assim mesmo para onde o `SearchFreeField` deixou as coordenadas | `TeleportToCreature` |
| Trazer a si mesmo não é tratado: o efeito 3 e o movimento para perto de si | `TeleportPlayerToMe` |
| A corda e a escalada mostram o efeito no campo de onde o ator sai | `MagicRope`, `MagicClimbing` |

### Emulador (fatia 5a)
- O mundo dos campos, com `IdentifyPlayer`, `GetMarkPosition` (stub novo: `qm_data["Marks"]`), o `MovePossible` de `TCreature`, `TPlayer`, `TMonster` e `TNPC` (stubs novos para os dois últimos), o efeito num objeto e o anúncio como stubs; o `SearchFreeField`, as casas e o mapa de verdade, com os jogadores do `JumpPossible` dados pelo stub do `GetCreature(Object)`, como no original. Os buracos de corda (um tipo novo) no chão e sob metade das criaturas. O `Log` é comparado pelo stream `log:`. Sorteia o parâmetro (as palavras em maiúsculas e minúsculas, coordenadas absolutas, relativas, entre colchetes, com espaços, sinais, estouro e lixo, as marcas), os direitos, as respostas do `IdentifyPlayer`, os `MovePossible`, a direção e o resultado do `Move`. O ator está sempre no mapa: sem objeto, o original lê coordenadas que não foram escritas.

## 1e. Fatia 5b: criar

Em [`creation.go`](../../internal/game/domain/spell/creation.go). As magias de criar recebem um `CreateEnv`: o `MoveEnv`, `CreateAtCreature` (operate.c), o container do mapa de um objeto, o virtual `Death`, o `MONSTERPATH`, o `FileExists` e o `LoadMonsterRaid` (crmain.c). Os números do texto são o `strtol` (os espaços, o sinal, a saturação; sem dígitos, 0).

| Original | Go | O que faz |
|---|---|---|
| `CreateThing(ator, param1, param2)` | `Magic.CreateThing` | só jogadores; direito 76; param1 é o número do tipo (acima de 99, um que existe e não é `UNMOVE`) ou, se dá 0, o nome (`GetObjectTypeByName`, só os que se movem); nenhum, "There is no such takeable object."; param2 a quantidade (sem ele, 1; fora de 1 a 100, a mensagem); mais de um só dos `TAKE` ("You may only create one untakeable object."); os `CUMULATIVE` numa pilha, os outros um a um; o efeito 15 no campo |
| `CreateMoney(ator, param)` | `Magic.CreateMoney` | só jogadores; direito 77; de 1 a 1.000.000 (senão a mensagem); as moedas de 10.000, de 100 e de 1, cada uma se há; o efeito 15 |
| `CreateFood(ator, mana, alma)` | `Magic.CreateFood` | a mana (1 s); `rand() % 2 + 1` comidas, cada uma `rand() % 7` da tabela (no formato antigo); o efeito 15 |
| `CreateArrows(ator, mana, alma, tipo, n)` | `Magic.CreateArrows` | a mana (1 s); o tipo 0 a 4 (o grupo antigo 0x5e; outro, o erro depois da mana); n munições; o efeito 13 |
| `SummonCreature(ator, mana, raça, deus)` | `Magic.SummonCreature` | a raça 1 a 511 (senão o erro); deus: o direito 78, sem custo e sem dono; senão um jogador sem o direito não invoca as raças proibidas (`NOTACCESSIBLE`) nem com 2 invocações (`TOOMANYSLAVES`); o campo (`SearchSummonField` a até 2; senão `NOROOM`); a mana mais o custo da raça (2 s, 1 s no PvP sem punição); o monstro e o efeito 13 |
| `SummonCreature(ator, mana, nome, deus)` | `Magic.SummonCreatureByName` | a primeira raça de nome igual (`stricmp`); nenhuma, `CREATURENOTEXISTING` |
| `StartMonsterraid(ator, nome)` | `Magic.StartMonsterraid` | direito 78; o nome em minúsculas (no texto de quem chamou); `<MONSTERPATH>/<nome>.evt`; sem o arquivo, o efeito 3; senão `LoadMonsterRaid(caminho, RoundNr)` e o efeito 13; um erro de texto do arquivo, o efeito 3; um RESULT passa adiante |
| `RaiseDead(ator, alvo, mana, alma)` | `Magic.RaiseDead` | um campo vizinho no andar (`OUTOFRANGE`); o primeiro cadáver de `CORPSETYPE` 1 (senão `NOTUSABLE`); o campo livre mais perto fora de uma zona protegida (`NOROOM`); a mana; apaga o cadáver e cria o esqueleto (raça 33) do ator |
| `MassRaiseDead(ator, alvo, mana, alma, raio)` | `Magic.MassRaiseDead` | à vista (`CANNOTTHROW`); a mana; o projétil 5 até o campo, se não é o do ator; nos anéis 0 a raio à vista do centro: o efeito 13 e cada cadáver de `CORPSETYPE` 1 vira um esqueleto (sem o efeito do monstro) no campo livre mais perto fora das zonas protegidas |
| `KillAllMonsters(ator, efeito, raio)` | `Magic.KillAllMonsters` | um jogador precisa do direito 78; nos anéis 0 a raio em volta do ator, à vista e fora das zonas protegidas: cada monstro (não o ator) com o `print` 3, os pontos de vida a 0 e o `Death`; um objeto de criatura sem criatura, o erro; o efeito no campo |

### Quirks preservados (fatia 5b)
| Quirk | Onde |
|---|---|
| Um tipo pelo nome não passa pelo filtro `UNMOVE` (o nome já só acha os que se movem) | `CreateThing` |
| Os tipos até 99 não são criados pelo número | `CreateThing` |
| O tipo de flecha inválido é conferido depois de gastar a mana | `CreateArrows` |
| O nome da invasão é posto em minúsculas no texto de quem chamou | `StartMonsterraid` |
| O `catch` é só dos erros de texto: um RESULT de `LoadMonsterRaid` passa adiante | `StartMonsterraid` |
| Os cadáveres do campo do alvo são procurados a partir do primeiro objeto; um cadáver sem lugar livre fica | `RaiseDead`, `MassRaiseDead` |

### Emulador (fatia 5b)
- O mundo de mover, com `CreateAtCreature`, `CreateMonster`, `TCreature::Death` e `LoadMonsterRaid` (stub novo, que só lança RESULT: o `catch` de texto não é exercitado) como stubs; o arquivo `mon/orcs.evt` no sistema de arquivos falso e o `MONSTERPATH` escrito; o custo e as raças proibidas sorteados nos dois lados. As zonas de proteção do stub são as do mapa: o `SearchSummonField` lê as do mapa. Às vezes um cadáver que levanta ao lado do ator. Sorteia os parâmetros (números, nomes, sinais, estouro, lixo), os direitos, as invocações do ator, as raças, os resultados de `CreateAtCreature`, `Delete` e `LoadMonsterRaid`, e confere os pontos de vida de todas as criaturas.

## 1f. Fatia 6a: curar

Em [`healing.go`](../../internal/game/domain/spell/healing.go). As magias de curar recebem um `HealEnv`: o `CreateEnv` e o `NotifyAllCreatures` (operate.c). Todas gastam a mana com o atraso de 1 s. Curar é, numa criatura viva (`Get` dos pontos de vida acima de 0), o `Change` dos pontos de vida e o fim da paralisia (o temporizador da velocidade parado, se o `MDAct` dela é negativo).

| Original | Go | O que faz |
|---|---|---|
| `Heal(ator, mana, alma, n)` | `Magic.Heal` | num mundo sem PvP, só um ator pacífico (`NOTACCESSIBLE`); a cura e, se ele está vivo, o efeito 13 |
| `MassHeal(ator, alvo, mana, alma, n, raio)` | `Magic.MassHeal` | à vista (`CANNOTTHROW`); o projétil 5 até o campo, se não é o do ator; nos anéis 0 a raio à vista do centro, o efeito 13 e a cura de cada criatura (num mundo sem PvP, só as pacíficas); um objeto de criatura sem criatura, o erro |
| `HealFriend(ator, nome, mana, alma, n)` | `Magic.HealFriend` | o jogador (`IdentifyPlayer` não exato, com os escondidos; `PLAYERNOTONLINE`, `NAMEAMBIGUOUS`); no andar, a até 7 de lado e 5 de frente (`OUTOFRANGE`); vivo (senão `PLAYERNOTONLINE`); a cura e os efeitos 13 no ator e 15 nele |
| `RefreshMana(ator, mana, alma, n)` | `Magic.RefreshMana` | o `Change` da mana; o efeito 13 |
| `MagicGoStrength(ator, alvo, mana, alma, pct, dur)` | `Magic.MagicGoStrength` | o alvo NULL e o ator NULL, os erros (o alvo antes); um pct negativo não pega numa raça sem paralisia (`NOTACCESSIBLE`) nem, num mundo sem PvP, entre dois pacíficos (`ATTACKNOTALLOWED`); o `MDAct` da velocidade (pct% do `Act`; abaixo de −100%, −20 − `Act`), o temporizador (dur, 10, 10); um pct negativo bloqueia a saída do ator por 60 rodadas (com a zona, contra um jogador); os efeitos 15 no ator e 14 no alvo |
| `Shielding(ator, mana, alma, dur)` | `Magic.Shielding` | o escudo de mana (o temporizador do skill 21: 1, dur, dur); o efeito 13 |
| `NegatePoison(ator, mana, alma, alvo)` | `Magic.NegatePoison` | o veneno do alvo parado (skill 17); o efeito 13 nele |
| `Enlight(ator, mana, alma, nível, dur)` | `Magic.Enlight` | se o nível não é menor que a luz de agora (`TimerValue` do skill 15), a luz (nível, dur/nível, dur/nível); o efeito 13 sempre |
| `Invisibility(ator, mana, alma, dur)` | `Magic.Invisibility` | a roupa 0/0 (o tipo da união zerado) e o temporizador do skill 16 (1, dur, dur); o efeito 13 |
| `CancelInvisibility(ator, alvo, mana, alma, raio)` | `Magic.CancelInvisibility` | à vista (`CANNOTTHROW`); o projétil 5; nos anéis 1 a raio à vista do centro e fora das zonas protegidas, cada invisível (num mundo sem PvP, não os pacíficos) tem o skill 16 parado; sem nada que ainda o deixe invisível, volta à roupa original, com o anúncio 3 e o aviso 2; senão o efeito 4 e, num mundo de PvP sem punição, o primeiro objeto do corpo que dá o skill 16 (no lugar dele) se quebra 1 em 5. Os campos sem um invisível que resiste têm o efeito 13 |

### Quirks preservados (fatia 6a)
| Quirk | Onde |
|---|---|
| Um código do `IdentifyPlayer` fora de 0, −1 e −2 é tomado como 0 | `HealFriend` |
| Um amigo morto é `PLAYERNOTONLINE` | `HealFriend` |
| A cura em área não tem efeito em cada criatura, só no campo | `MassHeal` |
| O anel 0 (o próprio campo do alvo) fica fora | `CancelInvisibility` |
| Só o primeiro objeto que dá a invisibilidade é tentado | `CancelInvisibility` |

### Não reproduzido (fatia 6a)
| Diferença | Por quê |
|---|---|
| A luz de nível 0, com a de agora em 0, divide por zero no original; aqui, o Go entra em pânico | as magias usam níveis positivos |

### Emulador (fatia 6a)
- O mundo de criar, com `NotifyAllCreatures` como stub; as roupas de todas as criaturas sorteadas (visíveis, invisíveis, disfarces, com o tipo nos dois primeiros bytes das cores, como a união do original), os skills (a vida, a paralisia, a luz, a invisibilidade com e sem `MDAct`, o veneno) e os amuletos da ilusão no corpo (no lugar certo e no errado). Confere a criatura e os skills de todas as criaturas.

## 1g. Fatia 6b: mudar

Em [`transform.go`](../../internal/game/domain/spell/transform.go). As magias de mudar recebem um `ChangeEnv`: o `HealEnv`, o `GetName` (info.c) e `ConvinceMonster` e `ChallengeMonster` (crnonpl.c).

| Original | Go | O que faz |
|---|---|---|
| `CreatureIllusion(ator, mana, alma, nome, dur)` | `Magic.CreatureIllusion` | a primeira raça de nome igual (`CREATURENOTEXISTING`); uma sem ilusão, `NOTACCESSIBLE`; a mana (1 s); sem ilusão ativa (o `Get` do skill 16 em 0), a roupa da raça e o temporizador (1, dur, dur); o efeito 13 |
| `ObjectIllusion(ator, mana, alma, obj, dur)` | `Magic.ObjectIllusion` | nem criatura nem `UNMOVE` (`NOTMOVABLE`); a mana; sem ilusão ativa, a roupa 0 com o tipo do objeto (ou o `DISGUISETARGET` de um `DISGUISE`) e o temporizador; o efeito 13 |
| `ChangeData(ator, param)` | `Magic.ChangeData` | só jogadores; direito 76; o objeto da mão direita ou da esquerda (nas duas, "First drop one object."; nenhuma, a primeira `KEYDOOR` do campo do ator; nada, nada); `LIQUIDCONTAINER`: o líquido; `KEY`: o número; `KEYDOOR`: o da fechadura; `CUMULATIVE`: a quantidade de 1 a 100; `RUNE`: as cargas de 1 a 99 (os outros, um valor diferente de 0); senão "You can't change %s in this way."; o efeito 15 |
| `EnchantObject(ator, mana, alma, de, para)` | `Magic.EnchantObject` | o objeto do tipo de na mão direita, senão na esquerda (nenhum, `MAGICITEM`); a mana; a troca de tipo; o efeito 15 |
| `Convince(ator, alvo)` | `Magic.Convince` | só monstros (`ATTACKNOTALLOWED`); um jogador com 2 invocações não (`TOOMANYSLAVES`); num mundo sem PvP, não entre dois pacíficos; uma raça que não se convence, `NOTACCESSIBLE`; a mana é o custo da raça (2 s, 1 s no PvP sem punição); `ConvinceMonster` e os efeitos 13 no ator e 10 no monstro |
| `Challenge(ator, mana, alma, raio)` | `Magic.Challenge` | a mana; nos anéis 0 a raio em volta do ator, à vista dele: o efeito 13 e o desafio ao monstro que é a primeira criatura do campo |

### Quirks preservados (fatia 6b)
| Quirk | Onde |
|---|---|
| Com uma ilusão ativa, a mana é gasta e só o efeito aparece | `CreatureIllusion`, `ObjectIllusion` |
| O disfarce muda só o tipo e as duas primeiras cores da roupa (a união) | `ObjectIllusion` |
| O líquido do recipiente aceita qualquer valor, até 0 | `ChangeData` |
| Nem o ator nem o alvo são conferidos (NULL derruba o original) | `Convince`, `Challenge` |
| Só a primeira criatura de cada campo é desafiada; as zonas protegidas não contam | `Challenge` |

### Emulador (fatia 6b)
- O mundo de curar, com `ConvinceMonster` e `ChallengeMonster` (stubs novos) e `Change` como stubs; os tipos novos no catálogo (o recipiente, a chave, a porta, a runa com cargas e o disfarce), as portas no chão e os objetos nas mãos sorteados; as roupas das raças e as que não aceitam ilusão nem convencer, dos dois lados.

## 1h. Fatia 7: informação e administração

Em [`admin.go`](../../internal/game/domain/spell/admin.go). Recebem um `AdminEnv`: o `ChangeEnv`, o jogador (crplayer.c: a vocação real, os valores de missão, tirar e dar a vocação), as casas (houses.c: as listas de convidados, de subdonos e da porta com nome, expulsar um convidado), a lista para editar (sending.c) e a saída (`TCreature::StartLogout`). São só de jogadores (senão o erro) e, com um direito, sem ele não fazem nada. O jogador de um nome é o `IdentifyPlayer` não exato, com os escondidos só com o direito 14 (`PLAYERNOTONLINE`, `NAMEAMBIGUOUS`; os outros códigos são tomados como achado).

| Original | Go | O que faz |
|---|---|---|
| `FindPerson(ator, mana, alma, nome)` | `Magic.FindPerson` | o jogador (NULL, o erro); a mana (1 s); a até 4 campos (o maior dos eixos): acima, abaixo ou ao lado; mais longe, a direção (`Direction`) e, até 99, o andar; depois "far", e "very far" a partir de 251; a mensagem 22 e o efeito 13 |
| `GetPosition(ator)` | `Magic.GetPosition` | direito 57; a posição na mensagem 19 |
| `GetQuestValue(ator, param)` | `Magic.GetQuestValue` | direito 79; o número 0 a 499 (senão "Invalid quest number.") e o valor |
| `SetQuestValue(ator, p1, p2)` | `Magic.SetQuestValue` | direito 79; o número e o valor |
| `ClearQuestValues(ator)` | `Magic.ClearQuestValues` | direito 79; os 500 valores a 0 |
| `CreateKnowledge(ator, p1, p2)` | `Magic.CreateKnowledge` | direito 79; só p1, positivo: a experiência do nível; senão p2 (positivo) no skill p1 (0 a 24), pelo `Increase` virtual; o efeito 15 |
| `ChangeProfession(ator, param)` | `Magic.ChangeProfession` | direito 73; `male`, `female` (o sexo), `none` (tira a vocação), `knight`, `paladin`, `sorcerer`, `druid` (tira e dá), `promote` (de uma vocação real 1 a 9, a 10); outro, nada; o efeito 13 |
| `EditGuests(ator)` / `EditSubowners(ator)` | `Magic.EditGuests` / `Magic.EditSubowners` | a casa do campo do ator (nenhuma, `NOTACCESSIBLE`); a lista 1 ou 2 para editar |
| `KickGuest(ator, nome)` | `Magic.KickGuest` | o jogador; a casa do campo dele (nenhuma, `NOTACCESSIBLE`); `KickGuest(casa, ator, jogador)` |
| `EditNameDoor(ator)` | `Magic.EditNameDoor` | a primeira porta com nome do campo do ator, senão a do da frente (sem direção válida, o próprio de novo); nenhuma, o `print` 3 e `NOTACCESSIBLE`; a lista 3 da porta |
| `Notation`, `NameLock`, `BanishAccount`, `DeleteAccount`, `BanishCharacter`, `DeleteCharacter`, `IPBanishment`, `SetNameRule` | os mesmos nomes | conferem o ator, o nome e o motivo (os erros) e mandam "Spell is not available any more. Press Ctrl+Y for the dialog." (`SetNameRule`: só "Spell is not available any more.") |
| `KickPlayer(ator, nome)` | `Magic.KickPlayer` | direito 7; o jogador: o efeito 15, a saída forçada já, a mensagem e o log `banish` |
| `HomeTeleport(ator, nome)` | `Magic.HomeTeleport` | o nome vazio, o erro; direito 8; o jogador: o efeito 3, o movimento ao templo (o campo de começo dele), o efeito 13, a mensagem e o log `banish` |

### Quirks preservados (fatia 7)
| Quirk | Onde |
|---|---|
| Os parâmetros NULL só registram o erro, sem exceção | `GetQuestValue`, `SetQuestValue` |
| O ator é conferido antes dos parâmetros, e o tipo depois deles | todas |
| `promote` pergunta a vocação real duas vezes | `ChangeProfession` |
| As punições não punem mais: viraram o diálogo do Ctrl+Y | `Notation` e as outras |

### Emulador (fatia 7)
- O mundo de mudar, com `TPlayer::GetQuestValue`, `SetQuestValue`, `ClearProfession` e `SetProfession`, `ShowGuestList`, `ShowSubownerList` e `ShowNameDoor` (que escrevem o texto de `qm_data`), `SendEditList`, `KickGuest(casa, …)` (stubs novos) e `StartLogout` como stubs; duas casas no mapa e as portas com nome (um tipo novo) no chão, dos dois lados. Sorteia as posições (perto, longe, muito longe, noutro andar, numa casa), a direção, os direitos, a vocação real, as respostas do `IdentifyPlayer` e os parâmetros.

## 1i. Fatia 8a: o apoio de conjurar

Em [`spellbook.go`](../../internal/game/domain/spell/spellbook.go). `Spell` ganha o resto de `TSpellList` (36 bytes, no DWARF): as 10 sílabas, o tipo da runa no formato antigo (`RuneGr`, `RuneNr`), o comentário, a mana, a alma e as cargas. As sílabas são `SpellSyllable` (0 a 40: `al`, `ad`, `ex`, `ut`, `om`, `para`, `ana`, `evo`…); a 6 (`para`) é um parâmetro. Recebem um `CastEnv`: o `AdminEnv` e o `GetPlayer` (crplayer.c).

| Original | Go | O que faz |
|---|---|---|
| `SpellFailed(id)` | `Magic.SpellFailed` | o efeito 3 na criatura (sem ela, o erro) |
| `CharacterRightSpell(id, nr, params)` | `Magic.CharacterRightSpell` | só jogadores: as magias 34, 35, 37, 40, 41, 46, 47, 52, 53, 58, 63, 64, 71 a 74 e 96 a 102 com os textos 2 a 5 da fala (`CreateThing`, `Teleport`, `CreateKnowledge`, `ChangeData`, o teleporte até e de um jogador, a invocação de deus, a posição, o dinheiro, a vocação, as listas da casa, expulsar um convidado, a porta com nome, as missões, limpar o campo da frente, a escalada, matar os monstros com o efeito 18 no raio 2, a invasão) |
| `AccountRightSpell(id, nr, params)` | `Magic.AccountRightSpell` | só jogadores: as magias 57, 60 a 62 e 65 a 70 (as punições, o templo, expulsar), o número de dias pelo `strtol` |
| `TypeOfSpell(s)` | `TypeOfSpell` | as duas primeiras letras: `al` 1, `ad` 2, `ex` 3, `ut` 4, `om` 5; outras (ou NULL), 0 |
| `FindSpell(sílabas)` | `Magic.FindSpell` | a magia que casa, com o `para` casando qualquer sílaba (não o fim), a de menos parâmetros (a primeira no empate); 10 sílabas sem fim não casam |
| `FindSpell(Object)` | `Magic.FindRuneSpell` | a primeira magia cuja runa (`GetNewObjectType`) é o tipo do objeto; não existe ou não é runa, o erro e 0 |
| `GetSpellString(nr, buf)` | `Magic.SpellString` | as duas primeiras sílabas juntas, as outras separadas por espaço (o último caractere cortado) |
| `GetMagicItemDescription(obj, buf, &nível)` | `Magic.MagicItemDescription` | a fórmula e o nível mágico da runa |
| `GetSpellbook(id, buf)` | `Magic.Spellbook` | por nível (1 a 60), "Spells for Level %d", e as magias que ele conhece: a fórmula (sem ela, o erro), " - " e o comentário e a mana (" : var" nas magias 9 e 12, " : 4*Level" na 80); uma linha em branco depois de cada nível |
| `GetSpellLevel(nr)` | `Magic.SpellLevel` | o nível; inválida, o erro e 1 |
| `DeleteRune(obj)` | `Magic.DeleteRune` | uma carga a menos; a última apaga a runa |
| `DrinkPotion(id, obj)` | `Magic.DrinkPotion` | o líquido 10: `RefreshMana` de 100 ± 50; o 11: `Heal` de 50 ± 25 (sem multiplicador, como a magia 0); outro, o erro; o recipiente fica vazio |

### Quirks preservados (fatia 8a)
| Quirk | Onde |
|---|---|
| A busca pela runa chama `GetNewObjectType` para cada magia até achar, com o erro das que não têm conversão | `FindRuneSpell` |
| Sem comentário, o livro não mostra a mana | `Spellbook` |
| O cabeçalho do nível sai mesmo se a única magia dele não tem fórmula | `Spellbook` |
| As magias de direitos de criaturas que não são jogadores não fazem nada | `CharacterRightSpell`, `AccountRightSpell` |

### Não reproduzido (fatia 8a)
| Diferença | Por quê |
|---|---|
| Uma sílaba acima de 40 lê o que vem depois de `SpellSyllable` no original; aqui, o Go entra em pânico | as magias usam só as 41 |
| O buffer NULL de `GetSpellbook` (o erro) não existe em Go | o texto é devolvido |

### Emulador (fatia 8a)
- O mundo da administração, com `GetPlayer` como stub, a lista de magias inteira sorteada e escrita dos dois lados (as sílabas, poucas para repetir fórmulas, com parâmetros e às vezes sem fim; as runas em dois tipos antigos convertidos; os comentários em memória do emulador; o nível, a mana, a alma, as cargas), as runas com cargas e os recipientes com os líquidos no chão. Os textos de saída (`GetSpellString`, `GetMagicItemDescription`, `GetSpellbook`) são comparados pelo buffer.

## 1j. Fatia 8b: conjurar

Em [`cast.go`](../../internal/game/domain/spell/cast.go). Recebem um `SendEnv`: o `CastEnv` e o `SendResult` (sending.c). Os textos da fala são `SpellParams` (char[11][512] no original). As verificações comuns (`checkCast`) são o livro, a conta, o nível, o anel e a próxima magia (`EXHAUSTED`).

| Original | Go | O que faz |
|---|---|---|
| `CastSpell(id, nr, params)` | `Magic.CastSpell` | a criatura (sem ela, o erro); as verificações; uma magia que ataca, de um jogador sem o direito 67 numa zona protegida, `PROTECTIONZONE`; o despacho das magias 1 a 95 (39 delas, cada uma com os números do original: as curas, a velocidade, a invocação, a luz, os leques, achar um jogador, as runas de área no próprio campo, o veneno, a ilusão, a comida, o escudo, a invisibilidade, as flechas, a corda, a escalada, a cura em área e do amigo, levantar os mortos, revelar, encantar, desafiar, o mato à frente); depois de uma que ataca, o bloqueio da saída (sem a zona) |
| `RuneSpell(id, nr)` | `Magic.RuneSpell` | a magia sem runa, o erro; as verificações; cada runa em branco (`RUNE_BLANK`) nas mãos (a direita primeiro) vira a runa, com as cargas, gastando a mana (1 s) de cada vez; nenhuma, `MAGICITEM`; o efeito 14. Um RESULT na mão esquerda depois de a direita dar certo é engolido |
| `CheckForSpell(id, fala)` | `Magic.CheckForSpell` | o tipo (`TypeOfSpell`); as palavras (até 9) num `istringstream`: os espaços (`isSpace`) antes de cada uma, até o espaço (99 letras: a fala inteira é 0) ou entre aspas (até 509); a sílaba de cada uma (a última que casa), ou 6; a magia (`FindSpell`; nenhuma, 0); o despacho pelo tipo (1 direitos de personagem, 2 runa, 3 e 4 falada, 5 direitos de conta). Um RESULT da magia: o efeito 3 (não com `ERROR`), o resultado ao jogador e −tipo |
| `UseMagicItem(id, runa, alvo)` | `Magic.UseMagicItem` | o jogador, a runa e o alvo (os erros); o direito 69, `NOTUSABLE`; a magia da runa; a criatura do campo do alvo (as runas que atacam ficam com a última que não é o próprio jogador, as outras com o próprio jogador ou a primeira); o nível mágico; a próxima magia; as que atacam: a zona protegida do jogador ou do alvo (`PROTECTIONZONE`, sem o direito 67) e o alvo fora do chão (`NOROOM`); o despacho das 31 runas (curar, as runas de alvo e de área, convencer, a ilusão, os campos e as paredes, apagar e limpar campos, o veneno, a paralisia só de druidas, levantar os mortos; as outras, "noch nicht implementiert"); uma carga a menos e o bloqueio da saída. Um RESULT do despacho ou da runa: o efeito 3, o resultado ao jogador, e nada mais |

### Quirks preservados (fatia 8b)
| Quirk | Onde |
|---|---|
| A magia 80 tem o dano × nível / 25 e a mana 4 × nível | `CastSpell` |
| As runas de cura passam mana −1 | `UseMagicItem` |
| A paralisia da runa gasta a mana e a alma da magia (as outras runas, 0) | `UseMagicItem` |
| As palavras são cortadas só no espaço: um tab fica dentro da palavra | `CheckForSpell` |
| O `catch` de `UseMagicItem` cobre a runa gasta: um erro nela vira o resultado ao jogador | `UseMagicItem` |

### Não reproduzido (fatia 8b)
| Diferença | Por quê |
|---|---|
| O original não limpa os textos depois da palavra seguinte à última: uma magia que lê um texto além da fala lê lixo da pilha; aqui, vazio | as fórmulas das magias cobrem os textos que elas leem |

### Emulador (fatia 8b)
- Um `std::istringstream` mínimo em `libstdcxx.py` (a string do `_S_create`, o `basic_stringbuf`, `get()`, `peek()` e `get(char*, n, delim)` com os bits de estado da libstdc++ 3.2), para o `CheckForSpell`. O mundo do apoio de conjurar, com `SendResult` como stub, as runas em branco (um tipo novo) e oito tipos de runa novos, associados em cada mundo a oito runas sorteadas do despacho; as fórmulas de 5 a 7 sílabas; as falas montadas delas (as duas primeiras sílabas juntas ou não, os parâmetros com aspas, aspas vazias, aspas abertas, 99 letras, tabs, maiúsculas, lixo antes e depois).

## 1k. Fatia 9: a lista

Em [`spelllist.go`](../../internal/game/domain/spell/spelllist.go) e [`spelltable.go`](../../internal/game/domain/spell/spelltable.go). A tabela das 99 magias é gerada do asm de `InitSpells` (cada chamada de `CreateSpell`, com o número e as sílabas, e os campos escritos depois dela) pelo script `gen_spells.py`, e conferida inteira no teste. As exceções de texto do original viram erros (`ErrCannotOpenCircles`, `ErrCannotProcessCircles`, `ErrTooManySyllables`).

| Original | Go | O que faz |
|---|---|---|
| `InitCircles()` | `Magic.InitCircles` | apaga os anéis; lê `<DATAPATH>/circles.dat` (sem ele, o erro e "Cannot open"): a largura (1 a 21), a altura (1 a 21) e o centro (fora da faixa, o erro e "Cannot process"), e o anel de cada campo; os anéis 0 a 9 ganham o campo, relativo ao centro |
| `CreateSpell(nr, sílabas…, "")` | `Magic.CreateSpell` | as sílabas que existem (`strcmp`, as outras puladas); a 11ª cai em `RuneGr` e é o erro "Spell has too many syllables" |
| `InitSpells()` | `Magic.InitSpells` | apaga as magias 1 a 255 e cria as 99 do jogo |
| `InitMagic()` | `Magic.InitMagic` | os anéis, as magias e o log `banish` |
| `ExitMagic()` | `Magic.ExitMagic` | nada |

### Quirks preservados (fatia 9)
| Quirk | Onde |
|---|---|
| Um número que não se lê repete o anterior (o `operator>>` não muda o destino, e a falha fica) | `InitCircles` |
| Um anel com mais de 32 campos escreve por cima do resto da tabela (os Y, a contagem, o anel seguinte), na ordem X, contagem, Y | `InitCircles` |
| A magia 0 não é apagada | `InitSpells` |

### Não reproduzido (fatia 9)
| Diferença | Por quê |
|---|---|
| Um anel negativo, ou uma escrita além do fim da tabela, escreve fora dela no original | memória fora da tabela |
| Um cabeçalho ou um primeiro anel que não se leem usam o que estava na pilha; aqui, 0 | memória não inicializada |

### Emulador (fatia 9)
- O mundo das verificações, com `circles.dat` sorteado no sistema de arquivos falso (anéis pela distância ao centro, outros acima de 9, às vezes lixo ou o fim depois do primeiro anel, o cabeçalho fora da faixa, o arquivo ausente) e a lista de magias suja antes de cada operação. A vtable do `ifstream` é uma relocação de cópia da libstdc++ (em `.bss`) que o emulador não preenche: o teste escreve nela o deslocamento da base virtual (0x90), senão o `clear(failbit)` do arquivo ausente cai no lugar errado.

## 2. Dependências
- **Chama:** `CheckRight` (rights), `TPlayer::SpellKnown`, `TPlayer::IsAttackJustified` (crplayer.c), `CountInventoryObjects`, `GetFirstObject` (info.c, map.c), `IsCreaturePlayer` (crmain.c), `TSkill::Get`, `Change`, `Increase` (crskill.c), `random` (utils.c).
- **É chamado por:** o ataque à distância (crcombat.c: `CheckMana`, `ComputeDamage`), as magias e as runas (o resto deste módulo), o combate dos monstros (crnonpl.c).

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MAG-1 | **As verificações:** 20 mundos com 300 operações (6.000), em 2 pedaços. Cobertura de `checks.go`: 100%, menos os erros sem o skill (as criaturas têm sempre os 25) | L2 | pass |
| MAG-2 | **Os impactos:** 20 mundos com 300 operações (6.000), em 2 pedaços. Cobertura de `impacts.go`: 100%, menos o erro do `GetDefendDamage` no dano | L2 | pass |
| MAG-3 | **As formas:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `shapes.go`: 100%, menos os erros dos impactos no meio de uma forma | L2 | pass |
| MAG-4 | **Os campos:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `fields.go`: 100%, menos a direção inválida da parede (o `Direction` dá sempre 0 a 8) | L2 | pass |
| MAG-5a | **Mover:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `movement.go`: 100% | L2 | pass |
| MAG-5b | **Criar:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `creation.go`: 100%, menos o erro de `CreateMonster` (o stub não lança), o corte do caminho, o `catch` de texto e os erros raros depois de achar o cadáver em `RaiseDead` (`NOROOM`, a mana, o `Delete`) | L2 | pass |
| MAG-6a | **Curar:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `healing.go`: 100%, menos o erro do `Delete` no meio de `CancelInvisibility` | L2 | pass |
| Mutação (fatia 6a) | 26 mutantes de `healing.go` (a paralisia, a vida, o pacífico, o efeito, os anéis, o andar e o alcance do amigo, a mana, a raça, os pacíficos, o temporizador, o bloqueio, o escudo, o veneno, a luz, a roupa, o anel 1, a zona protegida, a invisibilidade, o skill, o mundo, o lugar do objeto, a chance, o aviso). **25 detectados.** Não detectado: quebrar o amuleto também no mundo sem PvP (o caso é raro no sorteio) | L2 | pass |
| MAG-6b | **Mudar:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `transform.go`: 100% | L2 | pass |
| MAG-7 | **Informação e administração:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `admin.go`: 100%, menos o jogador NULL e a direção 0 de `FindPerson` (inalcançáveis) | L2 | pass |
| MAG-8a | **O apoio de conjurar:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `spellbook.go`: 100%, menos a runa sem magia (as runas do teste sempre têm alguma) | L2 | pass |
| MAG-8b | **Conjurar:** 20 mundos com 200 operações (4.000), em 2 pedaços. Cobertura de `cast.go`: 100%, menos as falas de 10 sílabas, a runa ou a magia que não existem em `UseMagicItem`, o alvo fora do chão e a runa 4 | L2 | pass |
| MAG-9 | **A lista:** 10 mundos com 40 operações (400), em 2 pedaços, com a tabela dos anéis e a lista de magias inteiras conferidas depois de cada uma. Cobertura de `spelllist.go`: 100%, menos o erro de `InitSpells` (os dados do jogo não o causam) e o estouro de um número | L2 | pass |
| Mutação (fatia 9) | 22 mutantes de `spelllist.go` e `spelltable.go` (apagar os anéis, a largura, a altura, o anel 9, o X, o Y, a ordem das escritas, o estouro, o número que falha, a falha que fica, o `strcmp`, a 11ª sílaba, o `RuneGr`, a magia 1, a magia 0, as cargas, a runa, o erro dos anéis, a mana e as sílabas de uma magia, o Y da tabela, o fim da tabela). **16 detectados.** Equivalentes no teste: a falha que fica (o lixo não sai do lugar) e apagar a magia 0 (o teste não a suja). Não detectados (raros no sorteio): o anel 9, o estouro de um número, um número que falha e o estouro do último anel | L2 | pass |
| Mutação (fatia 8b) | 28 mutantes de `cast.go` (a próxima magia, o tipo do ator, o bloqueio, os números das magias 2, 6, 11, 19, 24, 80 (o divisor e o raio), 48, 84, 94, a mão direita, o `catch` da esquerda, o efeito da runa, o efeito com `ERROR`, os espaços, o corte das palavras, as 99 letras, o −tipo, a vítima das runas que atacam, o direito 69, a zona do jogador, a runa gasta, as runas 21 e 33, a paralisia dos druidas). **23 detectados.** Não detectados (pouco sorteados): o divisor da magia 80 (pego numa rodada anterior do teste, que achou a divergência), o tipo do campo da magia 94, o `catch` da mão esquerda, a vítima entre várias criaturas e a zona protegida do jogador | L2 | pass |
| Mutação (fatia 8a) | 25 mutantes de `spellbook.go` (o efeito, as magias 35, 46, 53, 102, o tipo do ator, o motivo, `KickPlayer`, as duas letras, o fim no parâmetro, o empate, a runa, o espaço, o corte, o nível mágico, a fórmula curta, o comentário, a magia 12, a linha em branco, o nível 1, as cargas, as duas poções, o erro da poção, o recipiente); um não compila. **18 de 24 detectados.** Equivalentes no teste: a invasão do texto 3 ou 4 (só existe um arquivo, que os textos não citam) e o motivo da punição (nunca NULL). Não detectados (pouco sorteados): as magias 35 e 53, o fim de uma fórmula no lugar de um parâmetro e a magia 12 no livro | L2 | pass |
| Mutação (fatia 7) | 26 mutantes de `admin.go` (o nome exato, a distância, perto, acima, longe, muito longe, os nomes das direções, o direito 57, o número da missão, o parâmetro NULL, o valor, a missão 0, o nível, o skill, o sexo, tirar a vocação, a promoção, a casa, a lista 2, a casa do convidado, a porta da frente, a saída, o nome vazio, o movimento, o tipo do ator, o direito 7). **24 detectados.** Não detectados: os limites exatos de longe (99) e de muito longe (251), que o sorteio não acerta | L2 | pass |
| Mutação (fatia 6b) | 25 mutantes de `transform.go` (o temporizador, o primeiro nome, a ilusão, a ilusão ativa, o `UNMOVE`, o disfarce, a união, as duas mãos, a mão esquerda, a porta do campo, a chave, a quantidade, as cargas, a fechadura, o tipo na mão direita, `MAGICITEM`, a troca, o monstro, as invocações, os pacíficos, o atraso, o efeito, o efeito do campo, o desafio, a zona protegida). **24 detectados.** Equivalente: a mão esquerda só sem a direita (as duas já saíram antes) | L2 | pass |
| Mutação (fatia 5b) | 26 mutantes de `creation.go` (a saturação, o nome, o tipo 99, o `UNMOVE`, o limite de 100, o `TAKE`, o `CUMULATIVE`, o dinheiro, as moedas de 100, as comidas, a tabela das comidas e das flechas, a raça, as invocações, o direito 78, o custo, o primeiro nome, as minúsculas, o `CORPSETYPE`, o alcance, o efeito do esqueleto, o projétil, o efeito dos anéis, o pulo, o próprio ator, a zona protegida). **21 detectados.** Equivalente: a saturação a partir de 2^30 (outro dígito já passa de 2^31). Não detectados: as tabelas das comidas e das flechas (o catálogo do teste não converte o formato antigo), o nome dos que se movem e a quantidade 1 de um que não se pega (pouco sorteados) | L2 | pass |
| Mutação (fatia 5a) | 26 mutantes de `movement.go` (o alcance, o efeito, os espaços, o sinal, a saturação, os colchetes, a vírgula, o anúncio, cima e baixo, `normal`, os direitos, a casa da marca, as coordenadas, o `IdentifyPlayer`, `NAMEAMBIGUOUS`, o nome vazio, a si mesmo, a zona protegida, o log, o pulo, a corda, o `UNPASS`, o `MovePossible`, o andar 14, o direito 54). **19 detectados.** Equivalentes: os colchetes (sem eles, o segundo `sscanf` falha como o primeiro) e o terceiro número positivo (o andar 0 não está no mapa). Não detectados, por o mapa de teste ter só o andar 7 e nenhuma casa: os espaços que não são `' '`, cima e baixo trocados, a casa da marca, o campo da corda e o `UNPASS` acima do ator | L2 | pass |
| Mutação (fatia 4) | 26 mutantes de `fields.go` (o campo pacífico, o mato, os campos que ferem, o projétil, a ordem do pacífico, o `FieldPossible`, os campos mágicos apagados, `DESTROYED`, o `FieldPossible` da runa, o projétil no campo do ator, a direção, o direito 67, os anéis, o centro da linha de tiro, o andar do projétil, o passo da parede, a diagonal, os campos do meio, `NOROOM`, o atraso de apagar, a distância da limpeza, as criaturas, o `CORPSETYPE`, a zona do bloqueio, o direito 80); um não compila (o objeto seguinte). **23 de 25 detectados.** Não detectados: o andar no projétil (os alvos do teste estão todos no andar do ator) e o passo (1, −1) em vez de (−1, 1) na parede noroeste (os mesmos campos, com os dois lados trocados de ordem) | L2 | pass |
| Mutação (fatia 3) | 23 mutantes de `shapes.go` (o campo protegido, o objeto seguinte, o efeito, a linha de tiro dos anéis, o raio, o andar e o alcance da vítima, o projétil, o centro, o leque, as direções, a linha do leque, o atraso, os jogadores atingidos, `CANNOTTHROW`, o atraso do golpe, a criatura do campo, `NOCREATURE`, o anel 0, a defesa). **21 detectados.** Equivalente: buscar sempre a criatura do campo no `Combat` (um alvo que é criatura garante uma). Não detectado: o andar da vítima (no mapa do teste, o `ThrowPossible` também recusa o outro andar) | L2 | pass |
| Mutação (fatia 2) | 23 mutantes de `impacts.go` (a base, os pacíficos, a invulnerabilidade, o limite de −100%, o −20, o próprio ator, a defesa e o tipo físico, o campo pacífico, a cura negativa, a paralisia, a agressividade da cura, os temporizadores, o limite da bebedeira, os bits dos skills, a raça, o máximo, a distância da invocação). **23 detectados** | L2 | pass |
| Mutação (fatia 1) | 23 mutantes de `checks.go` (cada limite e direção de `Direction`; o direito 64, o número da conta, a flag premium, os níveis, o objeto, o modo seguro, o jogador atingido, a mana negativa, a mana e a alma, a experiência, a próxima magia, o fator, o teto, o piso, a flag agressiva). **22 detectados**, oito depois de reforçar o teste (os limites da tangente, os objetos de criatura no mapa, os níveis iguais, a mana 1, a hora igual, o fator 101). Equivalente: `d >= 9` contra `d > 9` (d nunca vale 9) | L2 | pass |
