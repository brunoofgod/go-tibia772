# Módulo original: `magic.c` (as magias)

- **Status da spec:** em andamento. O módulo são as magias e as runas: a lista delas (`SpellList`, com as palavras, os círculos, os requisitos), as verificações antes de conjurar (o livro, a conta, o nível, a mana), os impactos (dano, cura, velocidade, bebedeira, força, roupa, campo, invocação), as formas (no próprio, na vítima, num círculo, num ângulo), os campos, e cada magia (teletransporte, criar coisas, curar, invisibilidade, ilusão, as de administração). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. As verificações** | `Direction`, `CheckSpellbook`, `CheckAccount`, `CheckLevel`, `CheckRuneLevel`, `CheckMagicItem`, `CheckRing`, `CheckAffectedPlayers`, `CheckMana`, `ComputeDamage`, `IsAggressiveSpell` | **feita** (2026-11-30) |
| 2. Os impactos | `TImpact` e `TDamageImpact`, `TFieldImpact`, `THealingImpact`, `TSpeedImpact`, `TDrunkenImpact`, `TStrengthImpact`, `TOutfitImpact`, `TSummonImpact` | a fazer |
| 3. As formas | `ActorShapeSpell`, `VictimShapeSpell`, `OriginShapeSpell`, `DestinationShapeSpell`, `CircleShapeSpell`, `AngleShapeSpell`, `MassCombat`, `AngleCombat`, `Combat` | a fazer |
| 4. Os campos | `CreateField` (×3), `MassCreateField`, `CreateFieldWall`, `DeleteField`, `CleanupField` (×2) | a fazer |
| 5. Mover e criar | `Teleport`, `TeleportToCreature`, `TeleportPlayerToMe`, `MagicRope`, `MagicClimbing` (×2), `CreateThing`, `CreateMoney`, `CreateFood`, `CreateArrows`, `SummonCreature` (×2), `StartMonsterraid`, `RaiseDead`, `MassRaiseDead`, `KillAllMonsters` | a fazer |
| 6. Curar e mudar | `Heal`, `MassHeal`, `HealFriend`, `RefreshMana`, `MagicGoStrength`, `Shielding`, `NegatePoison`, `Enlight`, `Invisibility`, `CancelInvisibility`, `CreatureIllusion`, `ObjectIllusion`, `ChangeData`, `EnchantObject`, `Convince`, `Challenge` | a fazer |
| 7. Informação e administração | `FindPerson`, `GetPosition`, `GetQuestValue`, `SetQuestValue`, `ClearQuestValues`, `CreateKnowledge`, `ChangeProfession`, `EditGuests`, `EditSubowners`, `KickGuest`, `EditNameDoor`, `Notation`, `NameLock`, `BanishAccount`, `DeleteAccount`, `BanishCharacter`, `DeleteCharacter`, `IPBanishment`, `SetNameRule`, `KickPlayer`, `HomeTeleport` | a fazer |
| 8. Conjurar | `SpellFailed`, `CharacterRightSpell`, `AccountRightSpell`, `CastSpell`, `RuneSpell`, `TypeOfSpell`, `FindSpell` (×2), `GetSpellString`, `GetMagicItemDescription`, `GetSpellbook`, `GetSpellLevel`, `CheckForSpell`, `DeleteRune`, `UseMagicItem`, `DrinkPotion` | a fazer |
| 9. A lista | `InitCircles`, `CreateSpell`, `InitSpells`, `InitMagic`, `ExitMagic` | a fazer |

- **Destino Go:** [`internal/game/domain/spell`](../../internal/game/domain/spell) (o estado do módulo é `spell.Magic`: a `SpellList` e o mapa).
- **Prova:** [`test/differential/magic_test.go`](../../test/differential/magic_test.go) (fatia 1).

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

## 2. Dependências
- **Chama:** `CheckRight` (rights), `TPlayer::SpellKnown`, `TPlayer::IsAttackJustified` (crplayer.c), `CountInventoryObjects`, `GetFirstObject` (info.c, map.c), `IsCreaturePlayer` (crmain.c), `TSkill::Get`, `Change`, `Increase` (crskill.c), `random` (utils.c).
- **É chamado por:** o ataque à distância (crcombat.c: `CheckMana`, `ComputeDamage`), as magias e as runas (o resto deste módulo), o combate dos monstros (crnonpl.c).

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MAG-1 | **As verificações:** 20 mundos com 300 operações (6.000), em 2 pedaços. Cobertura de `checks.go`: 100%, menos os erros sem o skill (as criaturas têm sempre os 25) | L2 | pass |
| Mutação (fatia 1) | 23 mutantes de `checks.go` (cada limite e direção de `Direction`; o direito 64, o número da conta, a flag premium, os níveis, o objeto, o modo seguro, o jogador atingido, a mana negativa, a mana e a alma, a experiência, a próxima magia, o fator, o teto, o piso, a flag agressiva). **22 detectados**, oito depois de reforçar o teste (os limites da tangente, os objetos de criatura no mapa, os níveis iguais, a mana 1, a hora igual, o fator 101). Equivalente: `d >= 9` contra `d > 9` (d nunca vale 9) | L2 | pass |
