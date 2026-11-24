"""Stubs de funções de módulos do jogo ainda não portados, instalados sob
demanda (operação stub do servidor).

Cada chamada vira uma linha JSON no stream "call" da saída, com os
argumentos decodificados, e o resultado vem de LibcState.qm_results[nome]
(0 por padrão). Assim o teste confere que o original pediu a mesma coisa
que o Go pediu à porta correspondente.
"""
from __future__ import annotations

import json
from typing import TYPE_CHECKING, Callable

if TYPE_CHECKING:
    from .machine import Machine


def _record(m: "Machine", name: str, args: dict) -> int:
    m.libc.output.append(("call", json.dumps({"fn": name, **args}).encode()))
    return m.libc.qm_results.get(name, 0)


def _kick_guests(m: "Machine") -> None:
    # KickGuests(unsigned short): expulsa quem não é mais convidado (houses.c).
    _record(m, "KickGuests", {"house": m.arg(0) & 0xFFFF})


def _check_right(m: "Machine") -> int:
    # CheckRight(unsigned long char, RIGHT): direito do jogador (info.c).
    return _record(m, "CheckRight", {"char": m.arg(0), "right": m.arg(1)}) & 0xFF


def _use_objects(m: "Machine") -> object:
    """UseObjects(unsigned long creature, Object, Object) (moveuse.c). Os
    objetos chegam por referência. Um resultado diferente de 0 é lançado
    como exceção RESULT, como uma falha de uso no original."""
    code = _record(m, "UseObjects", {"creature": m.arg(0), "obj1": m.read_u32(m.arg(1)), "obj2": m.read_u32(m.arg(2))})
    if code == 0:
        return None
    from .machine import NO_RETURN
    from .unwind import frame_regs
    tinfo = next(a for n, a in m.image.symbols.items() if n.split("@")[0] == "_ZTI6RESULT")
    obj = m.malloc(4)
    m.write_u32(obj, code & 0xFFFFFFFF)
    m.libc.exceptions[obj] = (tinfo, "_ZTI6RESULT", str(code))
    m.unwinder().throw(frame_regs(m), obj, tinfo, "_ZTI6RESULT", str(code))
    return NO_RETURN


def _change(m: "Machine") -> None:
    # Change(Object, INSTANCEATTRIBUTE, unsigned long) (operate.c).
    _record(m, "Change", {"obj": m.read_u32(m.arg(0)), "attr": m.arg(1), "value": m.arg(2)})


STUBS: dict[str, Callable] = {
    "_Z10KickGuestst": _kick_guests,
    "_Z10CheckRightm5RIGHT": _check_right,
    "_Z10UseObjectsm6ObjectS_": _use_objects,
    "_Z6Change6Object17INSTANCEATTRIBUTEm": _change,
}
