# Módulo original: `crskill.c` (skills das criaturas)

- **Status da spec:** em andamento, **103 funções** (2 geradas pelo compilador). O módulo guarda os skills de cada criatura (nível, nível mágico, os de luta, vida, mana, capacidade, velocidade, os temporizadores de veneno, fogo, energia, fome, luz, ilusão e alma) e a lista dos que têm temporizador ligado. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Base, nível e skills de luta** | `GetSkillByName`; `TSkillBase` (construtor, destrutor, `NewSkill`, `SetTimer`, `DelTimer`, `ProcessSkills`); `TSkill` (construtor, destrutor, `Reset`, `Load`, `Save`, `Get`, `GetProgress`, `SetMDAct`, `Set`, `Change`, `Check`, `Process`, `SetTimer`, `DelTimer` e os virtuais padrão); `TSkillLevel`; `TSkillProbe`; `TSkillAdd::Advance`; os destrutores de todas as classes; `__cmath_power` | **feita** (2026-11-25) |
| 2. Skills especiais | `TSkillHitpoints`, `TSkillMana`, `TSkillSoulpoints`, `TSkillCarryStrength` (`Set`), `TSkillGoStrength`, `TSkillLight`, `TSkillIllusion`, `TSkillPoison` (`SetTimer`, `Event`, `Process`, `Reset`), `TSkillFed`, `TSkillBurning`, `TSkillEnergy` (`Event`), `TSkillSoulpoints::TimerValue`, `TSkillBase::SetSkills` (dados da raça), `InitCrskill`/`ExitCrskill` | a fazer; os `Event` dependem de combate, mensagens e do `TPlayer` |

- **Destinos Go:** [`internal/game/domain/skill`](../../internal/game/domain/skill): `Skill` (um `TSkill` com um `Kind` no lugar da classe; os métodos virtuais escolhem pelo `Kind`), `Base` (o `TSkillBase`), `Owner` (a criatura dona: jogador ou não, nome, `CheckState`, `SendPlayerData`, `SendPlayerSkills`, `SendMessage`, `AnnounceChangedCreature`, `CheckCombatValues`), `GetSkillByName` e as contas do x87 (`x87.go`).
- **Prova:** [`test/differential/skill_test.go`](../../test/differential/skill_test.go).

## 1. Fatia 1: base, nível e skills de luta

### Classes e números
| Número | Nome (`GetSkillByName`) | Classe em `NewSkill` |
|---|---|---|
| 0 | level | `TSkillLevel` |
| 1, 6–11, 13 | magiclevel, shielding, distancefighting, swordfighting, clubfighting, axefighting, fistfighting, fishing | `TSkillProbe` |
| 2, 3, 4, 5, 22 | hitpoints, mana, gostrength, carrystrength, soulpoints | `TSkillHitpoints`, `TSkillMana`, `TSkillGoStrength`, `TSkillCarryStrength`, `TSkillSoulpoints` (de `TSkillAdd`) |
| 14–19 | eating, shining, illusion, poison, burning, energy | `TSkillFed`, `TSkillLight`, `TSkillIllusion`, `TSkillPoison`, `TSkillBurning`, `TSkillEnergy` |
| 12, 20, 21, 23, 24 | magicdefense, drunken, manashield (23 e 24 sem nome) | `TSkill` |

