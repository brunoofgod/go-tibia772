# go-tibia772

[English](README.md) · **Português**

O servidor original do **Tibia 7.72**, de 2006, reconstruído em **Go**.

O go-tibia772 é uma reimplementação feita a partir da decompilação do binário original que vazou, com um objetivo: **se comportar exatamente como ele**, inclusive nos bugs e nas peculiaridades. Correções e melhorias vêm depois, separadas e marcadas.

## Por que este projeto existe

Poucos OT servers mantêm um padrão de qualidade realmente alto, e os que mantêm, como o Canary, continuam em C++. A proposta aqui é outra: **reorganizar o código-fonte e trazê-lo para uma linguagem moderna**. Não é adicionar feature em cima da mesma base, é repensar a estrutura para que ela seja legível e fácil de evoluir.

O **Go** foi escolhido por ser uma linguagem moderna, simples de ler e muito performática. E há um motivo pessoal: trabalho com Go no dia a dia, o que me permite revisar e entender de verdade o código que a IA produz.

A versão **7.72** foi a época em que comecei a jogar. Também é um escopo possível: bem menor e mais fechado que as versões atuais, uma pessoa consegue reconstruir o servidor por inteiro.

## Onde o projeto está

- As **1.611 funções** do binário original estão portadas e verificadas.
- Cerca de **63 mil linhas de Go**, mais **57 mil linhas de testes**.
- Login server e query manager **embutidos** no próprio servidor.
- Sobe com **Docker**, em um único container.
- Aceita o cliente 7.72.

**O que ainda falta:** gravar sessões completas no servidor original, reproduzir no novo e comparar pacote por pacote. E mais gente jogando e quebrando coisas.

## Como rodar

Você só precisa de **Git** e **Docker** (com Docker Compose). Não é necessário instalar o Go.

### 1. Clone o repositório

```bash
git clone https://github.com/brunoofgod/go-tibia772.git
cd go-tibia772
```

### 2. Coloque o tarball na raiz do projeto

O repositório **não traz** os dados do servidor original (mapa, monstros, NPCs etc.). Copie a sua cópia do `tibia-game.tarball.tar.gz`, **sem extrair**, para a raiz do projeto:

```
go-tibia772/
├── docker-compose.yml
├── tibia-game.tarball.tar.gz          # obrigatório
├── realots-schema-inc-players.sql     # opcional
└── ...
```

Se você também tiver o dump `realots-schema-inc-players.sql`, coloque-o no mesmo lugar **antes da primeira subida**: as contas e os personagens virão dele, com as senhas do próprio dump.

