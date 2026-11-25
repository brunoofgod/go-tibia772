"""QueryManager falso: substitui TQueryManagerConnection (a conexão com o
banco de contas e casas, por socket) por stubs.

Cada chamada vira uma linha no stream "qm" da saída, em JSON, com os
argumentos já decodificados, para o teste comparar com o que o Go mandaria.
O resultado de cada método vem de LibcState.qm_results (0 = sucesso), que o
servidor configura com a operação qm_set.
"""
from __future__ import annotations

import json
import struct
from typing import TYPE_CHECKING, Callable

if TYPE_CHECKING:
    from .machine import Machine


def _record(m: "Machine", method: str, args: dict) -> int:
    m.libc.output.append(("qm", json.dumps({"method": method, **args}, ensure_ascii=False).encode("latin-1", "replace")))
    return m.libc.qm_results.get(method, 0)


def _ctor(m: "Machine") -> None:
    # TQueryManagerConnection(int bufsize): só zera o objeto (0x30 bytes). Com
    # qm_results["connect"] != 0, o socket (+0x28) fica -1: sem conexão.
    m.write(m.arg(0), b"\0" * 0x30)
    if m.libc.qm_results.get("connect", 0):
        m.write_u32(m.arg(0) + 0x28, 0xFFFFFFFF)
    m.libc.output.append(("qm", json.dumps({"method": "connect", "bufsize": m.arg(1)}).encode()))


def _dtor(m: "Machine") -> None:
    return None


def _s32(v: int) -> int:
    return v - (1 << 32) if v & 0x80000000 else v


def _insert_houses(m: "Machine") -> int:
    n = _s32(m.arg(1))
    ids, names, rents, descs, sizes, xs, ys, zs, towns, guild = (m.arg(i) for i in range(2, 12))

    def i32(base, k):
        return _s32(m.read_u32(base + 4 * k))

    def cstr(p):
        return m.read_cstr(p).decode("latin-1")

    houses = []
    for k in range(max(n, 0)):
        houses.append({
            "id": struct.unpack("<H", m.read(ids + 2 * k, 2))[0],
            "name": cstr(m.read_u32(names + 4 * k)),
            "rent": i32(rents, k),
            "description": cstr(m.read_u32(descs + 4 * k)),
            "size": i32(sizes, k),
            "center": [i32(xs, k), i32(ys, k), i32(zs, k)],  # insertHouses recebe o centro, não a saída
            "town": cstr(towns + 30 * k),
            "guild": m.read(guild + k, 1)[0] != 0,
        })
    return _record(m, "insertHouses", {"count": n, "houses": houses})


def _get_house_owners(m: "Machine") -> int:
    """getHouseOwners(int& n, u16* ids, u32* owners, char[30]* names, int* paid):
    devolve as entradas de qm_data["getHouseOwners"] ([id, dono, nome, pago]),
    no máximo n."""
    count_p, ids, owners, names, paid = (m.arg(i) for i in range(1, 6))
    cap = _s32(m.read_u32(count_p))
    rows = (m.libc.qm_data.get("getHouseOwners") or [])[:max(cap, 0)]
    for k, (hid, owner, name, until) in enumerate(rows):
        m.write(ids + 2 * k, struct.pack("<H", hid))
        m.write_u32(owners + 4 * k, owner & 0xFFFFFFFF)
        m.write(names + 30 * k, name.encode("latin-1")[:29].ljust(30, b"\0"))
        m.write_u32(paid + 4 * k, until & 0xFFFFFFFF)
    m.write_u32(count_p, len(rows))
    return _record(m, "getHouseOwners", {"capacity": cap})


def _load_players(m: "Machine") -> int:
    """loadPlayers(unsigned long min, int& n, char (*names)[30], unsigned long* ids):
    devolve as entradas de qm_data["loadPlayers"] ([id, nome], em ordem de
    ID) com ID >= min, no máximo 10000."""
    lo, count_p, names, ids = (m.arg(i) for i in range(1, 5))
    rows = [r for r in (m.libc.qm_data.get("loadPlayers") or []) if r[0] >= lo][:10000]
    for k, (cid, name) in enumerate(rows):
        m.write(names + 30 * k, name.encode("latin-1")[:29].ljust(30, b"\0"))
        m.write_u32(ids + 4 * k, cid & 0xFFFFFFFF)
    m.write_u32(count_p, len(rows))
    return _record(m, "loadPlayers", {"min": lo})


def overrides() -> dict[str, Callable]:
    return {
        "_ZN23TQueryManagerConnectionC1Ei": _ctor,
        "_ZN23TQueryManagerConnectionC2Ei": _ctor,
        "_ZN23TQueryManagerConnectionD1Ev": _dtor,
        "_ZN23TQueryManagerConnectionD2Ev": _dtor,
        "_ZN23TQueryManagerConnection12insertHousesEiPtPPcPiS2_S3_S3_S3_S3_PA30_cPb": _insert_houses,
        "_ZN23TQueryManagerConnection14getHouseOwnersERiPtPmPA30_cPi": _get_house_owners,
        "_ZN23TQueryManagerConnection11loadPlayersEmRiPA30_cPm": _load_players,
    }
