#!/usr/bin/env python3
"""CLI do emulador do bin/game original.

Exemplos (na raiz do repo):

  python tools/emu/emu.py --bin ../tibia-game.tarball/bin/game imports
  python tools/emu/emu.py --bin ../tibia-game.tarball/bin/game call GetRealTime \
      --now 2006-05-18T15:25:00 --arg out:i32 --arg out:i32
  python tools/emu/emu.py --bin ../tibia-game.tarball/bin/game serve

O caminho do binário também pode vir de TIBIA_GAME_BIN.
"""
from __future__ import annotations

import argparse
import datetime as dt
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from tibiaemu import open_machine  # noqa: E402
from tibiaemu.libc import default_stubs  # noqa: E402
from tibiaemu.server import Session, serve  # noqa: E402


def parse_arg(s: str):
    """inteiro | out:i32 | str:texto | buf:N | bytes:hex"""
    kind, _, val = s.partition(":")
    if not val:
        return int(s, 0)
    if kind == "out":
        return {"out": val}
    if kind == "str":
        return {"str": val}
    if kind == "buf":
        return {"buf": int(val, 0)}
    if kind == "bytes":
        return {"bytes": val}
    raise SystemExit(f"argumento inválido: {s}")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--bin", default=os.environ.get("TIBIA_GAME_BIN"), help="caminho do bin/game original")
    ap.add_argument("--functions-csv", default=None, help="specs/inventory/functions.csv (padrão: do repo)")
    sub = ap.add_subparsers(dest="cmd", required=True)

    sub.add_parser("serve", help="protocolo JSON por linha em stdin/stdout")
    sub.add_parser("imports", help="lista os imports da PLT e se já têm stub")

    c = sub.add_parser("call", help="chama uma função e imprime o resultado em JSON")
    c.add_argument("fn", help="nome do DWARF, símbolo mangled ou endereço 0x…")
    c.add_argument("--arg", action="append", default=[], help="inteiro | out:i32 | str:x | buf:N | bytes:hex")
    c.add_argument("--now", help="data/hora ISO (UTC) para time()/localtime()")
    c.add_argument("--tz-offset", type=int, default=0, help="deslocamento do fuso em segundos")
    c.add_argument("--seed", type=int, help="srand() antes da chamada")
    c.add_argument("--global", dest="globals", action="append", default=[], help="NOME=valor (u32)")

    a = ap.parse_args()
    if not a.bin:
        ap.error("informe --bin ou TIBIA_GAME_BIN")
    factory = lambda: open_machine(a.bin, a.functions_csv)  # noqa: E731

    if a.cmd == "serve":
        serve(factory)
        return 0

    if a.cmd == "imports":
        m = factory()
        stubs = default_stubs()
        names = sorted(m._thunk_names)
        missing = [n for n in names if n not in stubs]
        for n in names:
            print(("ok   " if n in stubs else "--   ") + n)
        print(f"\n{len(names) - len(missing)}/{len(names)} imports com stub", file=sys.stderr)
        return 0

    s = Session(factory)
    if a.now:
        t = dt.datetime.fromisoformat(a.now).replace(tzinfo=dt.timezone.utc)
        s.handle({"op": "set_time", "now": int(t.timestamp()), "tz_offset_s": a.tz_offset})
    if a.seed is not None:
        s.handle({"op": "seed", "seed": a.seed})
    for g in a.globals:
        name, _, val = g.partition("=")
        s.handle({"op": "write_global", "name": name, "u32": int(val, 0)})
    res = s.handle({"op": "call", "fn": a.fn, "args": [parse_arg(x) for x in a.arg]})
    print(json.dumps(res, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
