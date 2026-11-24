"""Protocolo JSON por linha (stdin/stdout) usado pelos testes Go.

Cada linha de entrada é um objeto com "op" (e "id" opcional, devolvido igual).
Resposta: {"id":…, "ok":true, …} ou {"id":…, "ok":false, "error":"…"}.

Operações:
  ping
  reset                              recria a máquina (memória limpa)
  set_time  now, tz_offset_s?        relógio de time()/localtime()
  seed      seed                     srand() do RNG glibc
  call      fn, args[], max_instructions?, ret?
            arg: inteiro | {"out":"i32|u32|i16|u16|i8|u8","init":n}
                         | {"str":"texto latin-1"} | {"buf":n} | {"bytes":"hex"}
            ret: "cstr" para ler o char* devolvido em EAX
            resposta: eax, edx, eax_i32, args[] (valores passados, inclusive
            os ponteiros alocados), outs[], output[[stream,texto]], imports[],
            ret_str (com ret="cstr")

Textos são Latin-1: cada caractere do JSON é um byte (U+0000–U+00FF).
  read_global  name, size?           -> hex, u32, i32
  write_global name, u32|i32|bytes(hex)
  read      addr, size               -> hex
  write     addr, bytes(hex)
"""
from __future__ import annotations

import io
import json
import struct
import sys
from typing import Any, Callable

from .machine import EmuError, Machine

_FMT = {"i32": "<i", "u32": "<I", "i16": "<h", "u16": "<H", "i8": "<b", "u8": "<B"}


class Session:
    def __init__(self, factory: Callable[[], Machine]) -> None:
        self.factory = factory
        self.m = factory()

    def handle(self, req: dict[str, Any]) -> dict[str, Any]:
        op = req.get("op")
        fn = getattr(self, f"op_{op}", None)
        if fn is None:
            raise EmuError(f"operação desconhecida: {op}")
        return fn(req)

    def op_ping(self, _req):
        return {}

    def op_reset(self, _req):
        now, tz = self.m.libc.now, self.m.libc.tz_offset_s
        self.m = self.factory()
        self.m.libc.now, self.m.libc.tz_offset_s = now, tz
        return {}

    def op_set_time(self, req):
        self.m.libc.now = int(req["now"])
        if "tz_offset_s" in req:
            self.m.libc.tz_offset_s = int(req["tz_offset_s"])
        return {}

    def op_seed(self, req):
        self.m.libc.rng.seed(int(req["seed"]))
        return {}

    def op_call(self, req):
        m = self.m
        args, outs = [], []
        for a in req.get("args", []):
            if isinstance(a, int):
                args.append(a & 0xFFFFFFFF)
            elif "out" in a:
                fmt = _FMT[a["out"]]
                p = m.malloc(4)
                m.write(p, struct.pack(fmt, a.get("init", 0)) + b"\0" * (4 - struct.calcsize(fmt)))
                args.append(p)
                outs.append((p, "num", fmt))
            elif "str" in a:
                args.append(m.cstring(a["str"]))
            elif "buf" in a:
                p = m.malloc(int(a["buf"]))
                args.append(p)
                outs.append((p, "hex", int(a["buf"])))
            elif "bytes" in a:
                data = bytes.fromhex(a["bytes"])
                p = m.malloc(len(data))
                m.write(p, data)
                args.append(p)
                outs.append((p, "hex", len(data)))
            else:
                raise EmuError(f"argumento inválido: {a}")
        m.libc.output.clear()
        eax, edx = m.call(req["fn"], args, int(req.get("max_instructions", 50_000_000)))
        out_vals = []
        for p, kind, spec in outs:
            if kind == "num":
                out_vals.append(struct.unpack(spec, m.read(p, struct.calcsize(spec)))[0])
            else:
                out_vals.append(m.read(p, spec).hex())
        res = {
            "eax": eax, "edx": edx,
            "eax_i32": struct.unpack("<i", struct.pack("<I", eax))[0],
            "args": args,
            "outs": out_vals,
            "output": [[s, b.decode("latin-1")] for s, b in m.libc.output],
            "imports": m.calls,
        }
        if req.get("ret") == "cstr":  # EAX é um char*: devolve o texto (ou null)
            res["ret_str"] = m.read_cstr(eax).decode("latin-1") if eax else None
        return res

    def op_read_global(self, req):
        addr = self.m.global_addr(req["name"])
        data = self.m.read(addr, int(req.get("size", 4)))
        res = {"addr": addr, "hex": data.hex()}
        if len(data) >= 4:
            res["u32"], res["i32"] = struct.unpack("<I", data[:4])[0], struct.unpack("<i", data[:4])[0]
        return res

    def op_write_global(self, req):
        addr = self.m.global_addr(req["name"])
        if "u32" in req:
            self.m.write(addr, struct.pack("<I", int(req["u32"]) & 0xFFFFFFFF))
        elif "i32" in req:
            self.m.write(addr, struct.pack("<i", int(req["i32"])))
        else:
            self.m.write(addr, bytes.fromhex(req["bytes"]))
        return {}

    def op_read(self, req):
        return {"hex": self.m.read(int(req["addr"]), int(req["size"])).hex()}

    def op_write(self, req):
        self.m.write(int(req["addr"]), bytes.fromhex(req["bytes"]))
        return {}


def serve(factory: Callable[[], Machine], inp=None, out=None) -> None:
    # JSON é UTF-8 nos dois sentidos. Sem isso o Python no Windows lê stdin
    # como cp1252 e corrompe os textos Latin-1 (cada byte vira U+0000–U+00FF).
    if inp is None:
        inp = io.TextIOWrapper(sys.stdin.buffer, encoding="utf-8")
    if out is None:
        out = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", line_buffering=True)
    session = Session(factory)
    out.write(json.dumps({"ready": True}) + "\n")
    out.flush()
    for line in inp:
        line = line.strip()
        if not line:
            continue
        req: dict[str, Any] = {}
        try:
            req = json.loads(line)
            res = {"ok": True, **session.handle(req)}
        except Exception as e:  # noqa: BLE001 — erro vira resposta, o servidor segue vivo
            res = {"ok": False, "error": str(e)}
        if "id" in req:
            res["id"] = req["id"]
        out.write(json.dumps(res) + "\n")
        out.flush()
