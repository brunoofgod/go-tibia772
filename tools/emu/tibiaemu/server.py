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

            arg também: {"callback": n, "cstr": bool | [bool…]} cria um
            ponteiro de função; as chamadas a ele durante cada "call" voltam
            em callbacks[] (n argumentos; char* lidos como texto onde cstr)
            resposta também: thrown {type, value} se o original lançou uma
            exceção C++; exit (código) se chamou exit()

Textos são Latin-1: cada caractere do JSON é um byte (U+0000–U+00FF).
  alloc     size?, bytes?            -> addr (memória persistente)
  restore   fn                       desfaz um override (ex.: _Z5errorPcz)
  qm_set    results? {nome: n}, data? {nome: [...]}   resultados e dados dos stubs
  stub      fn                       instala o stub de gamestubs.py para fn
  os_set    files?, dirs?, env?, clear?, stat_errno?, fopen_fail?, fclose_errno?,
            pipe_fail?, fork_result?, close_errno?, fread_errno?, fopen_fail_write?, rename_errno?, write_limit?,
            errno?                               configura o FakeOS
  os_get                             -> files, writes, execs, dup2s
  read_global  name, size?           -> hex, u32, i32
  write_global name, u32|i32|bytes(hex)
  read      addr, size               -> hex
  readv     regions [[addr, size]...] -> hex [...]
  write     addr, bytes(hex)
"""
from __future__ import annotations

import io
import json
import struct
import sys
from typing import Any, Callable

from .libc import ProcessExit, _release_handle
from .machine import CxxException, EmuError, Machine

_FMT = {"i32": "<i", "u32": "<I", "i16": "<h", "u16": "<H", "i8": "<b", "u8": "<B"}


class Session:
    def __init__(self, factory: Callable[[], Machine]) -> None:
        self.factory = factory
        self.m = factory()
        # Chamadas a callbacks criados por esta sessão, durante a última "call".
        # Fica na sessão (e não na chamada) para cobrir callbacks registrados
        # antes, como o PrintFunction instalado com SetPrintFunction.
        self.callback_log: list[list] = []

    def _make_callback(self, n_args: int, cstr) -> int:
        """cstr: bool (todos os argumentos são char*) ou lista por argumento."""
        flags = cstr if isinstance(cstr, list) else [bool(cstr)] * n_args

        def cb(mm):
            vals = []
            for i in range(n_args):
                v = mm.arg(i)
                if i < len(flags) and flags[i]:
                    v = mm.read_cstr(v).decode("latin-1") if v else None
                vals.append(v)
            self.callback_log.append(vals)
            return 0

        return self.m.callback(cb)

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
            elif "callback" in a:  # ponteiro de função que registra as chamadas
                args.append(self._make_callback(int(a["callback"]), a.get("cstr", False)))
            else:
                raise EmuError(f"argumento inválido: {a}")
        m.libc.output.clear()
        self.callback_log.clear()
        thrown = exited = None
        try:
            eax, edx = m.call(req["fn"], args, int(req.get("max_instructions", 50_000_000)))
        except CxxException as e:
            eax = edx = 0
            thrown = {"type": e.type_name, "value": e.value}
        except ProcessExit as e:
            eax = edx = 0
            exited = e.code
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
            "callbacks": list(self.callback_log),
            "thrown": thrown,
            "exit": exited,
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

    def op_alloc(self, req):
        """Aloca memória persistente (ex.: um objeto usado em várias chamadas)."""
        data = bytes.fromhex(req.get("bytes", ""))
        p = self.m.malloc(max(int(req.get("size", 0)), len(data)))
        self.m.write(p, data)
        return {"addr": p}

    def op_restore(self, req):
        """Volta a executar a função original no lugar de um override."""
        self.m.restore(req["fn"])
        return {}

    def op_qm_set(self, req):
        """Resultado de cada stub (QueryManager falso e gamestubs; 0 =
        sucesso) e, em data, o que os stubs devolvem (ex.: getHouseOwners)."""
        if "results" in req:
            self.m.libc.qm_results = {k: int(v) for k, v in req["results"].items()}
        if "data" in req:
            self.m.libc.qm_data = dict(req["data"])
        return {}

    def op_stub(self, req):
        """Troca uma função de módulo não portado pelo stub de gamestubs.py,
        que registra a chamada no stream "call"."""
        from .gamestubs import STUBS
        self.m.override(req["fn"], STUBS[req["fn"]])
        return {}

    def op_noop(self, req):
        """Troca uma função interna do binário por uma que não faz nada e
        devolve 0 (ex.: ReadMapConfig e LoadMap dentro de InitMap)."""
        self.m.override(req["fn"], lambda _m: 0)
        return {}

    def op_os_set(self, req):
        """Configura o FakeOS: files {caminho: hex}, dirs {caminho: [nomes]}
        e campos simples (stat_errno, fopen_fail, fclose_errno, pipe_fail,
        fork_result, close_errno). Textos em Latin-1."""
        fs = self.m.libc.os
        enc = lambda s: s.encode("latin-1")  # noqa: E731
        if req.get("clear"):  # primeiro limpa, depois aplica o resto do pedido
            fs.files.clear(); fs.dirs.clear(); fs.writes.clear(); fs.execs.clear(); fs.dup2s.clear()
            for h in fs.open_files:  # FILE* esquecidos abertos voltam para a reserva
                _release_handle(self.m, "FILE", h)
            fs.open_files.clear(); fs.read_pos.clear(); fs.streams.clear()
        for path, hexdata in req.get("files", {}).items():
            fs.files[enc(path)] = bytearray(bytes.fromhex(hexdata))
        for path, names in req.get("dirs", {}).items():
            fs.dirs[enc(path)] = [enc(n) for n in names or []]
        for k, v in req.get("env", {}).items():  # null remove a variável
            if v is None:
                fs.env.pop(enc(k), None)
            else:
                fs.env[enc(k)] = enc(v)
        for k in ("stat_errno", "fopen_fail", "fclose_errno", "pipe_fail", "fork_result", "close_errno",
                  "fread_errno", "fopen_fail_write", "rename_errno"):
            if k in req:
                setattr(fs, k, req[k])
        if "write_limit" in req:  # {caminho: bytes}; substitui os limites anteriores
            fs.write_limit = {enc(k): int(v) for k, v in req["write_limit"].items()}
        if "errno" in req:
            self.m.libc.set_errno(int(req["errno"]) & 0xFFFFFFFF)
        return {}

    def op_os_get(self, _req):
        fs = self.m.libc.os
        dec = lambda b: bytes(b).decode("latin-1")  # noqa: E731
        return {
            "files": {dec(k): bytes(v).hex() for k, v in fs.files.items()},
            "open": sorted(dec(p) for p in fs.open_files.values()),
            "writes": {str(k): bytes(v).hex() for k, v in fs.writes.items()},
            "execs": [[dec(a) for a in argv] for argv in fs.execs],
            "dup2s": fs.dup2s,
        }

    def op_read(self, req):
        return {"hex": self.m.read(int(req["addr"]), int(req["size"])).hex()}

    def op_readv(self, req):
        # várias leituras numa chamada só (o custo é o vaivém, não a leitura)
        return {"hex": [self.m.read(int(a), int(n)).hex() for a, n in req["regions"]]}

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