### Funções
| Original | Go | O que faz |
|---|---|---|
| `GetSkillByName` | `GetSkillByName` | o número pelo nome exato (maiúsculas contam), ou −1 |
| `TSkillBase::NewSkill(nr, master)` | `Base.NewSkill` | destrói o skill que havia e cria o da classe do número; acima de 24 é erro |
| `TSkillBase::SetTimer(nr, ...)` | `Base.SetTimer` | `DelTimer` e o `SetTimer` virtual; se ele aceitar, o skill vai para o fim da lista |
| `TSkillBase::DelTimer(nr)` | `Base.DelTimer` | o `DelTimer` virtual e a saída da lista (o último vai para o lugar) |
| `TSkillBase::ProcessSkills` | `Base.ProcessSkills` | um passo de cada temporizador; o que acaba sai (o último vem para o lugar e é processado na mesma rodada) |
| `TSkill::Load` / `Save` | `Skill.Load` / `Save` | os 14 valores salvos; `Load` recalcula `LastLevel` e liga o temporizador do dono se `Cycle` não é 0 |
| `TSkill::Get` | `Skill.Get` | `max(Act, Min) + DAct + MDAct` |
| `TSkill::GetProgress` | `Skill.GetProgress` | a porcentagem até o próximo nível, em 64 bits; fora de 0–99 é erro e dá 0 |
| `TSkill::Process` | `Skill.Process` | conta `Count` até 0, então anda `Cycle` um passo para 0 e chama `Event` |
| `TSkillLevel::GetExpForLevel` | `levelExpForLevel` | `((L−6)·L+17)·L−12`, sobre 6, vezes `Delta`, em int32; acima de 500 é −1 |
| `TSkillLevel::Increase` / `Decrease` | `levelIncrease` / `levelDecrease` | soma ou tira experiência, anda os níveis, `Jump` e `SendPlayerData` |
| `TSkillLevel::Jump` | `levelJump` | `Advance` em vida, mana, capacidade e velocidade, `AnnounceChangedCreature(id, 4)`, `CheckCombatValues` e a mensagem 19 ao jogador |
| `TSkillProbe::GetExpForLevel` | `probeExpForLevel` | linear (`(L−Min)·Delta`) até `FactorPercent` 1049; acima, `Delta·(f^(L−Min)−1)/(f−1)` com `f = FactorPercent/1000` |
| `TSkillProbe::Increase` / `Decrease` | `probeIncrease` / `probeDecrease` | como no nível, mas sem passar de `Min` e só atualizando o jogador quando a porcentagem muda |
| `TSkillProbe::Jump` | `probeJump` | atualiza o jogador e manda o texto do skill (o nível mágico com o número) |
| `TSkillProbe::Probe(a, b, inc)` | `Skill.Probe` | `rand()%a` até `Act` e `rand()%100` até `b` |
| `TSkillProbe::ProbeValue(v, inc)` | `Skill.ProbeValue` | `v·(5·Get+50)` vezes a média de dois `rand()%100`, sobre 10000 |
| `TSkillProbe::ChangeSkill(fp, delta)` | `probeChangeSkill` | troca a curva e põe a experiência na mesma proporção entre os novos limites |
| `TSkillAdd::Advance(n)` | `addAdvance` | `Max` e `Act` andam `AddLevel·n` |
| `std::__cmath_power<double>` | `xPower` | potência por quadrados sucessivos, em precisão estendida |

### Precisão do x87
As contas de `TSkillProbe` rodam no x87 em precisão estendida (64 bits de mantissa). `f` vai para double; a potência, as subtrações, a divisão e o produto ficam em estendida; o piso (`frndint` com arredondamento para baixo) vai para double e depois para int32 (`fistp`, que dá 0x80000000 fora da faixa ou com NaN). O Go faz isso com `math/big.Float` de 64 bits, com o expoente limitado ao do formato estendido e NaN e infinitos tratados à parte.

### Quirks preservados
| Quirk | Onde |
|---|---|
| `FactorPercent` de 1001 a 1049 dá o erro "Rechne mit 1000 weiter" e a curva linear; até 999, outro erro e também a linear | `TSkillProbe::GetExpForLevel` |
| `ChangeSkill` usa sempre a curva geométrica, sem conferir `FactorPercent` nem `Delta` (com 1000 a divisão por zero dá 0x80000000) | `TSkillProbe::ChangeSkill` |
| No estouro, `NextLevel` vira a experiência e ela perde 1.000.000 (nível) ou 1.000 (skills); o nível do estouro não conta para o `Jump` | `Increase` |
| `Decrease` do nível com mais que a experiência (e experiência acima de 100.000) só dá erro e não tira nada; a de skills não tem esse limite | `TSkillLevel::Decrease` |
| O nível chama `SendPlayerData` mesmo depois do `Jump`; os skills, não | `Increase` / `Decrease` |
| `TSkillProbe::Jump` com valor negativo atualiza o jogador mas não manda texto; o shield, os de luta e a pesca têm texto sem o número | `TSkillProbe::Jump` |
| `Load` liga o temporizador com `FactorPercent` como quarto argumento | `TSkill::Load` |
| `DelTimer` não limpa a posição que vagou na lista; `ProcessSkills` limpa | `TSkillBase` |

