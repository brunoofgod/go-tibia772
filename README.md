# go-tibia772

**English** · [Português](README.pt-BR.md)

The original **Tibia 7.72** server, from 2006, rebuilt in **Go**.

go-tibia772 is a reimplementation based on the decompilation of the leaked original binary, with one goal: **to behave exactly like it**, bugs and quirks included. Fixes and improvements come later, kept separate and clearly marked.

## Why this project exists

Few OT servers keep a really high quality bar, and those that do, such as Canary, are still written in C++. The idea here is different: **to reorganize the source code and bring it to a modern language**. It is not about adding features on top of the same base, but about rethinking the structure so it is readable and easy to evolve.

**Go** was chosen because it is a modern language, simple to read and very fast. There is also a personal reason: I work with Go every day, which lets me review and truly understand the code the AI produces.

**7.72** is from the time I started playing. It is also an achievable scope: it is much smaller and more self-contained than current versions, so one person can rebuild the whole server.

## Where the project stands

- All **1,611 functions** of the original binary are ported and verified.
- About **63k lines of Go**, plus **57k lines of tests**.
- Login server and query manager are **built into** the server.
- Runs on **Docker**, in a single container.
- Accepts the 7.72 client.

**Still missing:** recording full sessions on the original server, replaying them on the new one and comparing packet by packet. And more people playing and breaking things.

## Running it

All you need is **Git** and **Docker** (with Docker Compose). You do not need to install Go.

### 1. Clone the repository

```bash
git clone https://github.com/brunoofgod/go-tibia772.git
cd go-tibia772
```

### 2. Put the tarball in the project root

The repository **does not include** the original server data (map, monsters, NPCs and so on). Copy your own `tibia-game.tarball.tar.gz`, **without extracting it**, into the project root:

```
go-tibia772/
├── docker-compose.yml
├── tibia-game.tarball.tar.gz          # required
├── realots-schema-inc-players.sql     # optional
└── ...
```

If you also have the `realots-schema-inc-players.sql` dump, put it in the same place **before the first start**: accounts and characters will come from it, with the passwords in the dump.

