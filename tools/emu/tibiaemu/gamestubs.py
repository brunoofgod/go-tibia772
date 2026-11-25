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
    """CheckRight(unsigned long char, RIGHT): direito do jogador (info.c).
    Com qm_data["CheckRight"] (uma lista de "id:direito"), o resultado é
    1 para os pares da lista e 0 para o resto; senão, qm_results."""
    code = _record(m, "CheckRight", {"char": m.arg(0), "right": m.arg(1)})
    pairs = m.libc.qm_data.get("CheckRight")
    if pairs is not None:
        return 1 if f"{m.arg(0)}:{m.arg(1)}" in pairs else 0
    return code & 0xFF


def _find_creatures(m: "Machine") -> None:
    """TFindCreatures(int rx, int ry, int cx, int cy, int mask) (crmain.c):
    a busca devolve, em getNext, os IDs de qm_data["TFindCreatures"]."""
    _record(m, "TFindCreatures", {"rx": m.arg(1), "ry": m.arg(2), "cx": m.arg(3), "cy": m.arg(4), "mask": m.arg(5)})
    m.libc.qm_data["_find_next"] = 0


def _find_next(m: "Machine") -> int:
    # TFindCreatures::getNext(): o próximo ID, ou 0 no fim.
    ids = m.libc.qm_data.get("TFindCreatures") or []
    k = m.libc.qm_data.get("_find_next", 0)
    m.libc.qm_data["_find_next"] = k + 1
    return ids[k] if k < len(ids) else 0


def _get_creature_obj(m: "Machine") -> int:
    # GetCreature(Object) (crmain.c): o TCreature de qm_data["GetCreature"] ({objeto: endereço}), ou NULL.
    return (m.libc.qm_data.get("GetCreature") or {}).get(str(m.read_u32(m.arg(0))), 0)


def _get_player(m: "Machine") -> int:
    # GetPlayer(unsigned long) (crplayer.c): o TPlayer de qm_data["GetPlayer"] ({id: endereço}).
    return (m.libc.qm_data.get("GetPlayer") or {}).get(str(m.arg(0)), 0)


def _move(m: "Machine") -> object:
    """Move(unsigned long cr, Object obj, Object dest, int count, bool, Object
    ignore) (operate.c). Os objetos chegam por referência. Um resultado
    diferente de 0 é lançado como RESULT."""
    code = _record(m, "Move", {"cr": m.arg(0), "obj": m.read_u32(m.arg(1)), "dest": m.read_u32(m.arg(2)),
                               "count": m.arg(3) - (1 << 32) if m.arg(3) & 0x80000000 else m.arg(3)})
    return _throw_result(m, code) if code != 0 else None


def _graphical_effect(m: "Machine") -> None:
    # GraphicalEffect(Object, int) (operate.c): o objeto chega por referência.
    _record(m, "GraphicalEffect", {"obj": m.read_u32(m.arg(0)), "effect": m.arg(1)})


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


def _delay_thread(m: "Machine") -> None:
    """DelayThread(int s, int ms) (threads.c). Cada chamada consome a próxima
    entrada de qm_data["DelayThread"]: uma lista de [endereço, valor] que é
    escrita na memória (u32), para simular outra thread mexendo enquanto
    esta espera (ex.: soltar um slot travado)."""
    _record(m, "DelayThread", {"s": m.arg(0), "ms": m.arg(1)})
    acts = m.libc.qm_data.get("DelayThread")
    if acts:
        for addr, val in acts.pop(0):
            m.write_u32(addr, val & 0xFFFFFFFF)


def _create(m: "Machine") -> object:
    """Object Create(Object con, ObjectType type, unsigned long value)
    (operate.c). Devolve Object por valor: arg 0 é onde fica o retorno, e
    quem é chamado desempilha esse ponteiro (ret $4). con e type chegam por
    referência. Um resultado diferente de 0 é lançado como RESULT; senão
    devolve NONE."""
    from unicorn.x86_const import UC_X86_REG_EAX, UC_X86_REG_EIP, UC_X86_REG_ESP
    from .machine import NO_RETURN
    ret = m.arg(0)
    code = _record(m, "Create", {"con": m.read_u32(m.arg(1)), "type": m.read_u32(m.arg(2)), "value": m.arg(3)})
    if code != 0:
        return _throw_result(m, code)
    m.write_u32(ret, 0)
    esp = m.uc.reg_read(UC_X86_REG_ESP)
    m.uc.reg_write(UC_X86_REG_EAX, ret)
    m.uc.reg_write(UC_X86_REG_EIP, m.read_u32(esp))
    m.uc.reg_write(UC_X86_REG_ESP, esp + 8)
    return NO_RETURN