### Não reproduzido
- **Dono nulo:** o estouro de `Increase` lê o nome do dono sem conferir; sem dono, o original cai. No Go é um panic.

### Emulador
- **Stubs:** `TPlayer::CheckState`, `SendPlayerData`, `SendPlayerSkills`, `SendMessage` (com o texto formatado), `AnnounceChangedCreature` e `TCombat::CheckCombatValues` registram a chamada no stream `call`.
- **x87:** o Unicorn começava com a palavra de controle do x87 em 0 (precisão simples). Agora cada chamada começa com 0x37F, como um processo Linux; antes disso, as contas passavam de 2²² com o arredondamento de float.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| SKL-1 | `GetSkillByName` com os 23 nomes, maiúsculas, prefixos, sufixos e vazio | L2 | pass |
| SKL-2 | **80 mundos com 150 operações** (12.000). Três criaturas por mundo (jogador, monstro e skills sem dono), com os 25 skills criados pelo `NewSkill` do original e carregados com valores sorteados. Cada operação num skill sorteado: `Load`/`Save`, `Reset`, `Get`, `GetProgress` (com `LastLevel` qualquer), `SetMDAct`, `Set`, `Change`, `Check`, `Process`, `SetTimer`/`DelTimer` do skill e da base (com números inválidos), `TimerValue`, `Event`, `Jump`, `Increase`/`Decrease` (até o próximo nível, alguns níveis, o estouro, o "zu gross" e o Exp negativo que dá a volta), `GetExpForLevel` (nos limites e extremos), `Advance`, `ChangeSkill` (com valores enormes, potências que estouram e Delta 0), `Probe` e `ProbeValue` com o `rand()` semeado igual, `ProcessSkills` e `NewSkill` por cima de um existente; no fim, o destrutor da base. Os virtuais são chamados pela vtable do objeto. Compara o retorno, os 17 campos e a classe do skill, os ponteiros e a lista de temporizadores da base, as chamadas aos stubs e os erros | L2 | pass |
| Cobertura | 99,0%: faltam `DelTimer` de um skill nulo (`NewSkill` sempre cria) e o `CheckState` de `TSkillProbe::Event` no número 4 (que é `TSkillGoStrength`) | L2 | pass |
| Mutação | 65 mutações: os valores iniciais, o temporizador do `Load` (a condição e a ordem), `LastLevel`, `Save`, `Get`, os limites e a conta de `GetProgress`, o texto "(Unknown", o `CheckState` de `SetMDAct`, `Change`, cada passo de `Process`, `DelTimer`, `Advance` e as classes de `TSkillAdd`, a fórmula e o limite 500 do nível, os dois estouros, o "zu gross", o laço de `Decrease`, os `Advance` e o anúncio do `Jump`, as mensagens, os limites de `FactorPercent`, a precisão (64 bits) e o expoente do x87, o piso, `fistp`, o `Min` de `Decrease`, `Probe`, `ProbeValue`, a proporção do `ChangeSkill`, a lista de temporizadores, `NewSkill` (classes e destruição), os nomes e o destrutor da base. **59 de 59 não equivalentes detectadas**; 21 só no modo completo, 4 delas depois de reforçar o gerador (todos os skills carregados no início, o Exp no limite de 100.000 e negativo, os skills de vida e velocidade conferidos depois do `Jump` e Delta 0 com potências enormes). Equivalentes: `Change` pelo `Set` virtual e `Cycle <= 0` em `Process` (iguais enquanto só há as classes da fatia 1, e `Cycle` nunca é 0 ali); `FactorPercent/1000` e a proporção do `ChangeSkill` em double direto (o arredondamento duplo não muda nada para `FactorPercent` de −5.000 a 400.000, conferido à parte); `fistp` em exatamente 2³¹ (em Go no amd64, `int32(2147483648.0)` também dá 0x80000000) | L2 | pass |