> Não tem o tarball? Veja [como rodar com o mundo de teste](#sem-o-tarball-mundo-de-teste).

### 3. Defina a senha da conta inicial

Crie um arquivo `.env`, também na raiz:

```
GAMESERVER_PASSWORD=escolha-uma-senha
```

Sem o dump, a senha é obrigatória.

### 4. Suba o servidor

```bash
docker compose up -d --build
```

Na primeira vez, o Docker monta o mundo a partir do tarball: extrai só o que o jogo usa, prepara a chave RSA e cria a conta inicial. Isso fica salvo em um volume, e nas próximas vezes é só subir.

Para acompanhar os logs:

```bash
docker compose logs -f
```

### 5. Conecte com o cliente

| | |
|---|---|
| Endereço | `localhost` |
| Porta de login | `7171` |
| Porta do jogo | `7172` |
| Conta | `111111` |
| Personagem | `Tibia Player` |
| Senha | a que você definiu no `.env` |

Use o **cliente 7.72** apontado para `localhost`. O servidor usa a **chave RSA original**, então um cliente já modificado com a chave dos OT servers não vai conectar: basta trocar o IP, sem trocar a chave.

Para outras pessoas conectarem, acrescente ao `.env`, antes de subir, o IP que o servidor deve anunciar:

```
GAMESERVER_PUBLIC_IP=seu-ip
```

### Comandos úteis

Parar o servidor (o mapa é gravado e o progresso fica salvo):

```bash
docker compose stop
```

Criar uma conta nova (com o servidor parado):

```bash
docker compose run --rm --entrypoint /gameserver gameserver account create -db /game/save/accounts.db -number 222222 -password "outra-senha"
```

Apagar tudo e recomeçar do zero (**perde contas e progresso**):

```bash
docker compose down -v
```

### Sem o tarball: mundo de teste

Há um mundo sintético, pequeno e sem nenhum dado do servidor original, com a conta `111111` e os personagens `Amy Synth` e `Bob Synth`. Coloque no `.env`:

```
GAMESERVER_EXAMPLE_PASSWORD=escolha-uma-senha
```

E suba:

```bash
docker compose -f docker-compose.synthetic.yml up -d --build
```

Neste mundo a chave RSA é gerada na primeira subida, e o cliente precisa usar essa chave. O módulo público aparece nos logs.

## Game, login server e query manager

Antes de falar do código, vale entender uma coisa: o servidor da CipSoft **não era um programa só**.

### Como era na CipSoft

- **Login server:** a porta de entrada. Recebe a conta e a senha e devolve a mensagem do dia, a lista de personagens e o endereço do mundo.
- **Game server:** o jogo em si. Mapa, criaturas, combate, magias, NPCs, casas.
- **Query manager:** o intermediário do banco de dados. O game server **não fala com banco nenhum**: ele pede tudo ao query manager, por TCP, em um protocolo binário próprio.

```
              1) conta e senha        ┌───────────────┐
        ┌────────────────────────────▶│ login server  │──┐
        │     lista de personagens    └───────────────┘  │
        │                                                ▼
   ┌─────────┐                                   ┌───────────────┐     ┌───────┐
   │ cliente │                                   │ query manager │────▶│ banco │
   └─────────┘                                   └───────────────┘     └───────┘
        │                                                ▲
        │     2) entra no mundo       ┌───────────────┐  │
        └────────────────────────────▶│  game server  │──┘
                                      └───────┬───────┘
                                              └──▶ arquivos (mapa, personagens, monstros, NPCs)
```

Só o game server veio no vazamento. O que se sabe sobre os outros dois vem da forma como o jogo conversa com eles e das reimplementações feitas pela comunidade.

### Como é no go-tibia772

Para quem quer rodar **um** mundo, três processos só aumentam o trabalho. Então os três viraram **um único binário**:

```
                       ┌──────────────── gameserver (um processo) ─────────────────┐
                       │                                                           │
   ┌─────────┐  7171   │  ┌───────────┐                                            │
   │ cliente │─────────┼─▶│   login   │──┐      ┌───────────────┐     ┌────────┐   │
   │         │         │  └───────────┘  ├─────▶│ query manager │────▶│ SQLite │   │
   │         │  7172   │  ┌───────────┐  │      └───────────────┘     └────────┘   │
   │         │─────────┼─▶│   jogo    │──┘                                         │
   └─────────┘         │  └───────────┘                                            │
                       └───────────────────────────────────────────────────────────┘
```

O lado do jogo continua montando as mesmas mensagens do original; a diferença é que quem responde está no mesmo processo. O login server e o query manager foram **escritos do zero**, e as senhas são guardadas com hash.

## O código por dentro

O projeto segue **Clean Architecture**, dividido em três módulos:

- **game:** o mundo e as regras do jogo;
- **session:** contas, login, fila de espera e punições;
- **network:** conexões, criptografia e enquadramento dos pacotes.

Cada módulo tem quatro camadas:

| Camada | O que fica nela |
|---|---|
| `domain` | Entidades e regras puras: fórmulas de dano, magias, monstros, casas. Não sabe que existe rede ou disco. |
| `application` | As ações do jogo: andar, atacar, usar item, conjurar magia, conversar, negociar. |
| `interfaces` | Tradução de formatos: pacotes do cliente e arquivos de mapa, personagem, NPC e monstro. |
| `infrastructure` | O que fala com o mundo externo: sockets, disco, threads, banco de dados. |

**As regras de negócio** ficam em `domain` e `application`. Quer entender como funciona o dano de uma magia? Você não precisa passar por código de rede nem de arquivo.

**Por que dividir assim?** No servidor original tudo conversa com tudo. Com as camadas, cada parte tem um lugar certo e pode ser testada isoladamente. Uma camada só importa as que estão abaixo dela, e o CI quebra o build se alguém desrespeitar isso. O mundo do jogo é alterado por **uma única goroutine**.

```
go-tibia772/
├── cmd/gameserver/      # ponto de entrada
├── internal/
│   ├── kernel/          # o que é compartilhado por todos
│   ├── platform/        # config, logs, detalhes de sistema
│   ├── game/            # domain · application · interfaces · infrastructure
│   ├── session/         # domain · application · interfaces · infrastructure
│   └── network/         # domain · application · interfaces · infrastructure
├── specs/               # as especificações (SDD) e as decisões de arquitetura
├── test/                # testes contra o original e de integração
└── tools/               # emulador, mundo sintético, cliente de teste
```

## Como o projeto foi construído

Com **Spec Driven Development**: nenhum módulo é portado sem uma especificação do que ele faz, para onde vai e como provar que está igual ao original. O porte foi feito com ajuda de agentes de IA.

Comece pelo [índice das specs](specs/README.md):

- [Constituição](specs/00-constitution.md): os princípios que valem para tudo
- [Arquitetura](specs/02-architecture.md): o layout e de onde veio cada pacote
- [Verificação](specs/04-verification.md): os níveis de prova
- [Workflow](specs/05-workflow.md): o ciclo de cada módulo
- [Decisões](specs/decisions/): os ADRs

## Contribuindo

Relatos de comportamento diferente do original são o que mais ajuda. Ao abrir uma issue, diga o que você fez, o que esperava e o que aconteceu, com o trecho do log se houver. **Não anexe** contas, personagens, logs com IPs ou arquivos do servidor original.

Como a regra é fidelidade primeiro, um bug que também existe no original não é "corrigido" em silêncio: ele entra como mudança separada e marcada.

## Aviso legal

Projeto de estudo e preservação, sem fins comerciais. Não tem vínculo com a CipSoft. Tibia é marca da CipSoft GmbH. O servidor original é material proprietário vazado, e nada dele é distribuído aqui.