def _throw_result(m: "Machine", code: int) -> object:
    # lança RESULT(code) a partir do stub atual
    from .machine import NO_RETURN
    from .unwind import frame_regs
    tinfo = next(a for n, a in m.image.symbols.items() if n.split("@")[0] == "_ZTI6RESULT")
    obj = m.malloc(4)
    m.write_u32(obj, code & 0xFFFFFFFF)
    m.libc.exceptions[obj] = (tinfo, "_ZTI6RESULT", str(code))
    m.unwinder().throw(frame_regs(m), obj, tinfo, "_ZTI6RESULT", str(code))
    return NO_RETURN


def _send_mails(m: "Machine") -> None:
    # SendMails(TPlayerData*) (mail.c): entrega as cartas do personagem.
    _record(m, "SendMails", {"char": m.read_u32(m.arg(0))})


def _check_state(m: "Machine") -> None:
    # TPlayer::CheckState() (crplayer.c): this é o jogador.
    _record(m, "CheckState", {"cr": m.arg(0)})


def _send_player_data(m: "Machine") -> None:
    # SendPlayerData(TConnection*) (sending.c).
    _record(m, "SendPlayerData", {"conn": m.arg(0)})


def _send_player_skills(m: "Machine") -> None:
    # SendPlayerSkills(TConnection*) (sending.c).
    _record(m, "SendPlayerSkills", {"conn": m.arg(0)})


def _send_message(m: "Machine") -> None:
    """SendMessage(TConnection*, int mode, char* fmt, ...) (sending.c): o
    texto vai já formatado."""
    from .libc import format_c
    text = format_c(m, m.read_cstr(m.arg(2)), m.uc_esp() + 16)
    _record(m, "SendMessage", {"conn": m.arg(0), "mode": m.arg(1), "text": text.decode("latin-1")})


def _announce_changed_creature(m: "Machine") -> None:
    # AnnounceChangedCreature(unsigned long id, int kind) (crmain.c).
    _record(m, "AnnounceChangedCreature", {"id": m.arg(0), "kind": m.arg(1)})


def _check_combat_values(m: "Machine") -> None:
    # TCombat::CheckCombatValues() (crcombat.c): this é o TCombat.
    _record(m, "CheckCombatValues", {"combat": m.arg(0)})


STUBS: dict[str, Callable] = {
    "_Z10KickGuestst": _kick_guests,
    "_Z10CheckRightm5RIGHT": _check_right,
    "_Z10UseObjectsm6ObjectS_": _use_objects,
    "_Z6Change6Object17INSTANCEATTRIBUTEm": _change,
    "_Z11DelayThreadii": _delay_thread,
    "_Z9SendMailsP11TPlayerData": _send_mails,
    "_Z6Create6Object10ObjectTypem": _create,
    "_ZN14TFindCreaturesC1Eiiiii": _find_creatures,
    "_ZN14TFindCreatures7getNextEv": _find_next,
    "_Z9GetPlayerm": _get_player,
    "_Z11GetCreature6Object": _get_creature_obj,
    "_Z4Movem6ObjectS_ibS_": _move,
    "_Z15GraphicalEffect6Objecti": _graphical_effect,
    "_ZN7TPlayer10CheckStateEv": _check_state,
    "_Z14SendPlayerDataP11TConnection": _send_player_data,
    "_Z16SendPlayerSkillsP11TConnection": _send_player_skills,
    "_Z11SendMessageP11TConnectioniPcz": _send_message,
    "_Z23AnnounceChangedCreaturemi": _announce_changed_creature,
    "_ZN7TCombat17CheckCombatValuesEv": _check_combat_values,
}