> No tarball? See [running the test world](#without-the-tarball-test-world).

### 3. Set the password of the initial account

Create a `.env` file, also in the root:

```
GAMESERVER_PASSWORD=choose-a-password
```

Without the dump, the password is required.

### 4. Start the server

```bash
docker compose up -d --build
```

On the first run, Docker builds the world from the tarball: it extracts only what the game uses, prepares the RSA key and creates the initial account. All of this is saved in a volume, so later runs just start the server.

To follow the logs:

```bash
docker compose logs -f
```

### 5. Connect with the client

| | |
|---|---|
| Address | `localhost` |
| Login port | `7171` |
| Game port | `7172` |
| Account | `111111` |
| Character | `Tibia Player` |
| Password | the one you set in `.env` |

Use the **7.72 client** pointed at `localhost`. The server uses the **original RSA key**, so a client already patched with the OT server key will not connect: change only the IP, not the key.

To let other people connect, add the IP the server should announce to `.env` before starting it:

```
GAMESERVER_PUBLIC_IP=your-ip
```

### Useful commands

Stop the server (the map is saved and progress is kept):

```bash
docker compose stop
```

Create a new account (with the server stopped):

```bash
docker compose run --rm --entrypoint /gameserver gameserver account create -db /game/save/accounts.db -number 222222 -password "another-password"
```

Delete everything and start over (**you lose accounts and progress**):

```bash
docker compose down -v
```

### Without the tarball: test world

There is a small synthetic world, with no data from the original server, with account `111111` and the characters `Amy Synth` and `Bob Synth`. Put this in `.env`:

```
GAMESERVER_EXAMPLE_PASSWORD=choose-a-password
```

Then start it:

```bash
docker compose -f docker-compose.synthetic.yml up -d --build
```

In this world the RSA key is generated on the first start, and the client has to use that key. The public modulus is printed in the logs.

## Game server, login server and query manager

Before talking about the code, one thing is worth knowing: the CipSoft server **was not a single program**.

### How CipSoft did it

- **Login server:** the front door. It receives account and password and returns the message of the day, the character list and the world address.
- **Game server:** the game itself. Map, creatures, combat, spells, NPCs, houses.
- **Query manager:** the database middleman. The game server **does not talk to any database**: it asks the query manager for everything, over TCP, using its own binary protocol.

```
          1) account and password     ┌───────────────┐
        ┌────────────────────────────▶│ login server  │──┐
        │       character list        └───────────────┘  │
        │                                                ▼
   ┌─────────┐                                   ┌───────────────┐     ┌──────────┐
   │ client  │                                   │ query manager │────▶│ database │
   └─────────┘                                   └───────────────┘     └──────────┘
        │                                                ▲
        │     2) enter the world      ┌───────────────┐  │
        └────────────────────────────▶│  game server  │──┘
                                      └───────┬───────┘
                                              └──▶ files (map, characters, monsters, NPCs)
```

Only the game server was part of the leak. What is known about the other two comes from the way the game talks to them and from community reimplementations.

### How go-tibia772 does it

If you want to run **one** world, three processes only add work. So the three became **a single binary**:

```
                       ┌──────────────── gameserver (one process) ─────────────────┐
                       │                                                           │
   ┌─────────┐  7171   │  ┌───────────┐                                            │
   │ client  │─────────┼─▶│   login   │──┐      ┌───────────────┐     ┌────────┐   │
   │         │         │  └───────────┘  ├─────▶│ query manager │────▶│ SQLite │   │
   │         │  7172   │  ┌───────────┐  │      └───────────────┘     └────────┘   │
   │         │─────────┼─▶│   game    │──┘                                         │
   └─────────┘         │  └───────────┘                                            │
                       └───────────────────────────────────────────────────────────┘
```

The game side still builds the same messages as the original; the difference is that whoever answers lives in the same process. The login server and the query manager were **written from scratch**, and passwords are stored hashed.

## Inside the code

The project follows **Clean Architecture**, split into three modules:

- **game:** the world and the game rules;
- **session:** accounts, login, waiting list and punishments;
- **network:** connections, encryption and packet framing.

Each module has four layers:

| Layer | What lives there |
|---|---|
| `domain` | Entities and pure rules: damage formulas, spells, monsters, houses. It does not know network or disk exist. |
| `application` | Game actions: walking, attacking, using items, casting spells, talking, trading. |
| `interfaces` | Format translation: client packets and map, character, NPC and monster files. |
| `infrastructure` | Whatever talks to the outside world: sockets, disk, threads, database. |

**Business rules** live in `domain` and `application`. Want to understand how spell damage works? You do not have to go through network or file code.

**Why split it this way?** In the original server everything talks to everything. With layers, each part has its place and can be tested on its own. A layer only imports the ones below it, and CI breaks the build if anyone breaks that rule. The game world is changed by **a single goroutine**.

```
go-tibia772/
├── cmd/gameserver/      # entry point
├── internal/
│   ├── kernel/          # what everyone shares
│   ├── platform/        # config, logs, system details
│   ├── game/            # domain · application · interfaces · infrastructure
│   ├── session/         # domain · application · interfaces · infrastructure
│   └── network/         # domain · application · interfaces · infrastructure
├── specs/               # the specifications (SDD) and architecture decisions
├── test/                # tests against the original, and integration tests
└── tools/               # emulator, synthetic world, test client
```

## How the project was built

With **Spec Driven Development**: no module is ported without a specification of what it does, where it goes and how to prove it matches the original. The port was done with the help of AI agents.

Start with the [spec index](specs/README.md) (the specs are written in Portuguese):

- [Constitution](specs/00-constitution.md): the principles that apply to everything
- [Architecture](specs/02-architecture.md): the layout and where each package came from
- [Verification](specs/04-verification.md): the levels of proof
- [Workflow](specs/05-workflow.md): the cycle of each module
- [Decisions](specs/decisions/): the ADRs

## Contributing

Reports of behaviour that differs from the original are what helps most. When you open an issue, say what you did, what you expected and what happened, with the log excerpt if you have one. **Do not attach** accounts, characters, logs with IP addresses or files from the original server.

Since fidelity comes first, a bug that also exists in the original is not "fixed" silently: it goes in as a separate, marked change.

## Legal notice

A study and preservation project, with no commercial purpose. It is not affiliated with CipSoft. Tibia is a trademark of CipSoft GmbH. The original server is leaked proprietary material, and none of it is distributed here.
