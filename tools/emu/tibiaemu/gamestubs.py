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


def _seq(m: "Machine", name: str, default: int) -> int:
    """O próximo valor de qm_data[name] (uma lista consumida a cada
    chamada); sem lista, ou com ela vazia, default."""
    seq = m.libc.qm_data.get(name)
    return seq.pop(0) if seq else default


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


def _check_banishment_right(m: "Machine") -> int:
    """CheckBanishmentRight(unsigned long, int reason, int action) (info.c):
    1 para os "id:reason:action" de qm_data["CheckBanishmentRight"], sem
    registrar."""
    key = f"{m.arg(0)}:{_i32(m.arg(1))}:{_i32(m.arg(2))}"
    return 1 if key in (m.libc.qm_data.get("CheckBanishmentRight") or []) else 0


def _channel_subscribed(m: "Machine") -> int:
    """ChannelSubscribed(int channel, unsigned long) (operate.c): 1 para os
    "channel:id" de qm_data["ChannelSubscribed"], sem registrar."""
    key = f"{_i32(m.arg(0))}:{m.arg(1)}"
    return 1 if key in (m.libc.qm_data.get("ChannelSubscribed") or []) else 0


def _get_ambiente(m: "Machine") -> None:
    """GetAmbiente(int& brightness, int& color) (map.c): qm_data["Ambiente"]
    = [brightness, color], sem registrar."""
    b, c = m.libc.qm_data.get("Ambiente") or [0, 0]
    m.write_u32(m.arg(0), b & 0xFFFFFFFF)
    m.write_u32(m.arg(1), c & 0xFFFFFFFF)


def _find_creatures(m: "Machine") -> None:
    """TFindCreatures(int rx, int ry, int cx, int cy, int mask) (crmain.c):
    a busca devolve, em getNext, os IDs de qm_data["TFindCreatures"]."""
    _record(m, "TFindCreatures", {"rx": m.arg(1), "ry": m.arg(2), "cx": m.arg(3), "cy": m.arg(4), "mask": m.arg(5)})
    m.libc.qm_data["_find_next"] = 0


def _find_creatures_near(m: "Machine") -> None:
    """TFindCreatures(int rx, int ry, unsigned long id, int mask) (crmain.c):
    a busca devolve, em getNext, os IDs de qm_data["TFindCreatures"]."""
    _record(m, "TFindCreaturesNear", {"rx": m.arg(1), "ry": m.arg(2), "id": m.arg(3), "mask": m.arg(4)})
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
    code = _seq(m, "MoveSeq", code)  # um resultado por chamada, se houver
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


def _change(m: "Machine") -> object:
    """Change(Object, INSTANCEATTRIBUTE, unsigned long) (operate.c). Lança o
    próximo RESULT de qm_data["ChangeSeq"] (0: não lança)."""
    code = _record(m, "Change", {"obj": m.read_u32(m.arg(0)), "attr": m.arg(1), "value": m.arg(2)})
    code = _seq(m, "ChangeSeq", code)
    return _throw_result(m, code) if code != 0 else None


def _create_pool(m: "Machine") -> object:
    """CreatePool(Object con, ObjectType type, unsigned long liquid)
    (operate.c): con e type por referência; lança o próximo RESULT de
    qm_data["CreatePoolSeq"]."""
    _record(m, "CreatePool", {"con": m.read_u32(m.arg(0)), "type": m.read_u32(m.arg(1)), "liquid": m.arg(2)})
    code = _seq(m, "CreatePoolSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _delete(m: "Machine") -> object:
    """Delete(Object obj, int count) (operate.c): obj por referência; lança
    o próximo RESULT de qm_data["DeleteSeq"]."""
    _record(m, "Delete", {"obj": m.read_u32(m.arg(0)), "count": _i32(m.arg(1))})
    code = _seq(m, "DeleteSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _get_body_object(m: "Machine") -> object:
    """Object GetBodyObject(unsigned long id, int pos) (info.c): o objeto de
    qm_data["BodyObject"]["id:pos"] (ou NONE), devolvido por valor (arg 0 é
    o retorno, que quem é chamado desempilha)."""
    from unicorn.x86_const import UC_X86_REG_EAX, UC_X86_REG_EIP, UC_X86_REG_ESP
    from .machine import NO_RETURN
    ret = m.arg(0)
    obj = (m.libc.qm_data.get("BodyObject") or {}).get(f"{m.arg(1)}:{_i32(m.arg(2))}", 0)
    m.write_u32(ret, obj)
    esp = m.uc.reg_read(UC_X86_REG_ESP)
    m.uc.reg_write(UC_X86_REG_EAX, ret)
    m.uc.reg_write(UC_X86_REG_EIP, m.read_u32(esp))
    m.uc.reg_write(UC_X86_REG_ESP, esp + 8)
    return NO_RETURN


def _random(m: "Machine") -> int:
    """random(int min, int max) (utils.c): registra e devolve o próximo v de
    qm_data["RandomSeq"] posto na faixa (min + v % (max-min+1); com max <
    min, min); sem ele, min."""
    lo, hi = _i32(m.arg(0)), _i32(m.arg(1))
    _record(m, "random", {"min": lo, "max": hi})
    v = _seq(m, "RandomSeq", 0)
    v = lo + v % (hi - lo + 1) if hi >= lo else lo
    return v & 0xFFFFFFFF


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
    devolve o próximo de qm_data["CreateRet"] (ou NONE). qm_data["CreateSeq"]
    dá um resultado por chamada."""
    from unicorn.x86_const import UC_X86_REG_EAX, UC_X86_REG_EIP, UC_X86_REG_ESP
    from .machine import NO_RETURN
    ret = m.arg(0)
    code = _record(m, "Create", {"con": m.read_u32(m.arg(1)), "type": m.read_u32(m.arg(2)), "value": m.arg(3)})
    code = _seq(m, "CreateSeq", code)
    if code != 0:
        return _throw_result(m, code)
    m.write_u32(ret, _seq(m, "CreateRet", 0))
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


def _player_depot(name: str) -> Callable:
    """LoadDepot/SaveDepot(TPlayerData*, int nr, Object con) (crplayer.c):
    registra o personagem (0 com NULL), o depot e o container; lança o
    próximo RESULT de qm_data[name + "Seq"] (0: não lança)."""
    def stub(m: "Machine") -> object:
        pd = m.arg(0)
        _record(m, name, {"char": m.read_u32(pd) if pd else 0, "nr": _i32(m.arg(1)), "con": m.read_u32(m.arg(2))})
        code = _seq(m, name + "Seq", 0)
        return _throw_result(m, code) if code != 0 else None
    return stub


def _get_depot_number(m: "Machine") -> int:
    # GetDepotNumber(char* town) (map.c): qm_data["DepotNumber"][town], ou -1.
    town = m.read_cstr(m.arg(0)).decode("latin-1")
    _record(m, "GetDepotNumber", {"town": town})
    return (m.libc.qm_data.get("DepotNumber") or {}).get(town, -1) & 0xFFFFFFFF


def _get_depot_size(m: "Machine") -> int:
    # GetDepotSize(int nr, bool premium) (map.c): o próximo de qm_data["DepotSizeSeq"] (1 sem).
    _record(m, "GetDepotSize", {"nr": _i32(m.arg(0)), "premium": m.arg(1) & 0xFF})
    return _seq(m, "DepotSizeSeq", 1) & 0xFFFFFFFF


def _first_container_seq(m: "Machine") -> object:
    """Object GetFirstContainerObject(Object con) (map.c): registra e devolve
    o próximo de qm_data["FirstContainerSeq"] (NONE sem), por valor."""
    from unicorn.x86_const import UC_X86_REG_EAX, UC_X86_REG_EIP, UC_X86_REG_ESP
    from .machine import NO_RETURN
    ret = m.arg(0)
    _record(m, "GetFirstContainerObject", {"con": m.read_u32(m.arg(1))})
    m.write_u32(ret, _seq(m, "FirstContainerSeq", 0))
    esp = m.uc.reg_read(UC_X86_REG_ESP)
    m.uc.reg_write(UC_X86_REG_EAX, ret)
    m.uc.reg_write(UC_X86_REG_EIP, m.read_u32(esp))
    m.uc.reg_write(UC_X86_REG_ESP, esp + 8)
    return NO_RETURN


def _skill_value(name: str) -> Callable:
    """Um método de TSkill (this é o skill) que devolve
    qm_data[name][str(this)] (0 sem)."""
    def stub(m: "Machine") -> int:
        return (m.libc.qm_data.get(name) or {}).get(str(m.arg(0)), 0) & 0xFFFFFFFF
    return stub


def _skill_set_timer(m: "Machine") -> None:
    # TSkillBase::SetTimer(unsigned short nr, int cycle, int count, int maxCount, int extra) (crskill.c).
    _record(m, "SetTimer", {"base": m.arg(0), "nr": m.arg(1) & 0xFFFF, "cycle": _i32(m.arg(2)),
                            "count": _i32(m.arg(3)), "maxCount": _i32(m.arg(4)), "extra": _i32(m.arg(5))})


def _copy(m: "Machine") -> object:
    """Object Copy(Object con, Object obj) (operate.c): registra; lança o
    próximo RESULT de qm_data["CopySeq"], senão devolve o próximo de
    qm_data["CopyRet"] (por valor)."""
    _record(m, "Copy", {"con": m.read_u32(m.arg(1)), "obj": m.read_u32(m.arg(2))})
    code = _seq(m, "CopySeq", 0)
    if code != 0:
        return _throw_result(m, code)
    return _return_object(m, _seq(m, "CopyRet", 0))


def _inventory_weight(m: "Machine") -> int:
    # GetInventoryWeight(unsigned long) (info.c): registra; qm_data["InventoryWeight"][id] (0 sem).
    _record(m, "GetInventoryWeight", {"cr": m.arg(0)})
    return (m.libc.qm_data.get("InventoryWeight") or {}).get(str(m.arg(0)), 0) & 0xFFFFFFFF


def _get_date(m: "Machine") -> None:
    # GetDate(int& year, int& cycle, int& day) (time.c): de qm_data["GameDate"].
    for i, v in enumerate(m.libc.qm_data.get("GameDate") or [0, 0, 0]):
        m.write_u32(m.arg(i), v & 0xFFFFFFFF)


def _handle_event(m: "Machine") -> int:
    """HandleEvent(EventType, Object user, Object obj1, Object obj2)
    (moveuse.c): registra; devolve o próximo de qm_data["HandleEventSeq"]."""
    _record(m, "HandleEvent", {"event": m.arg(0), "user": m.read_u32(m.arg(1)), "obj1": m.read_u32(m.arg(2)),
                               "obj2": m.read_u32(m.arg(3))})
    return _seq(m, "HandleEventSeq", 0) & 0xFF


def _may_open_door(m: "Machine") -> int:
    # MayOpenDoor(Object door, TPlayer*) (houses.c): registra; o próximo de qm_data["MayOpenDoorSeq"].
    _record(m, "MayOpenDoor", {"door": m.read_u32(m.arg(0)), "player": m.arg(1)})
    return _seq(m, "MayOpenDoorSeq", 0) & 0xFF


def _new_known_creature(m: "Machine") -> int:
    """TConnection::NewKnownCreature(unsigned long id) (communication.c):
    registra; devolve o próximo de qm_data["NewKnownSeq"] (0 sem)."""
    _record(m, "NewKnownCreature", {"conn": m.arg(0), "id": m.arg(1)})
    return _seq(m, "NewKnownSeq", 0) & 0xFFFFFFFF


def _creature_light(m: "Machine") -> None:
    # GetCreatureLight(unsigned long id, int&, int&) (info.c): qm_data["CreatureLight"][id] = [a, b].
    a, b = (m.libc.qm_data.get("CreatureLight") or {}).get(str(m.arg(0)), [0, 0])
    m.write_u32(m.arg(1), a & 0xFFFFFFFF)
    m.write_u32(m.arg(2), b & 0xFFFFFFFF)


def _creature_mark(name: str) -> Callable:
    """TPlayer::GetPartyMark/GetPlayerkillingMark(TPlayer* other) (crplayer.c):
    qm_data[name]["this:other"] (0 sem), sem registrar."""
    def stub(m: "Machine") -> int:
        return (m.libc.qm_data.get(name) or {}).get(f"{m.arg(0)}:{m.arg(1)}", 0) & 0xFF
    return stub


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


def _ret_sret(m: "Machine", value: int) -> object:
    """Devolve um Object (ou ObjectType) por valor: arg 0 é onde fica o
    retorno, e quem é chamado desempilha esse ponteiro (ret $4)."""
    from unicorn.x86_const import UC_X86_REG_EAX, UC_X86_REG_EIP, UC_X86_REG_ESP
    from .machine import NO_RETURN
    ret = m.arg(0)
    m.write_u32(ret, value & 0xFFFFFFFF)
    esp = m.uc.reg_read(UC_X86_REG_ESP)
    m.uc.reg_write(UC_X86_REG_EAX, ret)
    m.uc.reg_write(UC_X86_REG_EIP, m.read_u32(esp))
    m.uc.reg_write(UC_X86_REG_ESP, esp + 8)
    return NO_RETURN


def _i32(v: int) -> int:
    return v - (1 << 32) if v & 0x80000000 else v


def _get_creature_id(m: "Machine") -> int:
    # GetCreature(unsigned long) (crmain.c): o TCreature de qm_data["GetCreatureID"] ({id: endereço}), ou NULL.
    return (m.libc.qm_data.get("GetCreatureID") or {}).get(str(m.arg(0)), 0)


def _damage(m: "Machine") -> object:
    # TCreature::Damage(TCreature* attacker, int amount, int type) (crcombat.c): this é a vítima.
    # Com qm_data["DamageSeq"], devolve o próximo (um [código] lança o RESULT).
    _record(m, "Damage", {"cr": m.arg(0), "attacker": m.arg(1), "amount": _i32(m.arg(2)), "type": m.arg(3)})
    if "DamageSeq" not in m.libc.qm_data:
        return None
    v = _seq(m, "DamageSeq", 0)
    if isinstance(v, list):
        return _throw_result(m, v[0])
    return v & 0xFFFFFFFF


def _objects(m: "Machine") -> dict:
    # qm_data["Objects"]: {objeto: [próximo, [flags], {atributo: valor}]}
    return m.libc.qm_data.get("Objects") or {}


def _get_first_object(m: "Machine") -> object:
    """GetFirstObject(int x, int y, int z) (map.c): o primeiro objeto de
    qm_data["FirstObject"] ({"x,y,z": objeto}), ou 0 (NONE)."""
    key = f"{_i32(m.arg(1))},{_i32(m.arg(2))},{_i32(m.arg(3))}"
    return _ret_sret(m, (m.libc.qm_data.get("FirstObject") or {}).get(key, 0))


def _get_next_object(m: "Machine") -> object:
    # Object::getNextObject() (map.c): this (arg 1) é o objeto, por referência.
    o = _objects(m).get(str(m.read_u32(m.arg(1))))
    return _ret_sret(m, o[0] if o else 0)


def _get_object_type(m: "Machine") -> object:
    # Object::getObjectType() (map.c): o tipo falso é o próprio objeto.
    return _ret_sret(m, m.read_u32(m.arg(1)))


def _get_flag(m: "Machine") -> int:
    # ObjectType::getFlag(FLAG) (objects.c): this é o tipo falso (o objeto).
    o = _objects(m).get(str(m.read_u32(m.arg(0))))
    return 1 if o and m.arg(1) in o[1] else 0


def _get_type_attribute(m: "Machine") -> int:
    # ObjectType::getAttribute(TYPEATTRIBUTE) (objects.c).
    o = _objects(m).get(str(m.read_u32(m.arg(0))))
    return (o[2].get(str(m.arg(1)), 0) if o else 0) & 0xFFFFFFFF


def _is_protection_zone(m: "Machine") -> int:
    # IsProtectionZone(int x, int y, int z) (map.c): as posições de qm_data["ProtectionZone"].
    key = f"{_i32(m.arg(0))},{_i32(m.arg(1))},{_i32(m.arg(2))}"
    return 1 if key in (m.libc.qm_data.get("ProtectionZone") or []) else 0


def _get_active_profession(m: "Machine") -> int:
    # TPlayer::GetActiveProfession() (crplayer.c): de qm_data["Profession"] ({jogador: profissão}).
    return (m.libc.qm_data.get("Profession") or {}).get(str(m.arg(0)), 0) & 0xFF


def _notify_all_creatures(m: "Machine") -> None:
    # NotifyAllCreatures(Object obj, int type, Object old) (crmain.c): os objetos chegam por referência.
    _record(m, "NotifyAllCreatures", {"obj": m.read_u32(m.arg(0)), "type": m.arg(1), "old": m.read_u32(m.arg(2))})


def _skill_data_at(m: "Machine") -> int:
    """vector<TSkillData>::operator()(int i) (crmain.c): no lugar do vetor
    o teste põe o endereço de um arranjo de TSkillData (28 bytes cada),
    a partir do índice 1."""
    return (m.read_u32(m.arg(0)) + 28 * (_i32(m.arg(1)) - 1)) & 0xFFFFFFFF


def _item_data_at(m: "Machine") -> int:
    """vector<TItemData>::operator()(int i) (crmain.c): no lugar do vetor o
    teste põe o endereço de um arranjo de TItemData (12 bytes cada), a
    partir do índice 1."""
    return (m.read_u32(m.arg(0)) + 12 * (_i32(m.arg(1)) - 1)) & 0xFFFFFFFF


def _cstr(m: "Machine", addr: int) -> str:
    return m.read_cstr(addr).decode("latin-1") if addr else None


def _send_close_request(m: "Machine") -> None:
    # SendCloseRequest(TConnection*) (sending.c).
    _record(m, "SendCloseRequest", {"conn": m.arg(0)})


def _send_buddy_data(m: "Machine") -> None:
    # SendBuddyData(TConnection*, unsigned long id, char* name, bool online) (sending.c).
    _record(m, "SendBuddyData", {"conn": m.arg(0), "id": m.arg(1), "name": _cstr(m, m.arg(2)), "online": m.arg(3) & 0xFF})


def _send_buddy_status(m: "Machine") -> None:
    # SendBuddyStatus(TConnection*, unsigned long id, bool online) (sending.c).
    _record(m, "SendBuddyStatus", {"conn": m.arg(0), "id": m.arg(1), "online": m.arg(2) & 0xFF})


def _send_talk(m: "Machine") -> None:
    # SendTalk(TConnection*, unsigned long id, char* name, int mode, char* text, int data) (sending.c).
    _record(m, "SendTalk", {"conn": m.arg(0), "id": m.arg(1), "name": _cstr(m, m.arg(2)), "mode": _i32(m.arg(3)),
                            "text": _cstr(m, m.arg(4)), "data": _i32(m.arg(5))})


def _playerlist_order(m: "Machine") -> None:
    """PlayerlistOrder(int n, char* names, int* levels, int* professions)
    (writer.c): os nomes têm 30 bytes cada."""
    n = _i32(m.arg(0))
    names = [_cstr(m, m.arg(1) + 30 * i) for i in range(max(n, 0))]
    levels = [_i32(m.read_u32(m.arg(2) + 4 * i)) for i in range(max(n, 0))]
    profs = [_i32(m.read_u32(m.arg(3) + 4 * i)) for i in range(max(n, 0))]
    _record(m, "PlayerlistOrder", {"n": n, "names": names, "levels": levels, "professions": profs})


def _get_dynamic_string(m: "Machine") -> int:
    # GetDynamicString(unsigned long) (strings.c): o texto de qm_data["DynamicString"] ({id: texto}), numa cópia nova.
    return m.cstring((m.libc.qm_data.get("DynamicString") or {}).get(str(m.arg(0)), ""))


def _move_possible(m: "Machine") -> int:
    """TCreature::MovePossible(int x, int y, int z, bool, bool) (virtual):
    registra e devolve 1 para os campos de qm_data["MovePossible"]
    (["x,y,z", ...])."""
    x, y, z = _i32(m.arg(1)), _i32(m.arg(2)), _i32(m.arg(3))
    _record(m, "MovePossible", {"cr": m.arg(0), "x": x, "y": y, "z": z, "execute": m.arg(4) & 0xFF, "jump": m.arg(5) & 0xFF})
    return 1 if f"{x},{y},{z}" in (m.libc.qm_data.get("MovePossible") or []) else 0


def _block_logout(m: "Machine") -> None:
    # TCreature::BlockLogout(int delay, bool pz) (crmain.c): this é a criatura.
    _record(m, "BlockLogout", {"cr": m.arg(0), "delay": _i32(m.arg(1)), "pz": m.arg(2) & 0xFF})


def _is_invited_to_party(m: "Machine") -> int:
    """IsInvitedToParty(unsigned long guest, unsigned long host) (operate.c):
    registra e devolve 1 para os pares "guest:host" de qm_data["Invited"]."""
    _record(m, "IsInvitedToParty", {"guest": m.arg(0), "host": m.arg(1)})
    return 1 if f"{m.arg(0)}:{m.arg(1)}" in (m.libc.qm_data.get("Invited") or []) else 0


def _increment_newbies_online(m: "Machine") -> None:
    # IncrementNewbiesOnline() (shm.c).
    _record(m, "IncrementNewbiesOnline", {})


def _print_level(m: "Machine") -> None:
    """print(int level, char* fmt, ...) (utils.c), no lugar do original
    quando o teste quer ver o nível: registra nível e texto formatado."""
    from .libc import format_c
    text = format_c(m, m.read_cstr(m.arg(1)), m.uc_esp() + 12)
    _record(m, "print", {"level": _i32(m.arg(0)), "text": text.decode("latin-1")})


def _send_player_state(m: "Machine") -> None:
    # SendPlayerState(TConnection*, unsigned char state) (sending.c).
    _record(m, "SendPlayerState", {"conn": m.arg(0), "state": m.arg(1) & 0xFF})


def _decrement_newbies_online(m: "Machine") -> None:
    # DecrementNewbiesOnline() (shm.c).
    _record(m, "DecrementNewbiesOnline", {})


def _known_creature(m: "Machine") -> int:
    """TConnection::KnownCreature(unsigned long id, bool) (communication.c):
    registra e devolve o valor de qm_data["Known"] ({"conn:id": n}), 0 sem."""
    _record(m, "KnownCreature", {"conn": m.arg(0), "id": m.arg(1), "flag": m.arg(2) & 0xFF})
    return (m.libc.qm_data.get("Known") or {}).get(f"{m.arg(0)}:{m.arg(1)}", 0)


def _send_creature_skull(m: "Machine") -> None:
    # SendCreatureSkull(TConnection*, unsigned long id) (sending.c).
    _record(m, "SendCreatureSkull", {"conn": m.arg(0), "id": m.arg(1)})


def _punishment_order(m: "Machine") -> None:
    """PunishmentOrder(TCreature* gm, char* name, char* ip, int reason, int
    action, char* comment, int number, vector*, unsigned long, bool)
    (writer.c)."""
    _record(m, "PunishmentOrder", {"gm": m.arg(0), "name": _cstr(m, m.arg(1)), "ip": _cstr(m, m.arg(2)),
                                   "reason": _i32(m.arg(3)), "action": _i32(m.arg(4)), "comment": _cstr(m, m.arg(5)),
                                   "number": _i32(m.arg(6)), "statements": m.arg(7), "statement": m.arg(8),
                                   "ipban": m.arg(9) & 0xFF})


def _add_buddy_order(m: "Machine") -> None:
    # AddBuddyOrder(TCreature*, unsigned long id) (writer.c).
    _record(m, "AddBuddyOrder", {"cr": m.arg(0), "id": m.arg(1)})


def _remove_buddy_order(m: "Machine") -> None:
    # RemoveBuddyOrder(TCreature*, unsigned long id) (writer.c).
    _record(m, "RemoveBuddyOrder", {"cr": m.arg(0), "id": m.arg(1)})


def _send_result(m: "Machine") -> None:
    # SendResult(TConnection*, RESULT) (sending.c).
    _record(m, "SendResult", {"conn": m.arg(0), "result": _i32(m.arg(1))})


def _send_close_container(m: "Machine") -> None:
    # SendCloseContainer(TConnection*, int window) (sending.c).
    _record(m, "SendCloseContainer", {"conn": m.arg(0), "window": _i32(m.arg(1))})


def _check_inventory_place(m: "Machine") -> object:
    """CheckInventoryPlace(ObjectType, Object con, Object ignore) (operate.c):
    os três chegam por referência. qm_data["CheckInventoryPlaceSeq"] dá o
    resultado de cada chamada (senão qm_results); um diferente de 0 é
    lançado como RESULT."""
    code = _record(m, "CheckInventoryPlace", {"type": m.read_u32(m.arg(0)), "con": m.read_u32(m.arg(1)),
                                              "ignore": m.read_u32(m.arg(2))})
    code = _seq(m, "CheckInventoryPlaceSeq", code)
    return _throw_result(m, code) if code != 0 else None


def _send_set_inventory(m: "Machine") -> None:
    # SendSetInventory(TConnection*, int pos, Object) (sending.c): o objeto chega por referência.
    _record(m, "SendSetInventory", {"conn": m.arg(0), "pos": _i32(m.arg(1)), "obj": m.read_u32(m.arg(2))})


def _send_close_trade(m: "Machine") -> None:
    # SendCloseTrade(TConnection*) (sending.c).
    _record(m, "SendCloseTrade", {"conn": m.arg(0)})


def _recorder(name: str, *fields: tuple[str, str]) -> Callable:
    """Um stub que só registra a chamada: cada campo é (nome, tipo), com o
    tipo "u32", "i32", "u8" (bool), "ref" (u32 por referência) ou "str" (char*)."""
    def stub(m: "Machine") -> None:
        args = {}
        for i, (n, kind) in enumerate(fields):
            v = m.arg(i)
            if kind == "i32":
                v = _i32(v)
            elif kind == "u8":
                v &= 0xFF
            elif kind == "ref":
                v = m.read_u32(v)
            elif kind == "str":
                v = m.read_cstr(v).decode("latin-1")
            args[n] = v
        _record(m, name, args)
    return stub


def _throwing(name: str) -> Callable:
    """Um stub de método sem argumentos (this) que registra a chamada e lança
    o próximo RESULT de qm_data[name + "Seq"] (0: não lança)."""
    def stub(m: "Machine") -> object:
        _record(m, name, {"cr": m.arg(0)})
        code = _seq(m, name + "Seq", 0)
        return _throw_result(m, code) if code != 0 else None
    return stub


def _set_on_map(m: "Machine") -> object:
    """TCreature::SetOnMap() (cract.c): registra; lança o próximo RESULT de
    qm_data["SetOnMapSeq"] (0: não lança) e devolve o próximo de
    qm_data["SetOnMapRet"] (1 sem)."""
    _record(m, "SetOnMap", {"cr": m.arg(0)})
    code = _seq(m, "SetOnMapSeq", 0)
    if code != 0:
        return _throw_result(m, code)
    return _seq(m, "SetOnMapRet", 1) & 0xFF


def _monsterhome_in_range(m: "Machine") -> int:
    """MonsterhomeInRange(int home, int x, int y, int z) (crnonpl.c):
    registra e devolve o próximo de qm_data["MonsterhomeInRangeSeq"] (1 sem)."""
    _record(m, "MonsterhomeInRange", {"home": _i32(m.arg(0)), "x": _i32(m.arg(1)), "y": _i32(m.arg(2)),
                                      "z": _i32(m.arg(3))})
    return _seq(m, "MonsterhomeInRangeSeq", 1) & 0xFF


def _get_house_id(m: "Machine") -> int:
    """GetHouseID(x, y, z) (map.c): registra e devolve o próximo de
    qm_data["GetHouseID"] (0 sem)."""
    _record(m, "GetHouseID", {"x": _i32(m.arg(0)), "y": _i32(m.arg(1)), "z": _i32(m.arg(2))})
    return _seq(m, "GetHouseID", 0) & 0xFFFF


def _get_mark_position(m: "Machine") -> int:
    """GetMarkPosition(char* name, int& x, int& y, int& z) (map.c): registra;
    se name está em qm_data["Marks"] (nome -> [x, y, z]), escreve a posição
    e devolve 1; senão 0."""
    name = m.read_cstr(m.arg(0)).decode("latin-1")
    _record(m, "GetMarkPosition", {"name": name})
    p = (m.libc.qm_data.get("Marks") or {}).get(name)
    if not p:
        return 0
    for i in range(3):
        m.write_u32(m.arg(1 + i), p[i] & 0xFFFFFFFF)
    return 1


def _quest_value(m: "Machine") -> int:
    """TPlayer::GetQuestValue(int nr) (crplayer.c): registra e devolve o
    próximo de qm_data["GetQuestValueSeq"] (0 sem)."""
    _record(m, "GetQuestValue", {"cr": m.arg(0), "nr": _i32(m.arg(1))})
    return _seq(m, "GetQuestValueSeq", 0) & 0xFFFFFFFF


def _list_text(name: str, arg0: str) -> Callable:
    """ShowGuestList/ShowSubownerList(unsigned short, TPlayer*, char* buf) e
    ShowNameDoor(Object, TPlayer*, char* buf) (houses.c): registram e escrevem
    em buf o texto de qm_data[name] (vazio sem)."""
    def stub(m: "Machine") -> None:
        first = m.arg(0) & 0xFFFF if arg0 == "house" else m.read_u32(m.arg(0))
        _record(m, name, {arg0: first, "cr": m.arg(1)})
        text = (m.libc.qm_data.get(name) or "").encode("latin-1")
        m.write(m.arg(2), text + bytes(1))
    return stub


def _house_text(name: str) -> Callable:
    """GetHouseName / GetHouseOwner(id) (houses.c): registra e devolve o
    próximo texto de qm_data[name] (None: NULL)."""
    def stub(m: "Machine") -> int:
        _record(m, name, {"id": m.arg(0) & 0xFFFF})
        text = _seq(m, name, None)
        if text is None:
            return 0
        return _malloc_text(m, text)
    return stub


def _malloc_text(m: "Machine", text: str) -> int:
    data = text.encode("latin-1") + bytes(1)
    a = m.malloc(len(data))
    m.write(a, data)
    return a


def _may_open_channel(m: "Machine") -> int:
    """MayOpenChannel(unsigned long) (operate.c): 1 para os ids de
    qm_data["MayOpenChannel"], sem registrar."""
    return 1 if str(m.arg(0)) in (m.libc.qm_data.get("MayOpenChannel") or []) else 0


def _number_of_channels(m: "Machine") -> int:
    """GetNumberOfChannels() (operate.c): qm_data["NumberOfChannels"] (0 sem)."""
    return m.libc.qm_data.get("NumberOfChannels", 0) & 0xFFFFFFFF


def _channel_available(m: "Machine") -> int:
    """ChannelAvailable(int channel, unsigned long) (operate.c): 1 para os
    "channel:id" de qm_data["ChannelAvailable"], sem registrar."""
    key = f"{_i32(m.arg(0))}:{m.arg(1)}"
    return 1 if key in (m.libc.qm_data.get("ChannelAvailable") or []) else 0


def _channel_name(m: "Machine") -> int:
    """GetChannelName(int channel, unsigned long) (operate.c): o texto de
    qm_data["ChannelName"]["channel:id"] (sem: NULL), sem registrar."""
    text = (m.libc.qm_data.get("ChannelName") or {}).get(f"{_i32(m.arg(0))}:{m.arg(1)}")
    return 0 if text is None else _malloc_text(m, text)


def _get_spellbook(m: "Machine") -> None:
    """GetSpellbook(unsigned long, char* buf) (magic.c): escreve em buf o texto
    de qm_data["Spellbook"][id] (vazio sem), sem registrar."""
    text = (m.libc.qm_data.get("Spellbook") or {}).get(str(m.arg(0)), "")
    m.write(m.arg(1), text.encode("latin-1") + bytes(1))


def _todo_clear(m: "Machine") -> object:
    """TCreature::ToDoClear() (cract.c): registra; lança o próximo RESULT de
    qm_data["ToDoClearSeq"] (0: não lança) e, com qm_data["ToDoClearRet"],
    devolve o próximo dela (sem a lista, o EAX fica como estava)."""
    _record(m, "ToDoClear", {"cr": m.arg(0)})
    code = _seq(m, "ToDoClearSeq", 0)
    if code != 0:
        return _throw_result(m, code)
    if "ToDoClearRet" in m.libc.qm_data:
        return _seq(m, "ToDoClearRet", 0) & 1
    return None


def _todo_add(m: "Machine") -> object:
    """TCreature::ToDoAdd(TToDoEntry&) (cract.c): registra o tipo e os três
    primeiros campos e lança o próximo RESULT de qm_data["ToDoAddSeq"]."""
    e = m.arg(1)
    _record(m, "ToDoAdd", {"cr": m.arg(0), "code": _i32(m.read_u32(e)), "d0": _i32(m.read_u32(e + 4)),
                           "d1": _i32(m.read_u32(e + 8)), "d2": _i32(m.read_u32(e + 12))})
    code = _seq(m, "ToDoAddSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _is_on_map(m: "Machine") -> int:
    """IsOnMap(int x, int y, int z) (map.c): dentro de qm_data["OnMapBounds"]
    = [x0, y0, x1, y1] (inclusivo) e z de 0 a 15, sem registrar."""
    x0, y0, x1, y1 = m.libc.qm_data.get("OnMapBounds") or [0, 0, -1, -1]
    x, y, z = _i32(m.arg(0)), _i32(m.arg(1)), _i32(m.arg(2))
    return 1 if x0 <= x <= x1 and y0 <= y <= y1 and 0 <= z <= 15 else 0


def _object_type_exists(m: "Machine") -> int:
    """ObjectTypeExists(int) (objects.c): de 0 até qm_data["ObjectTypes"]
    (exclusivo), sem registrar."""
    t = _i32(m.arg(0))
    return 1 if 0 <= t < m.libc.qm_data.get("ObjectTypes", 0) else 0


def _get_object(m: "Machine") -> object:
    """Object GetObject(unsigned long, int x, int y, int z, int rnum,
    ObjectType) (info.c): registra e devolve o próximo de
    qm_data["GetObjectRet"] (NONE sem)."""
    _record(m, "GetObject", {"cr": m.arg(1), "x": _i32(m.arg(2)), "y": _i32(m.arg(3)), "z": _i32(m.arg(4)),
                             "rnum": _i32(m.arg(5)), "type": m.read_u32(m.arg(6))})
    return _return_object(m, _seq(m, "GetObjectRet", 0))


def _object_exists(m: "Machine") -> int:
    """Object::exists() (map.c): 1 para os objetos de qm_data["ObjectExists"],
    sem registrar."""
    return 1 if m.read_u32(m.arg(0)) in (m.libc.qm_data.get("ObjectExists") or []) else 0


def _join_channel(m: "Machine") -> object:
    """JoinChannel(int channel, unsigned long) (operate.c): registra, lança o
    próximo RESULT de qm_data["JoinChannelSeq"] e devolve o próximo de
    qm_data["JoinChannelRet"] (0 sem)."""
    _record(m, "JoinChannel", {"ch": _i32(m.arg(0)), "cr": m.arg(1)})
    code = _seq(m, "JoinChannelSeq", 0)
    if code != 0:
        return _throw_result(m, code)
    return _seq(m, "JoinChannelRet", 0) & 1


def _todo_talk(m: "Machine") -> object:
    """TCreature::ToDoTalk(int mode, char* addressee, char* text, bool)
    (cract.c): registra (o destinatário NULL é 0; senão, o texto) e lança o
    próximo RESULT de qm_data["ToDoTalkSeq"] (0: não lança)."""
    to = m.arg(2)
    _record(m, "ToDoTalk", {"cr": m.arg(0), "mode": _i32(m.arg(1)),
                            "addressee": 0 if to == 0 else m.read_cstr(to).decode("latin-1"),
                            "text": m.read_cstr(m.arg(3)).decode("latin-1"), "spam": m.arg(4) & 0xFF})
    code = _seq(m, "ToDoTalkSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _get_container(m: "Machine") -> object:
    """Object::getContainer() (map.c): o de qm_data["Container"][objeto] (ou
    NONE), por valor (arg 0 é o retorno, arg 1 o objeto)."""
    obj = (m.libc.qm_data.get("Container") or {}).get(str(m.read_u32(m.arg(1))), 0)
    return _ret_sret(m, obj)


def _instance_attribute(m: "Machine") -> int:
    """Object::getAttribute(INSTANCEATTRIBUTE) (map.c): qm_data["InstanceAttr"]
    ["objeto:atributo"] (0 sem), sem registrar."""
    key = f"{m.read_u32(m.arg(0))}:{m.arg(1)}"
    return (m.libc.qm_data.get("InstanceAttr") or {}).get(key, 0) & 0xFFFFFFFF


def _logout_possible(m: "Machine") -> int:
    """TCreature::LogoutPossible() (crmain.c): registra e devolve o próximo de
    qm_data["LogoutPossibleRet"] (0 sem)."""
    _record(m, "LogoutPossible", {"cr": m.arg(0)})
    return _seq(m, "LogoutPossibleRet", 0) & 0xFFFFFFFF


def _conn_name(m: "Machine") -> int:
    """TConnection::GetName() (connections.c): o texto de
    qm_data["ConnName"] (vazio sem), num buffer novo, sem registrar."""
    return _malloc_text(m, m.libc.qm_data.get("ConnName") or "")


def _communication_context(m: "Machine") -> int:
    """GetCommunicationContext(unsigned long, unsigned long statement, int&
    count, vector<TReportedStatement>*& ctx) (operate.c): registra; o próximo
    [código, count, ctx] de qm_data["CommunicationContext"] (o código 0
    escreve count e ctx)."""
    _record(m, "GetCommunicationContext", {"char": m.arg(0), "statement": m.arg(1)})
    code, count, ctx = _seq(m, "CommunicationContext", [0, 0, 0])
    if code == 0:
        m.write_u32(m.arg(2), count & 0xFFFFFFFF)
        m.write_u32(m.arg(3), ctx & 0xFFFFFFFF)
    return code & 0xFFFFFFFF


def _handler(name: str, kind: str) -> Callable:
    """Um comando de receiving.c (o teste do despacho): registra a conexão e,
    conforme kind, a posição no TReadBuffer ("buf"), o passo ("dir"), a
    direção ("rot") ou a posição e o follow ("att")."""
    def stub(m: "Machine") -> int:
        args = {"conn": m.arg(0)}
        if kind in ("buf", "att"):
            args["pos"] = m.read_u32(m.arg(1) + 12)
        if kind == "att":
            args["follow"] = m.arg(2) & 0xFF
        if kind == "dir":
            args["dx"], args["dy"] = _i32(m.arg(1)), _i32(m.arg(2))
        if kind == "rot":
            args["dir"] = _i32(m.arg(1))
        _record(m, name, args)
        return 0
    return stub


def _join_game(m: "Machine") -> int:
    """TConnection::JoinGame(TReadBuffer&) (connections.c): registra a posição
    no pacote e devolve o próximo de qm_data["JoinGameRet"] (0 sem)."""
    _record(m, "JoinGame", {"conn": m.arg(0), "pos": m.read_u32(m.arg(1) + 12)})
    return _seq(m, "JoinGameRet", 0) & 1


def _receive_data_conn(m: "Machine") -> None:
    """ReceiveData(TConnection*) (receiving.c; o teste de ReceiveData()):
    registra e, com qm_data["ReceiveDataState"][conexão], muda o estado da
    conexão (o jogador que saiu)."""
    conn = m.arg(0)
    _record(m, "ReceiveData", {"conn": conn})
    st = (m.libc.qm_data.get("ReceiveDataState") or {}).get(str(conn))
    if st is not None:
        m.write_u32(conn + 0x4820, st & 0xFFFFFFFF)


def _game_running(m: "Machine") -> int:
    """GameRunning() (map.c): qm_data["GameRunning"] (1 sem), sem registrar."""
    seq = m.libc.qm_data.get("GameRunningSeq")  # um por chamada; depois, GameRunning
    if seq:
        return seq.pop(0) & 1
    return m.libc.qm_data.get("GameRunning", 1) & 1


def _new_player(m: "Machine") -> None:
    """TPlayer::TPlayer(TConnection*, unsigned long) (crplayer.c; o teste do
    login): registra; escreve a vtable de TPlayer, o nome de
    qm_data["NewPlayerName"] e o erro de carga (+0x3a8) de
    qm_data["NewPlayerError"]."""
    this = m.arg(0)
    _record(m, "NewPlayer", {"conn": m.arg(1), "id": m.arg(2)})
    vt = next(a for n, a in m.image.symbols.items() if n == "_ZTV7TPlayer")
    m.write_u32(this, vt + 8)
    m.write(this + 0x214, (m.libc.qm_data.get("NewPlayerName") or "").encode("latin-1")[:29] + bytes(1))
    m.write_u32(this + 0x3a8, m.libc.qm_data.get("NewPlayerError", 0) & 0xFFFFFFFF)


def _set_type_id(m: "Machine") -> None:
    """ObjectType::setTypeID(int) (objects.c): só grava o número, sem o
    catálogo, sem registrar."""
    m.write_u32(m.arg(0), m.arg(1))


def _look(m: "Machine") -> object:
    """Look(unsigned long, Object) (info.c): registra e lança o próximo RESULT
    de qm_data["LookSeq"]."""
    _record(m, "Look", {"cr": m.arg(0), "obj": m.read_u32(m.arg(1))})
    code = _seq(m, "LookSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _get_magic_item_description(m: "Machine") -> None:
    """GetMagicItemDescription(Object, char* buf, int& level) (magic.c):
    registra e escreve o próximo [nome, nível] de qm_data["MagicItemDescription"]."""
    _record(m, "GetMagicItemDescription", {"obj": m.read_u32(m.arg(0))})
    name, level = _seq(m, "MagicItemDescription", ["", 0])
    m.write(m.arg(1), name.encode("latin-1") + bytes(1))
    m.write_u32(m.arg(2), level & 0xFFFFFFFF)
    return None


def _check_for_spell(m: "Machine") -> int:
    """CheckForSpell(cr, text) (magic.c): registra e devolve o próximo de
    qm_data["CheckForSpell"] (0 sem)."""
    _record(m, "CheckForSpell", {"cr": m.arg(0), "text": m.read_cstr(m.arg(1)).decode("latin-1")})
    return _seq(m, "CheckForSpell", 0) & 0xFFFFFFFF


def _first_connection(m: "Machine") -> int:
    """GetFirstConnection() (connections.c): a primeira de
    qm_data["Connections"] (sem registrar; o Go as percorre de uma vez)."""
    m.libc.conn_iter = 0
    return _next_conn(m)


def _next_connection(m: "Machine") -> int:
    return _next_conn(m)


def _next_conn(m: "Machine") -> int:
    conns = m.libc.qm_data.get("Connections") or []
    i = getattr(m.libc, "conn_iter", 0)
    if i >= len(conns):
        return 0
    m.libc.conn_iter = i + 1
    return conns[i]


def _conn_player(m: "Machine") -> int:
    """TConnection::GetPlayer() (connections.c): qm_data["ConnPlayer"][conn]
    (0 sem), sem registrar."""
    return (m.libc.qm_data.get("ConnPlayer") or {}).get(str(m.arg(0)), 0)


def _conn_position(m: "Machine") -> None:
    """TConnection::GetPosition(int&, int&, int&) (connections.c):
    qm_data["ConnPosition"][conn] = [x, y, z], sem registrar."""
    x, y, z = (m.libc.qm_data.get("ConnPosition") or {}).get(str(m.arg(0)), [0, 0, 0])
    for i, v in enumerate((x, y, z)):
        m.write_u32(m.arg(1 + i), v & 0xFFFFFFFF)
    return None


def _search_flight_field(m: "Machine") -> int:
    """SearchFlightField(fleeing, pursuer, int& x, int& y, int& z) (info.c):
    registra e escreve o próximo [ok, x, y, z] de qm_data["FlightField"]."""
    _record(m, "SearchFlightField", {"fleeing": m.arg(0), "pursuer": m.arg(1)})
    ok, x, y, z = _seq(m, "FlightField", [0, 0, 0, 0])
    if ok:
        for i, v in enumerate((x, y, z)):
            m.write_u32(m.arg(2 + i), v & 0xFFFFFFFF)
    return 1 if ok else 0


def _todo_go(m: "Machine") -> object:
    """TCreature::ToDoGo(x, y, z, dest, max) (cract.c): registra e lança o
    próximo de qm_data["ToDoGoSeq"] (0: não lança)."""
    _record(m, "ToDoGo", {"cr": m.arg(0), "x": _i32(m.arg(1)), "y": _i32(m.arg(2)), "z": _i32(m.arg(3)),
                          "dest": m.arg(4) & 0xFF, "max": _i32(m.arg(5))})
    code = _seq(m, "ToDoGoSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _talk(m: "Machine") -> object:
    """Talk(unsigned long cr, int mode, char* addressee, char* text, bool)
    (operate.c): registra (os textos NULL como None) e lança o próximo de
    qm_data["TalkSeq"] (0: não lança)."""
    def text(p: int) -> object:
        return m.read_cstr(p).decode("latin-1") if p else None
    _record(m, "Talk", {"cr": m.arg(0), "mode": _i32(m.arg(1)), "addressee": text(m.arg(2)), "text": text(m.arg(3)),
                        "check": m.arg(4) & 0xFF})
    code = _seq(m, "TalkSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _get_open_container(m: "Machine") -> object:
    """Object TPlayer::GetOpenContainer(int) (crplayer.c): o de
    qm_data["OpenContainer"]["endereço:janela"] (ou NONE), por valor (arg 0
    é o retorno, arg 1 o jogador)."""
    obj = (m.libc.qm_data.get("OpenContainer") or {}).get(f"{m.arg(1)}:{_i32(m.arg(2))}", 0)
    return _return_object(m, obj)


def _is_house(m: "Machine") -> int:
    # IsHouse(x, y, z) (map.c): 1 para os campos "x,y,z" de qm_data["IsHouse"].
    k = f"{_i32(m.arg(0))},{_i32(m.arg(1))},{_i32(m.arg(2))}"
    return 1 if k in (m.libc.qm_data.get("IsHouse") or []) else 0


def _spell_known(m: "Machine") -> int:
    """TPlayer::SpellKnown(int) (crplayer.c): registra e devolve 1 para os
    pares "endereço:magia" de qm_data["SpellKnown"]."""
    _record(m, "SpellKnown", {"cr": m.arg(0), "nr": _i32(m.arg(1))})
    return 1 if f"{m.arg(0)}:{_i32(m.arg(1))}" in (m.libc.qm_data.get("SpellKnown") or []) else 0


def _count_inventory_money(m: "Machine") -> int:
    """CountInventoryMoney(unsigned long id) (info.c): registra e devolve o
    próximo de qm_data["CountInventoryMoneySeq"] (0 sem)."""
    _record(m, "CountInventoryMoney", {"id": m.arg(0)})
    return _seq(m, "CountInventoryMoneySeq", 0) & 0xFFFFFFFF


def _new_monster(m: "Machine") -> None:
    """TMonster::TMonster(int race, int x, int y, int z, int home, unsigned
    long master) (crnonpl.c): registra (sem o this, que é do heap)."""
    _record(m, "NewMonster", {"race": _i32(m.arg(1)), "x": _i32(m.arg(2)), "y": _i32(m.arg(3)),
                              "z": _i32(m.arg(4)), "home": _i32(m.arg(5)), "master": m.arg(6)})


def _get_time(m: "Machine") -> None:
    """GetTime(int& hour, int& minute) (time.c): de qm_data["GameTime"]
    ([hora, minuto])."""
    h, mi = m.libc.qm_data.get("GameTime") or [0, 0]
    m.write_u32(m.arg(0), h & 0xFFFFFFFF)
    m.write_u32(m.arg(1), mi & 0xFFFFFFFF)


def _count_inventory(m: "Machine") -> int:
    """CountInventoryObjects(unsigned long id, ObjectType, unsigned long value)
    (info.c): o tipo por referência; registra e devolve
    qm_data["CountInventory"]["id:tipo"] (0 sem)."""
    tp = m.read_u32(m.arg(1))
    _record(m, "CountInventoryObjects", {"id": m.arg(0), "type": tp, "value": m.arg(2)})
    return (m.libc.qm_data.get("CountInventory") or {}).get(f"{m.arg(0)}:{tp}", 0) & 0xFFFFFFFF


def _get_real_profession(m: "Machine") -> int:
    # TPlayer::GetRealProfession() (crplayer.c): de qm_data["RealProfession"] ({jogador: profissão}).
    return (m.libc.qm_data.get("RealProfession") or {}).get(str(m.arg(0)), 0) & 0xFF


def _recorder_throwing(name: str, *fields: tuple[str, str]) -> Callable:
    """Um _recorder que depois lança o próximo RESULT de qm_data[name + "Seq"]
    (0: não lança)."""
    rec = _recorder(name, *fields)

    def stub(m: "Machine") -> object:
        rec(m)
        code = _seq(m, name + "Seq", 0)
        return _throw_result(m, code) if code != 0 else None
    return stub


def _throwing_noarg(name: str) -> Callable:
    """Um stub de função sem argumentos que registra a chamada e lança o
    próximo RESULT de qm_data[name + "Seq"] (0: não lança)."""
    def stub(m: "Machine") -> object:
        _record(m, name, {})
        code = _seq(m, name + "Seq", 0)
        return _throw_result(m, code) if code != 0 else None
    return stub


def _is_invited(m: "Machine") -> int:
    """IsInvited(unsigned short house, TPlayer*, int) (houses.c): 1 para os
    pares "casa:ID" de qm_data["HouseInvited"]."""
    house, cid = m.arg(0) & 0xFFFF, m.read_u32(m.arg(1) + 0x208)
    _record(m, "IsInvited", {"house": house, "char": cid, "time": _i32(m.arg(2))})
    return 1 if f"{house}:{cid}" in (m.libc.qm_data.get("HouseInvited") or []) else 0


def _get_ip_address(m: "Machine") -> int:
    """TConnection::GetIPAddress() (communication.c): o texto de
    qm_data["IP"][conexão], numa cópia na memória do emulador."""
    conn = m.arg(0)
    _record(m, "GetIPAddress", {"conn": conn})
    ip = ((m.libc.qm_data.get("IP") or {}).get(str(conn), "")).encode("latin-1") + b"\0"
    a = m.malloc(len(ip))
    m.write(a, ip)
    return a


def _kill_statistics_order(m: "Machine") -> None:
    """KillStatisticsOrder(int n, char* names, int* players, int* creatures)
    (writer.c): os n nomes (de 30 bytes) e as duas contagens."""
    n = _i32(m.arg(0))
    names = [m.read_cstr(m.arg(1) + 30 * i).decode("latin-1") for i in range(n)]
    players = [_i32(m.read_u32(m.arg(2) + 4 * i)) for i in range(n)]
    creatures = [_i32(m.read_u32(m.arg(3) + 4 * i)) for i in range(n)]
    _record(m, "KillStatisticsOrder", {"names": names, "players": players, "creatures": creatures})


def _flag(name: str) -> Callable:
    """Um stub sem argumentos que devolve o próximo de qm_data[name + "Seq"]
    (sem lista, qm_results[name]); registra a chamada."""
    def stub(m: "Machine") -> int:
        return _seq(m, name + "Seq", _record(m, name, {})) & 0xFF
    return stub


def _creature_delete(m: "Machine") -> None:
    """TCreature::~TCreature (o delete virtual): registra e tira a criatura
    de CreatureList como DelInCrList (a última vai para o lugar), para que
    ProcessCreatures siga como no jogo."""
    cr = m.arg(0)
    _record(m, "DeleteCreature", {"cr": cr})
    sym = {n.split("@")[0]: a for n, a in m.image.symbols.items()}
    lst, n = sym["CreatureList"], m.read_u32(sym["FirstFreeCreature"])
    entry, start = m.read_u32(lst + 28), m.read_u32(lst + 8)  # vector: entry[i - start]

    def at(i: int) -> int:
        return entry + 4 * (i - start)
    for i in range(n):
        if m.read_u32(at(i)) == cr:
            m.write_u32(at(i), m.read_u32(at(n - 1)))
            m.write_u32(at(n - 1), 0)
            m.write_u32(sym["FirstFreeCreature"], n - 1)
            break


def _exit_position(m: "Machine") -> None:
    """GetExitPosition(unsigned short house, int& x, int& y, int& z)
    (houses.c): a saída de qm_data["ExitPosition"][casa] ([x, y, z]); sem
    ela, as coordenadas ficam como estão."""
    house = m.arg(0) & 0xFFFF
    _record(m, "GetExitPosition", {"house": house})
    pos = (m.libc.qm_data.get("ExitPosition") or {}).get(str(house))
    if pos is not None:
        for i, v in enumerate(pos):
            m.write_u32(m.arg(1 + i), v & 0xFFFFFFFF)


def _get_master(m: "Machine") -> int:
    """TCreature::GetMaster() (virtual): registra e devolve o ID de
    qm_data["Master"][endereço da criatura] (0: nenhum)."""
    _record(m, "GetMaster", {"cr": m.arg(0)})
    return (m.libc.qm_data.get("Master") or {}).get(str(m.arg(0)), 0)


def _is_attack_justified(m: "Machine") -> int:
    """TPlayer::IsAttackJustified(unsigned long victim): 1 para os pares
    "endereço:vítima" de qm_data["Justified"]."""
    _record(m, "IsAttackJustified", {"cr": m.arg(0), "victim": m.arg(1)})
    return 1 if f"{m.arg(0)}:{m.arg(1)}" in (m.libc.qm_data.get("Justified") or []) else 0


def _armor_strength(m: "Machine") -> int:
    """TCombat::GetArmorStrength() (crcombat.c): o próximo de
    qm_data["ArmorSeq"] (unsigned short)."""
    _record(m, "GetArmorStrength", {"combat": m.arg(0)})
    return _seq(m, "ArmorSeq", 0) & 0xFFFF


def _most_dangerous(m: "Machine") -> int:
    """TCombat::GetMostDangerousAttacker() (crcombat.c): o próximo de
    qm_data["DangerousSeq"]."""
    _record(m, "GetMostDangerousAttacker", {"combat": m.arg(0)})
    return _seq(m, "DangerousSeq", 0) & 0xFFFFFFFF


def _change_type(m: "Machine") -> object:
    """Change(Object, ObjectType, unsigned long) (operate.c): objeto e tipo
    por referência; lança o próximo de qm_data["ChangeTypeSeq"]."""
    _record(m, "ChangeType", {"obj": m.read_u32(m.arg(0)), "type": m.read_u32(m.arg(1)), "value": m.arg(2)})
    code = _seq(m, "ChangeTypeSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _textual_effect(m: "Machine") -> None:
    """TextualEffect(Object, int color, char* fmt, ...) (operate.c): o
    objeto por referência e o texto já formatado."""
    from .libc import format_c
    text = format_c(m, m.read_cstr(m.arg(2)), m.uc_esp() + 16)
    _record(m, "TextualEffect", {"obj": m.read_u32(m.arg(0)), "color": m.arg(1), "text": text.decode("latin-1")})


def _return_object(m: "Machine", obj: int) -> object:
    """Devolve um Object por valor: arg 0 é onde fica o retorno, e quem é
    chamado desempilha esse ponteiro (ret $4)."""
    from unicorn.x86_const import UC_X86_REG_EAX, UC_X86_REG_EIP, UC_X86_REG_ESP
    from .machine import NO_RETURN
    ret = m.arg(0)
    m.write_u32(ret, obj & 0xFFFFFFFF)
    esp = m.uc.reg_read(UC_X86_REG_ESP)
    m.uc.reg_write(UC_X86_REG_EAX, ret)
    m.uc.reg_write(UC_X86_REG_EIP, m.read_u32(esp))
    m.uc.reg_write(UC_X86_REG_ESP, esp + 8)
    return NO_RETURN


def _get_body_container(m: "Machine") -> object:
    """Object GetBodyContainer(unsigned long id, int pos) (info.c): o objeto
    de qm_data["BodyContainer"]["id:pos"] (ou NONE)."""
    obj = (m.libc.qm_data.get("BodyContainer") or {}).get(f"{m.arg(1)}:{_i32(m.arg(2))}", 0)
    return _return_object(m, obj)


def _create_at_creature(m: "Machine") -> object:
    """Object CreateAtCreature(unsigned long id, ObjectType type, unsigned
    long value) (operate.c): o tipo por referência; lança o próximo de
    qm_data["CreateAtSeq"], senão devolve o próximo de "CreateAtRet"."""
    _record(m, "CreateAtCreature", {"id": m.arg(1), "type": m.read_u32(m.arg(2)), "value": m.arg(3)})
    code = _seq(m, "CreateAtSeq", 0)
    if code != 0:
        return _throw_result(m, code)
    return _return_object(m, _seq(m, "CreateAtRet", 0))


def _add_dynamic_string(m: "Machine") -> int:
    """AddDynamicString(char*) (strings.c): registra o texto e devolve o
    próximo de qm_data["AddDynamicStringSeq"] (0 sem)."""
    _record(m, "AddDynamicString", {"text": m.read_cstr(m.arg(0)).decode("latin-1")})
    return _seq(m, "AddDynamicStringSeq", 0) & 0xFFFFFFFF


def _create_monster(m: "Machine") -> int:
    """CreateMonster(int race, int x, int y, int z, int home, unsigned long
    master, bool) (crnonpl.c): registra e devolve o próximo de
    qm_data["CreateMonsterSeq"] (o TCreature, 0: não deu)."""
    _record(m, "CreateMonster", {"race": _i32(m.arg(0)), "x": _i32(m.arg(1)), "y": _i32(m.arg(2)), "z": _i32(m.arg(3)),
                                 "home": _i32(m.arg(4)), "master": m.arg(5), "flag": m.arg(6) & 0xFF})
    return _seq(m, "CreateMonsterSeq", 0) & 0xFFFFFFFF


def _broadcast_message(m: "Machine") -> None:
    """BroadcastMessage(int mode, char* fmt, ...) (communication.c): o
    formato e o primeiro argumento (char*), sem formatar."""
    arg = m.read_u32(m.uc_esp() + 12)
    try:  # sem argumento, a posição tem lixo da pilha
        text = m.read_cstr(arg).decode("latin-1") if arg else ""
    except Exception:  # noqa: BLE001
        text = "?"
    _record(m, "BroadcastMessage", {"mode": _i32(m.arg(0)), "fmt": m.read_cstr(m.arg(1)).decode("latin-1"), "arg": text})


def _effective_profession(m: "Machine") -> int:
    """TPlayer::GetEffectiveProfession() (crplayer.c): de
    qm_data["EffProfession"] ({endereço: vocação})."""
    return (m.libc.qm_data.get("EffProfession") or {}).get(str(m.arg(0)), 0) & 0xFF


def _active_promotion(m: "Machine") -> int:
    """TPlayer::GetActivePromotion() (crplayer.c): 1 para os endereços de
    qm_data["Promotion"]."""
    return 1 if str(m.arg(0)) in (m.libc.qm_data.get("Promotion") or []) else 0


def _party_leader(m: "Machine") -> int:
    """TPlayer::GetPartyLeader(bool) (crplayer.c): registra e devolve
    qm_data["PartyLeader"][endereço] (0: nenhum)."""
    _record(m, "GetPartyLeader", {"cr": m.arg(0), "former": m.arg(1) & 0xFF})
    return (m.libc.qm_data.get("PartyLeader") or {}).get(str(m.arg(0)), 0)


def _is_visible(m: "Machine") -> int:
    """TConnection::IsVisible(int x, int y, int z) (communication.c):
    registra; com qm_data["VisibleSeed"] = s, vê o campo se (conexão + 31x
    + 17y + 7z + s) % 4 != 0 (o teste faz a mesma conta)."""
    conn, x, y, z = m.arg(0), _i32(m.arg(1)), _i32(m.arg(2)), _i32(m.arg(3))
    _record(m, "IsVisible", {"conn": conn, "x": x, "y": y, "z": z})
    s = m.libc.qm_data.get("VisibleSeed", 0)
    return 1 if (conn + 31 * x + 17 * y + 7 * z + s) % 4 != 0 else 0


def _inspect_trade(m: "Machine") -> object:
    """Object TPlayer::InspectTrade(bool own, int pos) (crplayer.c): registra
    e devolve qm_data["Trade"][endereço] (NONE sem ele)."""
    _record(m, "InspectTrade", {"cr": m.arg(1), "own": m.arg(2) & 0xFF, "pos": _i32(m.arg(3))})
    return _return_object(m, (m.libc.qm_data.get("Trade") or {}).get(str(m.arg(1)), 0))


def _creature_move_possible(m: "Machine") -> int:
    """TCreature::MovePossible(int x, int y, int z, bool execute, bool jump)
    (crmove.c): registra e devolve o próximo de qm_data["MovePossibleSeq"]
    (sem lista: 1)."""
    _record(m, "MovePossible", {"cr": m.arg(0), "x": _i32(m.arg(1)), "y": _i32(m.arg(2)), "z": _i32(m.arg(3)),
                                "execute": m.arg(4) & 0xFF, "jump": m.arg(5) & 0xFF})
    return _seq(m, "MovePossibleSeq", 1) & 0xFF


def _is_peaceful(m: "Machine") -> int:
    """TCreature::IsPeaceful() (o virtual): registra; 1 para os endereços de
    qm_data["Peaceful"]."""
    _record(m, "IsPeaceful", {"cr": m.arg(0)})
    return 1 if str(m.arg(0)) in (m.libc.qm_data.get("Peaceful") or []) else 0


def _event(name: str, *fields: str) -> Callable:
    """Um evento de moveuse.c (os objetos chegam por referência): registra e
    lança o próximo de qm_data[name + "Seq"] (0: não lança)."""
    def stub(m: "Machine") -> object:
        _record(m, name, {f: m.read_u32(m.arg(i)) for i, f in enumerate(fields)})
        code = _seq(m, name + "Seq", 0)
        return _throw_result(m, code) if code != 0 else None
    return stub


def _identify_player(m: "Machine") -> int:
    """IdentifyPlayer(char* name, bool exact, bool ignoreGM, TPlayer*& out)
    (crplayer.c): registra; devolve o próximo par [código, jogador] de
    qm_data["IdentifyPlayer"] (o jogador, se não 0, vai em out)."""
    _record(m, "IdentifyPlayer", {"name": m.read_cstr(m.arg(0)).decode("latin-1"),
                                  "exact": m.arg(1) & 0xFF, "ignoreGM": m.arg(2) & 0xFF})
    code, pl = _seq(m, "IdentifyPlayer", [-1, 0])
    if pl:
        m.write_u32(m.arg(3), pl)
    return code & 0xFFFFFFFF


def _get_character_id(m: "Machine") -> int:
    # GetCharacterID(char*) (crplayer.c): o próximo de qm_data["GetCharacterID"].
    _record(m, "GetCharacterID", {"name": m.read_cstr(m.arg(0)).decode("latin-1")})
    return _seq(m, "GetCharacterID", 0)


def _get_character_name(m: "Machine") -> int:
    # GetCharacterName(char*) (crplayer.c): o próximo de qm_data["GetCharacterName"].
    _record(m, "GetCharacterName", {"name": m.read_cstr(m.arg(0)).decode("latin-1")})
    text = _seq(m, "GetCharacterName", "Unknown").encode("latin-1") + bytes(1)  # o \0 final
    a = m.malloc(len(text))
    m.write(a, text)
    return a


def _check_mana(m: "Machine") -> object:
    """CheckMana(TCreature*, int mana, int soul, int delay) (magic.c): lança
    o próximo RESULT de qm_data["CheckManaSeq"] (0 não lança)."""
    _record(m, "CheckMana", {"cr": m.arg(0), "mana": _i32(m.arg(1)), "soul": _i32(m.arg(2)), "delay": _i32(m.arg(3))})
    code = _seq(m, "CheckManaSeq", 0)
    return _throw_result(m, code) if code != 0 else None


def _compute_damage(m: "Machine") -> int:
    # ComputeDamage(TCreature*, int spell, int a, int b) (magic.c): o próximo de qm_data["ComputeDamageSeq"].
    _record(m, "ComputeDamage", {"cr": m.arg(0), "spell": _i32(m.arg(1)), "a": _i32(m.arg(2)), "b": _i32(m.arg(3))})
    return _seq(m, "ComputeDamageSeq", 0) & 0xFFFFFFFF


def _missile_obj(m: "Machine") -> None:
    # Missile(Object from, Object to, int) (operate.c): os objetos chegam por referência.
    _record(m, "Missile", {"from": m.read_u32(m.arg(0)), "to": m.read_u32(m.arg(1)), "missile": _i32(m.arg(2))})


def _damage_impact(m: "Machine") -> None:
    # TDamageImpact::TDamageImpact(TCreature*, int type, int power, bool) (magic.c): this (na pilha) fica de fora.
    _record(m, "TDamageImpact", {"actor": m.arg(1), "type": _i32(m.arg(2)), "power": _i32(m.arg(3)), "allow": m.arg(4) & 0xFF})


def _impact_ctor(name: str, vtable: int, *fields: str) -> Callable:
    """O construtor de um TImpact (magic.c): registra os argumentos depois
    de this e põe em this a vtable da classe (o isAggressive virtual é o de
    verdade)."""
    def stub(m: "Machine") -> None:
        args = {"actor": m.arg(1)}
        for i, f in enumerate(fields):
            args[f] = m.arg(2 + i) & 0xFF if f == "allow" else _i32(m.arg(2 + i))
        _record(m, name, args)
        m.write_u32(m.arg(0), vtable)
    return stub


def _shape_spell(name: str, *fields: str) -> Callable:
    """Um *ShapeSpell (magic.c): registra os argumentos; "impact" é a vtable
    do impacto (a classe), "victim" o TCreature."""
    def stub(m: "Machine") -> None:
        args = {"cr": m.arg(0)}
        for i, f in enumerate(fields):
            v = m.arg(1 + i)
            args[f] = m.read_u32(v) if f == "impact" else (v if f == "victim" else _i32(v))
        _record(m, name, args)
    return stub


def _spell_data_at(m: "Machine") -> int:
    """vector<TSpellData>::operator()(int i): no lugar do vetor, o endereço
    de um arranjo de TSpellData (44 bytes cada), a partir do índice 1."""
    return (m.read_u32(m.arg(0)) + 44 * (_i32(m.arg(1)) - 1)) & 0xFFFFFFFF


def _seq_value(name: str, default: int) -> Callable:
    """Um stub sem argumentos que registra a chamada e devolve o próximo de
    qm_data[name + "Seq"] (default sem)."""
    def stub(m: "Machine") -> int:
        _record(m, name, {})
        return _seq(m, name + "Seq", default) & 0xFFFFFFFF
    return stub


def _is_owner(m: "Machine") -> int:
    """IsOwner(unsigned short house, TPlayer*) (houses.c): registra e diz se
    "casa:jogador" está em qm_data["HouseOwner"]."""
    house = m.arg(0) & 0xFFFF
    _record(m, "IsOwner", {"house": house, "player": m.arg(1)})
    return 1 if f"{house}:{m.arg(1)}" in (m.libc.qm_data.get("HouseOwner") or []) else 0


def _monsterhome_at(m: "Machine") -> int:
    """vector<TMonsterhome>::operator()(int i): qm_data["MonsterhomeBase"] +
    16 * i (o teste põe x, y e z em +4, +8 e +12)."""
    return (m.libc.qm_data.get("MonsterhomeBase", 0) + 16 * _i32(m.arg(1))) & 0xFFFFFFFF


def _circle_shape_spell(m: "Machine") -> None:
    """CircleShapeSpell(TCreature*, int x, int y, int z, int range, int
    animation, int radius, TImpact*, int effect) (magic.c): o impacto (na
    pilha) fica de fora."""
    _record(m, "CircleShapeSpell", {"cr": m.arg(0), "x": _i32(m.arg(1)), "y": _i32(m.arg(2)), "z": _i32(m.arg(3)),
                                    "range": _i32(m.arg(4)), "animation": _i32(m.arg(5)), "radius": _i32(m.arg(6)),
                                    "effect": _i32(m.arg(8))})


def _recorder_ret(name: str, seq: str, default: int, *fields: tuple[str, str]) -> Callable:
    """Um _recorder que devolve o próximo de qm_data[seq] (default sem)."""
    rec = _recorder(name, *fields)

    def stub(m: "Machine") -> int:
        rec(m)
        return _seq(m, seq, default) & 0xFFFFFFFF
    return stub


def _throw_cstr(m: "Machine", text: str) -> object:
    # lança char*(text) a partir do stub atual
    from .machine import NO_RETURN
    from .unwind import frame_regs
    tinfo = next(a for n, a in m.image.symbols.items() if n.split("@")[0] == "_ZTIPc")
    obj = m.malloc(4)
    m.write_u32(obj, _malloc_cstr(m, text))
    m.libc.exceptions[obj] = (tinfo, "_ZTIPc", text)
    m.unwinder().throw(frame_regs(m), obj, tinfo, "_ZTIPc", text)
    return NO_RETURN


def _malloc_cstr(m: "Machine", text: str) -> int:
    b = text.encode("latin-1") + b"\0"
    a = m.malloc(len(b))
    m.write(a, b)
    return a


def _qm_connect(m: "Machine") -> None:
    """TQueryManagerPoolConnection(pool) (query.c, o login): registra e grava
    a conexão (+4): qm_data["QMConnected"] (1 sem) dá um ponteiro, 0 nenhum."""
    _record(m, "QMConnect", {})
    ok = _seq(m, "QMConnectedSeq", m.libc.qm_data.get("QMConnected", 1))  # um por conexão; depois, QMConnected
    m.write_u32(m.arg(0) + 4, 0x51510000 if ok else 0)


def _login_game(m: "Machine") -> int:
    """TQueryManagerConnection::loginGame (query.c): registra os parâmetros,
    grava as saídas de qm_data["LoginData"] e devolve o próximo de
    qm_data["LoginGameRet"] (0 sem)."""
    rd = lambda i: m.read_cstr(m.arg(i)).decode("latin-1")
    _record(m, "loginGame", {"account": m.arg(1), "name": rd(2), "password": rd(3), "ip": rd(4),
                             "private": m.arg(5) & 0xFF, "zero": m.arg(6) & 0xFF, "gm": m.arg(7) & 0xFF})
    d = m.libc.qm_data.get("LoginData") or {}
    m.write_u32(m.arg(8), d.get("id", 0) & 0xFFFFFFFF)
    m.write_u32(m.arg(9), d.get("sex", 0) & 0xFFFFFFFF)
    for i, k in ((10, "guild"), (11, "rank"), (12, "title")):
        m.write(m.arg(i), d.get(k, "").encode("latin-1") + b"\0")
    buddies = d.get("buddies", [])
    m.write_u32(m.arg(13), len(buddies))
    for j, (bid, bname) in enumerate(buddies):
        m.write_u32(m.arg(14) + 4 * j, bid)
        m.write(m.arg(15) + 30 * j, bname.encode("latin-1") + b"\0")
    m.write(m.arg(16), bytes.fromhex(d.get("rights", "00" * 12)))
    m.write(m.arg(17), bytes([d.get("premium", 0) & 1]))
    return _seq(m, "LoginGameRet", 0) & 0xFFFFFFFF


def _rsa_decrypt(m: "Machine") -> object:
    """TRSAPrivateKey::decrypt(unsigned char*) const (o login): não mexe no
    bloco (o teste manda o bloco já aberto); o próximo de
    qm_data["RSAThrow"] não vazio é lançado como char*."""
    text = _seq(m, "RSAThrow", "")
    return _throw_cstr(m, text) if text else None


def _handle_login(m: "Machine") -> int:
    """HandleLogin(TConnection*) (communication.c; os testes do socket e das
    threads): registra e devolve o próximo de qm_data["HandleLoginRet"] (1
    sem); com qm_data["HandleLoginEnter"], o que entra faz o que o login de
    verdade faz com a conexão: o estado 3 (Login) e o DataPending."""
    c = m.arg(0)
    _record(m, "HandleLogin", {"conn": c})
    ret = _seq(m, "HandleLoginRet", 1) & 0xFFFFFFFF
    if ret & 0xFF and m.libc.qm_data.get("HandleLoginEnter"):
        m.write_u32(c + 0x4820, 3)
        m.write(c + 0x805, b"")
    return ret


def _wq_str(m: "Machine", a: int) -> str:
    return m.read_cstr(a).decode("latin-1") if a else None


def _wq_u32s(m: "Machine", a: int, n: int) -> list:
    return [_i32(m.read_u32(a + 4 * i)) for i in range(max(n, 0))] if a else None


def _wq_fixed(m: "Machine", a: int, n: int, size: int) -> list:
    return [m.read_cstr(a + size * i).decode("latin-1") for i in range(max(n, 0))] if a else None


def _wq(name: str, build: Callable) -> Callable:
    """Uma consulta do QueryManager da thread de escrita (writer.c): registra
    os argumentos (build) e devolve o próximo de qm_data[name + "Ret"] (0)."""
    def stub(m: "Machine") -> int:
        args, outs = build(m)
        _record(m, name, args)
        for addr, key, size in outs:
            v = _seq(m, key, 0)
            m.write(addr, (v & ((1 << (8 * size)) - 1)).to_bytes(size, "little"))
        return _seq(m, name + "Ret", 0) & 0xFFFFFFFF
    return stub


def _wq_pun(m: "Machine") -> dict:
    return {"gm": m.arg(1), "name": _wq_str(m, m.arg(2)), "ip": _wq_str(m, m.arg(3)),
            "reason": _wq_str(m, m.arg(4)), "comment": _wq_str(m, m.arg(5))}


_WQ_REASONS: dict = {}


def _banishment_reason(m: "Machine") -> int:
    """GetBanishmentReason(int) (info.c): "Reason <n>" num texto do emulador."""
    r = _i32(m.arg(0))
    if r not in _WQ_REASONS or not m.read_cstr(_WQ_REASONS[r]).startswith(b"Reason"):
        _WQ_REASONS[r] = _malloc_cstr(m, f"Reason {r}")
    return _WQ_REASONS[r]


def _log_call(m: "Machine") -> None:
    """Log(char* file, char* fmt, ...) (writer.c): registra o arquivo e o texto."""
    from .libc import format_c
    text = format_c(m, m.read_cstr(m.arg(1)), m.uc_esp() + 12)
    _record(m, "Log", {"file": m.read_cstr(m.arg(0)).decode("latin-1"), "text": text.decode("latin-1")})


def _semaphore(op: str) -> Callable:
    """Semaphore::down/up: nada (sem threads no emulador); com
    qm_data["SemRecord"], registra o semáforo."""
    def stub(m: "Machine") -> None:
        if m.libc.qm_data.get("SemRecord"):
            _record(m, "Semaphore::" + op, {"sem": m.arg(0)})
    return stub


def _get_player_by_name(m: "Machine") -> int:
    # GetPlayer(char*) (crplayer.c): o TPlayer de qm_data["GetPlayerByName"] ({nome: endereço}).
    return (m.libc.qm_data.get("GetPlayerByName") or {}).get(m.read_cstr(m.arg(0)).decode("latin-1"), 0)


def _refresh_sector(m: "Machine") -> None:
    """RefreshSector(int x, int y, int z, unsigned char* data, int size)
    (operate.c): registra o setor e os dados (em hex)."""
    p, n = m.arg(3), _i32(m.arg(4))
    data = m.read(p, n).hex() if p and n > 0 else ""
    _record(m, "RefreshSector", {"x": _i32(m.arg(0)), "y": _i32(m.arg(1)), "z": _i32(m.arg(2)), "data": data, "size": n})


def _get_real_time(m: "Machine") -> None:
    """GetRealTime(int& hour, int& minute) (time.c): qm_data["RealTime"] =
    a lista de [hora, minuto] (uma por chamada), sem registrar."""
    seq = m.libc.qm_data.get("RealTime") or []
    h, mi = seq.pop(0) if seq else [0, 0]
    m.write_u32(m.arg(0), h & 0xFFFFFFFF)
    m.write_u32(m.arg(1), mi & 0xFFFFFFFF)


def _lc_step(name: str, *fields: tuple[str, str]) -> Callable:
    """Um passo do ciclo de vida (main.c): registra e, com
    qm_data["Throw"][name], lança (texto: char*; número: RESULT); devolve o
    próximo de qm_data[name + "Ret"] (0)."""
    rec = _recorder(name, *fields)

    def stub(m: "Machine") -> object:
        rec(m)
        t = (m.libc.qm_data.get("Throw") or {}).get(name)
        if isinstance(t, str):
            return _throw_cstr(m, t)
        if isinstance(t, int):
            return _throw_result(m, t)
        return _seq(m, name + "Ret", 0) & 0xFFFFFFFF
    return stub


def _load_world_config(m: "Machine") -> int:
    """TQueryManagerConnection::loadWorldConfig(int& tipo, int& reinício,
    int* ip, int& porta, int& max, int& premium, int& novatos, int&
    premium novatos): registra; grava qm_data["WorldConfig"] (os 11
    números) e devolve o próximo de qm_data["loadWorldConfigRet"] (0)."""
    _record(m, "loadWorldConfig", {})
    ret = _seq(m, "loadWorldConfigRet", 0) & 0xFFFFFFFF
    if ret:
        return ret
    v = m.libc.qm_data.get("WorldConfig") or [0] * 11
    m.write_u32(m.arg(1), v[0] & 0xFFFFFFFF)
    m.write_u32(m.arg(2), v[1] & 0xFFFFFFFF)
    for i in range(4):
        m.write_u32(m.arg(3) + 4 * i, v[2 + i] & 0xFFFFFFFF)
    for i, k in enumerate((4, 5, 6, 7, 8)):
        m.write_u32(m.arg(k), v[6 + i] & 0xFFFFFFFF)
    return 0


def _qm_int(name: str) -> Callable:
    """Um stub sem argumentos que devolve qm_data[name] (0 sem)."""
    def stub(m: "Machine") -> int:
        return int(m.libc.qm_data.get(name, 0)) & 0xFFFFFFFF
    return stub


STUBS: dict[str, Callable] = {
    "_Z10KickGuestst": _kick_guests,
    "_Z10CheckRightm5RIGHT": _check_right,
    "_Z20CheckBanishmentRightmii": _check_banishment_right,
    "_Z17ChannelSubscribedim": _channel_subscribed,
    "_Z11GetAmbienteRiS_": _get_ambiente,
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
    "_Z21AnnounceChangedObject6Objecti": _recorder("AnnounceChangedObject", ("obj", "ref"), ("kind", "i32")),
    "_Z3Usem6ObjectS_h": _recorder_throwing("Use", ("cr", "u32"), ("obj", "ref"), ("obj2", "ref"), ("extra", "u8")),
    "_Z4Turnm6Object": _recorder_throwing("Turn", ("cr", "u32"), ("obj", "ref")),
    "_Z4TalkmiPcS_b": _talk,
    "_ZN9TCreature12IdleStimulusEv": _recorder("IdleStimulus", ("cr", "u32")),
    "_Z25CheckInventoryDestination6ObjectS_b": _recorder_throwing("CheckInventoryDestination", ("obj", "ref"),
                                                                  ("con", "ref"), ("split", "u8")),
    "_Z25CheckContainerDestination6ObjectS_": _recorder_throwing("CheckContainerDestination", ("obj", "ref"), ("con", "ref")),
    "_Z5Mergem6ObjectS_iS_": _recorder_throwing("Merge", ("cr", "u32"), ("obj", "ref"), ("dest", "ref"), ("count", "i32"),
                                                ("ignore", "ref")),
    "_ZN7TPlayer10SpellKnownEi": _spell_known,
    "_Z11CreateFieldiiiimb": _recorder_throwing("CreateField", ("x", "i32"), ("y", "i32"), ("z", "i32"), ("type", "i32"),
                                                ("owner", "u32"), ("peaceful", "u8")),
    "_Z21CountInventoryObjectsm10ObjectTypem": _count_inventory,
    "_ZN7TPlayer16GetOpenContainerEi": _get_open_container,
    "_ZN7TPlayer16SetOpenContainerEi6Object": _recorder("SetOpenContainer", ("cr", "u32"), ("window", "i32"), ("obj", "ref")),
    "_Z7SendRowP11TConnectioni": _recorder("SendRow", ("conn", "u32"), ("direction", "i32")),
    "_Z10SendFloorsP11TConnectionb": _recorder("SendFloors", ("conn", "u32"), ("up", "u8")),
    "_Z7IsHouseiii": _is_house,
    "_Z14SendTradeOfferP11TConnectionPcb6Object": _recorder("SendTradeOffer", ("conn", "u32"), ("name", "str"),
                                                            ("own", "u8"), ("obj", "ref")),
    "_ZN7TCombat17CheckCombatValuesEv": _check_combat_values,
    "_Z11GetCreaturem": _get_creature_id,
    "_ZN9TCreature6DamageEPS_ii": _damage,
    "_Z9CheckManaP9TCreatureiii": _check_mana,
    "_Z12SendSnapbackP11TConnection": _recorder("SendSnapback", ("conn", "u32")),
    "_Z14ChangeNPCStateP9TCreatureib": _recorder("ChangeNPCState", ("cr", "u32"), ("state", "i32"), ("stimulus", "u8")),
    "_Z13ComputeDamageP9TCreatureiii": _compute_damage,
    "_Z7Missile6ObjectS_i": _missile_obj,
    "_ZN13TDamageImpactC1EP9TCreatureiib": _impact_ctor("TDamageImpact", 0x08127b48, "type", "power", "allow"),
    "_ZN12TFieldImpactC1EP9TCreaturei": _impact_ctor("TFieldImpact", 0x08127b30, "field"),
    "_ZN14THealingImpactC1EP9TCreaturei": _impact_ctor("THealingImpact", 0x08127b18, "power"),
    "_ZN12TSpeedImpactC1EP9TCreatureii": _impact_ctor("TSpeedImpact", 0x08127b00, "percent", "duration"),
    "_ZN14TDrunkenImpactC1EP9TCreatureii": _impact_ctor("TDrunkenImpact", 0x08127ae8, "power", "duration"),
    "_ZN15TStrengthImpactC1EP9TCreatureiii": _impact_ctor("TStrengthImpact", 0x08127ad0, "skills", "percent",
                                                          "duration"),
    "_ZN13TOutfitImpactC1EP9TCreature7TOutfiti": _impact_ctor("TOutfitImpact", 0x08127ab8, "outfit", "colors",
                                                              "duration"),
    "_ZN13TSummonImpactC1EP9TCreatureii": _impact_ctor("TSummonImpact", 0x08127aa0, "race", "max"),
    "_Z15ActorShapeSpellP9TCreatureP7TImpacti": _shape_spell("ActorShapeSpell", "impact", "effect"),
    "_Z16VictimShapeSpellP9TCreatureS0_iiP7TImpacti": _shape_spell("VictimShapeSpell", "victim", "range", "missile",
                                                                   "impact", "effect"),
    "_Z16OriginShapeSpellP9TCreatureiP7TImpacti": _shape_spell("OriginShapeSpell", "radius", "impact", "effect"),
    "_Z21DestinationShapeSpellP9TCreatureS0_iiiP7TImpacti": _shape_spell("DestinationShapeSpell", "victim", "range",
                                                                         "missile", "radius", "impact", "effect"),
    "_Z15AngleShapeSpellP9TCreatureiiP7TImpacti": _shape_spell("AngleShapeSpell", "angle", "range", "impact",
                                                               "effect"),
    "_ZN6vectorI10TSpellDataEclEi": _spell_data_at,
    "_ZN6vectorI12TMonsterhomeEclEi": _monsterhome_at,
    "_Z7IsOwnertP7TPlayer": _is_owner,
    "_Z18GetNumberOfPlayersv": _seq_value("GetNumberOfPlayers", 0),
    "_ZN7TCombat13SetAttackDestEmb": _recorder("SetAttackDest", ("combat", "u32"), ("id", "u32"), ("follow", "u8")),
    "_ZN7TCombat12SetChaseModeEh": _recorder("SetChaseMode", ("combat", "u32"), ("mode", "u8")),
    "_Z16CircleShapeSpellP9TCreatureiiiiiiP7TImpacti": _circle_shape_spell,
    "_Z14GetFirstObjectiii": _get_first_object,
    "_ZN6Object13getNextObjectEv": _get_next_object,
    "_ZN6Object13getObjectTypeEv": _get_object_type,
    "_ZN10ObjectType7getFlagE4FLAG": _get_flag,
    "_ZN10ObjectType12getAttributeE13TYPEATTRIBUTE": _get_type_attribute,
    "_Z16IsProtectionZoneiii": _is_protection_zone,
    "_ZN7TPlayer19GetActiveProfessionEv": _get_active_profession,
    "_Z18NotifyAllCreatures6ObjectiS_": _notify_all_creatures,
    "_ZN6vectorI10TSkillDataEclEi": _skill_data_at,
    "_ZN6vectorI9TItemDataEclEi": _item_data_at,
    "_Z16SendCloseRequestP11TConnection": _send_close_request,
    "_Z13SendBuddyDataP11TConnectionmPcb": _send_buddy_data,
    "_Z15SendBuddyStatusP11TConnectionmb": _send_buddy_status,
    "_Z8SendTalkP11TConnectionmPciS1_i": _send_talk,
    "_Z15PlayerlistOrderiPcPiS0_": _playerlist_order,
    "_Z16GetDynamicStringm": _get_dynamic_string,
    "_Z16AddDynamicStringPc": _add_dynamic_string,
    "_Z19DeleteDynamicStringm": _recorder("DeleteDynamicString", ("h", "u32")),
    "_ZN7TPlayer12MovePossibleEiiibb": _move_possible,
    "_ZN8TMonster12MovePossibleEiiibb": _move_possible,
    "_ZN4TNPC12MovePossibleEiiibb": _move_possible,
    "_ZN9TCreature11BlockLogoutEib": _block_logout,
    "_Z16IsInvitedToPartymm": _is_invited_to_party,
    "_Z22IncrementNewbiesOnlinev": _increment_newbies_online,
    "_Z5printiPcz": _print_level,
    "_Z15SendPlayerStateP11TConnectionh": _send_player_state,
    "_Z22DecrementNewbiesOnlinev": _decrement_newbies_online,
    "_ZN11TConnection13KnownCreatureEmb": _known_creature,
    "_Z17SendCreatureSkullP11TConnectionm": _send_creature_skull,
    "_Z15PunishmentOrderP9TCreaturePcS1_iiS1_iP6vectorI18TReportedStatementEmb": _punishment_order,
    "_Z13AddBuddyOrderP9TCreaturem": _add_buddy_order,
    "_Z16RemoveBuddyOrderP9TCreaturem": _remove_buddy_order,
    "_Z10SendResultP11TConnection6RESULT": _send_result,
    "_Z18SendCloseContainerP11TConnectioni": _send_close_container,
    "_Z19CheckInventoryPlace10ObjectType6ObjectS0_": _check_inventory_place,
    "_Z16SendSetInventoryP11TConnectioni6Object": _send_set_inventory,
    "_Z14SendCloseTradeP11TConnection": _send_close_trade,
    "_Z14IdentifyPlayerPcbbRP7TPlayer": _identify_player,
    "_Z14GetCharacterIDPc": _get_character_id,
    "_Z16GetCharacterNamePc": _get_character_name,
    "_Z18SendOpenOwnChannelP11TConnectioni": _recorder("SendOpenOwnChannel", ("conn", "u32"), ("ch", "i32")),
    "_Z16SendCloseChannelP11TConnectioni": _recorder("SendCloseChannel", ("conn", "u32"), ("ch", "i32")),
    # o refresh (operate.c): o destrutor virtual de um monstro e o pedido de leitura de um setor
    "_Z15LoadSectorOrderiii": _recorder("LoadSectorOrder", ("x", "i32"), ("y", "i32"), ("z", "i32")),
    # os patches (operate.c): o PatchSector de map.c, a limpeza das casas e a saída da criatura
    "_Z11PatchSectoriiibR15TReadScriptFileb": _recorder("PatchSector", ("x", "i32"), ("y", "i32"), ("z", "i32"), ("full", "u8")),
    # os usos de moveuse.c (e UseMagicItem de magic.c) chamados por Use (operate.c)
    "_Z12UseContainerm6Objecth": _recorder_throwing("UseContainer", ("cr", "u32"), ("obj", "ref"), ("info", "u8")),
    "_Z8UseChestm6Object": _recorder_throwing("UseChest", ("cr", "u32"), ("obj", "ref")),
    "_Z18UseLiquidContainerm6ObjectS_": _recorder_throwing("UseLiquidContainer", ("cr", "u32"), ("obj", "ref"), ("dest", "ref")),
    "_Z7UseFoodm6Object": _recorder_throwing("UseFood", ("cr", "u32"), ("obj", "ref")),
    "_Z13UseTextObjectm6Object": _recorder_throwing("UseTextObject", ("cr", "u32"), ("obj", "ref")),
    "_Z12UseAnnouncerm6Object": _recorder_throwing("UseAnnouncer", ("cr", "u32"), ("obj", "ref")),
    "_Z12UseMagicItemm6ObjectS_": _recorder_throwing("UseMagicItem", ("cr", "u32"), ("obj", "ref"), ("dest", "ref")),
    "_Z10UseKeyDoorm6ObjectS_": _recorder_throwing("UseKeyDoor", ("cr", "u32"), ("obj", "ref"), ("dest", "ref")),
    "_Z11UseNameDoorm6Object": _recorder_throwing("UseNameDoor", ("cr", "u32"), ("obj", "ref")),
    "_Z12UseLevelDoorm6Object": _recorder_throwing("UseLevelDoor", ("cr", "u32"), ("obj", "ref")),
    "_Z12UseQuestDoorm6Object": _recorder_throwing("UseQuestDoor", ("cr", "u32"), ("obj", "ref")),
    "_Z9UseWeaponm6ObjectS_": _recorder_throwing("UseWeapon", ("cr", "u32"), ("obj", "ref"), ("dest", "ref")),
    "_Z15UseChangeObjectm6Object": _recorder_throwing("UseChangeObject", ("cr", "u32"), ("obj", "ref")),
    "_Z9UseObjectm6Object": _recorder_throwing("UseObject", ("cr", "u32"), ("obj", "ref")),
    # Look (operate.c): a casa de um campo, o nome e o dono dela, e a descrição de uma runa
    "_Z10GetHouseIDiii": _get_house_id,
    "_Z15GetMarkPositionPcRiS0_S0_": _get_mark_position,
    "_ZN7TPlayer13GetQuestValueEi": _quest_value,
    "_ZN7TPlayer13SetQuestValueEii": _recorder("SetQuestValue", ("cr", "u32"), ("nr", "i32"), ("value", "i32")),
    "_ZN7TPlayer15ClearProfessionEv": _recorder("ClearProfession", ("cr", "u32")),
    "_ZN7TPlayer13SetProfessionEh": _recorder("SetProfession", ("cr", "u32"), ("prof", "u8")),
    "_Z13ShowGuestListtP7TPlayerPc": _list_text("ShowGuestList", "house"),
    "_Z16ShowSubownerListtP7TPlayerPc": _list_text("ShowSubownerList", "house"),
    "_Z12ShowNameDoor6ObjectP7TPlayerPc": _list_text("ShowNameDoor", "obj"),
    "_Z12SendEditListP11TConnectionhmPc": _recorder("SendEditList", ("conn", "u32"), ("kind", "u8"), ("id", "u32"), ("text", "str")),
    "_Z9KickGuesttP7TPlayerS0_": _recorder_throwing("KickGuest", ("house", "u32"), ("host", "u32"), ("guest", "u32")),
    "_Z12GetHouseNamet": _house_text("GetHouseName"),
    "_Z13GetHouseOwnert": _house_text("GetHouseOwner"),
    "_Z23GetMagicItemDescription6ObjectPcRi": _get_magic_item_description,
    # o ataque (crcombat.c): a fuga, o andar, o estímulo, o ataque à distância e a vocação
    "_Z17SearchFlightFieldmmRiS_S_": _search_flight_field,
    "_ZN9TCreature6ToDoGoEiiibi": _todo_go,
    "_ZN9TCreature14AttackStimulusEm": _recorder("AttackStimulus", ("cr", "u32"), ("attacker", "u32")),
    "_ZN7TCombat11RangeAttackEP9TCreature": _recorder_throwing("RangeAttack", ("combat", "u32"), ("target", "u32")),
    "_ZN7TPlayer17GetRealProfessionEv": _get_real_profession,
    # Talk (operate.c): a magia, as conexões, os envios de fala e o estímulo das criaturas
    "_Z13CheckForSpellmPc": _check_for_spell,
    "_Z18GetFirstConnectionv": _first_connection,
    "_Z17GetNextConnectionv": _next_connection,
    "_ZN11TConnection9GetPlayerEv": _conn_player,
    "_ZN11TConnection11GetPositionERiS0_S0_": _conn_position,
    "_Z8SendTalkP11TConnectionmPciiS1_": _recorder("SendTalkChannel", ("conn", "u32"), ("stmt", "u32"), ("name", "str"), ("mode", "i32"), ("channel", "i32"), ("text", "str")),
    "_Z8SendTalkP11TConnectionmPciiiiS1_": _recorder("SendTalkAt", ("conn", "u32"), ("stmt", "u32"), ("name", "str"), ("mode", "i32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("text", "str")),
    "_ZN9TCreature12TalkStimulusEmPc": _recorder("TalkStimulus", ("cr", "u32"), ("speaker", "u32"), ("text", "str")),
    "_Z19PrepareHouseCleanupv": _recorder("PrepareHouseCleanup"),
    "_Z18FinishHouseCleanupv": _recorder("FinishHouseCleanup"),
    "_ZN9TCreature11StartLogoutEbb": _recorder("StartLogout", ("cr", "u32"), ("force", "u8"), ("stop", "u8")),
    "_ZN9TCreature11SetInCrListEv": _recorder("SetInCrList", ("cr", "u32")),
    "_Z22IncrementPlayersOnlinev": _recorder("IncrementPlayersOnline"),
    "_Z22DecrementPlayersOnlinev": _recorder("DecrementPlayersOnline"),
    "_Z17SendFinishRequestP11TConnectionPc": _recorder("SendFinishRequest", ("conn", "u32"), ("name", "str")),
    "_Z23DeleteGamemasterRequestPc": _recorder("DeleteGamemasterRequest", ("name", "str")),
    "_ZN9TCreature10ToDoAttackEv": _throwing("ToDoAttack"),
    "_ZN9TCreature9ToDoStartEv": _throwing("ToDoStart"),
    "_ZN9TCreature9ToDoClearEv": _todo_clear,
    "_ZN9TCreature7ToDoAddER10TToDoEntry": _todo_add,
    "_ZN9TCreature8ToDoStopEv": _recorder("ToDoStop", ("cr", "u32")),
    "_ZN9TCreature10ToDoRotateEi": _recorder_throwing("ToDoRotate", ("cr", "u32"), ("dir", "i32")),
    "_Z13SendFieldDataP11TConnectioniii": _recorder("SendFieldData", ("conn", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32")),
    "_Z7IsOnMapiii": _is_on_map,
    "_Z16ObjectTypeExistsi": _object_type_exists,
    "_Z9GetObjectmiiii10ObjectType": _get_object,
    "_ZN6Object6existsEv": _object_exists,
    "_Z4Lookm6Object": _look,
    "_ZN10ObjectType9setTypeIDEi": _set_type_id,
    "_Z11JoinChannelim": _join_channel,
    "_ZN9TCreature8ToDoMoveEiii10ObjectTypehiiih": _recorder_throwing(
        "ToDoMove", ("cr", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("type", "ref"), ("rnum", "u8"),
        ("dx", "i32"), ("dy", "i32"), ("dz", "i32"), ("count", "u8")),
    "_ZN9TCreature9ToDoTradeEiii10ObjectTypehm": _recorder_throwing(
        "ToDoTrade", ("cr", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("type", "ref"), ("rnum", "u8"),
        ("partner", "u32")),
    "_ZN9TCreature7ToDoUseEhiii10ObjectTypehhiiiS0_h": _recorder_throwing(
        "ToDoUse", ("cr", "u32"), ("count", "u8"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("type", "ref"),
        ("rnum", "u8"), ("extra", "u8"), ("x2", "i32"), ("y2", "i32"), ("z2", "i32"), ("type2", "ref"), ("rnum2", "u8")),
    "_ZN9TCreature8ToDoTurnEiii10ObjectTypeh": _recorder_throwing(
        "ToDoTurn", ("cr", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("type", "ref"), ("rnum", "u8")),
    "_ZN7TPlayer11AcceptTradeEv": _recorder("AcceptTrade", ("cr", "u32")),
    "_ZN9TCreature7ToDoUseEh6ObjectS0_": _recorder_throwing(
        "ToDoUseObjects", ("cr", "u32"), ("count", "u8"), ("obj", "ref"), ("obj2", "ref")),
    "_ZN6Object12getContainerEv": _get_container,
    "_Z11GameRunningv": _game_running,
    "_Z28DecreasePlayerPoolSlotStickym": _recorder("DecreasePlayerPoolSlotSticky", ("char", "u32")),
    "_ZN7TPlayer8TakeOverEP11TConnection": _recorder("TakeOver", ("cr", "u32"), ("conn", "u32")),
    "_ZN7TPlayerC1EP11TConnectionm": _new_player,
    "_ZN7TPlayerD0Ev": lambda m: _record(m, "DeletePlayer", {}),
    "_ZN7TPlayer15ClearConnectionEv": _recorder("ClearConnection", ("cr", "u32")),
    "_Z8SendPingP11TConnection": _recorder("SendPing", ("conn", "u32")),
    "_ZN9Semaphore4downEv": _semaphore("down"),  # o semáforo das conexões (sem threads no emulador)
    "_ZN9Semaphore2upEv": _semaphore("up"),
    "_Z7CGoPathP11TConnectionR11TReadBuffer": _handler("CGoPath", "buf"),
    "_Z11CMoveObjectP11TConnectionR11TReadBuffer": _handler("CMoveObject", "buf"),
    "_Z12CTradeObjectP11TConnectionR11TReadBuffer": _handler("CTradeObject", "buf"),
    "_Z13CInspectTradeP11TConnectionR11TReadBuffer": _handler("CInspectTrade", "buf"),
    "_Z10CUseObjectP11TConnectionR11TReadBuffer": _handler("CUseObject", "buf"),
    "_Z14CUseTwoObjectsP11TConnectionR11TReadBuffer": _handler("CUseTwoObjects", "buf"),
    "_Z14CUseOnCreatureP11TConnectionR11TReadBuffer": _handler("CUseOnCreature", "buf"),
    "_Z11CTurnObjectP11TConnectionR11TReadBuffer": _handler("CTurnObject", "buf"),
    "_Z15CCloseContainerP11TConnectionR11TReadBuffer": _handler("CCloseContainer", "buf"),
    "_Z12CUpContainerP11TConnectionR11TReadBuffer": _handler("CUpContainer", "buf"),
    "_Z9CEditTextP11TConnectionR11TReadBuffer": _handler("CEditText", "buf"),
    "_Z9CEditListP11TConnectionR11TReadBuffer": _handler("CEditList", "buf"),
    "_Z12CLookAtPointP11TConnectionR11TReadBuffer": _handler("CLookAtPoint", "buf"),
    "_Z5CTalkP11TConnectionR11TReadBuffer": _handler("CTalk", "buf"),
    "_Z12CJoinChannelP11TConnectionR11TReadBuffer": _handler("CJoinChannel", "buf"),
    "_Z15CPrivateChannelP11TConnectionR11TReadBuffer": _handler("CPrivateChannel", "buf"),
    "_Z15CProcessRequestP11TConnectionR11TReadBuffer": _handler("CProcessRequest", "buf"),
    "_Z14CRemoveRequestP11TConnectionR11TReadBuffer": _handler("CRemoveRequest", "buf"),
    "_Z11CSetTacticsP11TConnectionR11TReadBuffer": _handler("CSetTactics", "buf"),
    "_Z14CInviteToPartyP11TConnectionR11TReadBuffer": _handler("CInviteToParty", "buf"),
    "_Z17CRevokeInvitationP11TConnectionR11TReadBuffer": _handler("CRevokeInvitation", "buf"),
    "_Z15CPassLeadershipP11TConnectionR11TReadBuffer": _handler("CPassLeadership", "buf"),
    "_Z16CInviteToChannelP11TConnectionR11TReadBuffer": _handler("CInviteToChannel", "buf"),
    "_Z19CExcludeFromChannelP11TConnectionR11TReadBuffer": _handler("CExcludeFromChannel", "buf"),
    "_Z13CRefreshFieldP11TConnectionR11TReadBuffer": _handler("CRefreshField", "buf"),
    "_Z17CRefreshContainerP11TConnectionR11TReadBuffer": _handler("CRefreshContainer", "buf"),
    "_Z10CSetOutfitP11TConnectionR11TReadBuffer": _handler("CSetOutfit", "buf"),
    "_Z9CAddBuddyP11TConnectionR11TReadBuffer": _handler("CAddBuddy", "buf"),
    "_Z10CBugReportP11TConnectionR11TReadBuffer": _handler("CBugReport", "buf"),
    "_Z14CRuleViolationP11TConnectionR11TReadBuffer": _handler("CRuleViolation", "buf"),
    "_Z15CErrorFileEntryP11TConnectionR11TReadBuffer": _handler("CErrorFileEntry", "buf"),
    "_Z14CCancelRequestP11TConnection": _handler("CCancelRequest", "conn"),
    "_Z12COpenChannelP11TConnection": _handler("COpenChannel", "conn"),
    "_Z7CCancelP11TConnection": _handler("CCancel", "conn"),
    "_Z10CGetOutfitP11TConnection": _handler("CGetOutfit", "conn"),
    "_Z12CGoDirectionP11TConnectionii": _handler("CGoDirection", "dir"),
    "_Z7CRotateP11TConnectioni": _handler("CRotate", "rot"),
    "_Z7CAttackP11TConnectionR11TReadBufferb": _handler("CAttack", "att"),
    "_ZN11TConnection10ResetTimerEi": _recorder("ResetTimer", ("conn", "u32"), ("cmd", "i32")),
    "_ZN11TConnection8JoinGameER11TReadBuffer": _join_game,
    "_Z22DecrementIsOnlineOrderm": _recorder("DecrementIsOnlineOrder", ("char", "u32")),
    "_ZN11TConnection10DisconnectEv": _recorder("Disconnect", ("conn", "u32")),
    "_Z11ReceiveDataP11TConnection": _receive_data_conn,
    "_ZN11TConnection7GetNameEv": _conn_name,
    "_Z23GetCommunicationContextmmRiRP6vectorI18TReportedStatementE": _communication_context,
    "_ZN6Object12getAttributeE17INSTANCEATTRIBUTE": _instance_attribute,
    "_ZN9TCreature14LogoutPossibleEv": _logout_possible,
    "_Z12ChangeGueststP7TPlayerPc": _recorder_throwing("ChangeGuests", ("house", "u32"), ("cr", "u32"), ("text", "str")),
    "_Z15ChangeSubownerstP7TPlayerPc": _recorder_throwing("ChangeSubowners", ("house", "u32"), ("cr", "u32"), ("text", "str")),
    "_Z14ChangeNameDoor6ObjectP7TPlayerPc": _recorder_throwing("ChangeNameDoor", ("obj", "ref"), ("cr", "u32"), ("text", "str")),
    "_Z8EditTextm6ObjectPc": _recorder_throwing("EditText", ("cr", "u32"), ("obj", "ref"), ("text", "str")),
    "_ZN7TCombat13SetSecureModeEh": _recorder("SetSecureMode", ("combat", "u32"), ("mode", "u8")),
    "_Z13InviteToPartymm": _recorder("InviteToParty", ("cr", "u32"), ("guest", "u32")),
    "_Z9JoinPartymm": _recorder("JoinParty", ("cr", "u32"), ("host", "u32")),
    "_Z16RevokeInvitationmm": _recorder("RevokeInvitation", ("cr", "u32"), ("guest", "u32")),
    "_Z14PassLeadershipmm": _recorder("PassLeadership", ("cr", "u32"), ("member", "u32")),
    "_ZN7TPlayer8AddBuddyEPc": _recorder("AddBuddy", ("cr", "u32"), ("name", "str")),
    "_ZN7TPlayer11RemoveBuddyEm": _recorder("RemoveBuddy", ("cr", "u32"), ("id", "u32")),
    "_Z12LeaveChannelimb": _recorder("LeaveChannel", ("ch", "i32"), ("cr", "u32"), ("flag", "u8")),
    "_Z18SendPrivateChannelP11TConnectionPc": _recorder("SendPrivateChannel", ("conn", "u32"), ("name", "str")),
    "_Z20SendOpenRequestQueueP11TConnection": _recorder("SendOpenRequestQueue", ("conn", "u32")),
    "_Z20SendExistingRequestsP11TConnection": _recorder("SendExistingRequests", ("conn", "u32")),
    "_Z15SendOpenChannelP11TConnectioni": _recorder("SendOpenChannel", ("conn", "u32"), ("ch", "i32")),
    "_Z12SendChannelsP11TConnection": _recorder("SendChannels", ("conn", "u32")),
    "_Z11OpenChannelm": _recorder_throwing("OpenChannel", ("cr", "u32")),
    "_Z15InviteToChannelmPc": _recorder_throwing("InviteToChannel", ("cr", "u32"), ("name", "str")),
    "_Z18ExcludeFromChannelmPc": _recorder_throwing("ExcludeFromChannel", ("cr", "u32"), ("name", "str")),
    "_ZN9TCreature8ToDoWaitEi": _recorder("ToDoWait", ("cr", "u32"), ("ms", "i32")),
    "_ZN9TCreature8ToDoTalkEiPcS0_b": _todo_talk,
    "_ZN9TCreature6RotateEh": _recorder("Rotate", ("cr", "u32"), ("dir", "u8")),
    "_ZN9TCreature6RotateEPS_": _recorder("RotateTo", ("cr", "u32"), ("target", "u32")),
    "_ZN7TCombat13SetAttackModeEh": _recorder("SetAttackMode", ("combat", "u32"), ("mode", "u8")),
    "_Z24NotifyMonsterhomeOfDeathi": _recorder("NotifyMonsterhomeOfDeath", ("home", "i32")),
    "_Z18MonsterhomeInRangeiiii": _monsterhome_in_range,
    "_ZN9TCreature9ToDoYieldEv": _recorder("ToDoYield", ("cr", "u32")),
    "_ZN14TFindCreaturesC1Eiimi": _find_creatures_near,
    "_ZN9TCreature15ToDoChangeStateEi": _recorder("ToDoChangeState", ("cr", "u32"), ("state", "i32")),
    "_ZN4TNPC6GiveToE10ObjectTypei": _recorder("GiveTo", ("npc", "u32"), ("type", "ref"), ("amount", "i32")),
    "_ZN4TNPC8GetMoneyEi": _recorder("GetMoney", ("npc", "u32"), ("amount", "i32")),
    "_ZN4TNPC7EnqueueEmPc": _recorder("Enqueue", ("npc", "u32"), ("id", "u32"), ("text", "str")),
    "_ZN7TPlayer10LearnSpellEi": _recorder("LearnSpell", ("cr", "u32"), ("nr", "i32")),
    "_ZN7TPlayer8SaveDataEv": _recorder("SaveData", ("cr", "u32")),
    "_Z12LoadDepotBoxmi6Object": _recorder_throwing("LoadDepotBox", ("id", "u32"), ("nr", "i32"), ("con", "ref")),
    "_Z12SaveDepotBoxmi6Object": _recorder_throwing("SaveDepotBox", ("id", "u32"), ("nr", "i32"), ("con", "ref")),
    "_Z8SendMail6Object": _recorder_throwing("SendMail", ("obj", "ref")),
    "_ZN7TPlayer5DeathEv": _recorder("PlayerDeath", ("cr", "u32")),
    "_Z19CountInventoryMoneym": _count_inventory_money,
    "_Z16DeleteAtCreaturem10ObjectTypeim": _recorder_throwing("DeleteAtCreature", ("id", "u32"), ("type", "ref"),
                                                              ("amount", "i32"), ("value", "u32")),
    "_ZN8TMonsterC1Eiiiiim": _new_monster,
    "_Z7GetTimeRiS_": _get_time,
    "_ZN7TCombat10StopAttackEi": _recorder("StopAttack", ("combat", "u32"), ("delay", "i32")),
    "_ZN7TCombat26DistributeExperiencePointsEm": _recorder("DistributeExperiencePoints", ("combat", "u32"), ("exp", "u32")),
    "_ZN9TCreature5DeathEv": _recorder("CreatureDeath", ("cr", "u32")),
    "_Z9IsInvitedtP7TPlayeri": _is_invited,
    "_ZN11TConnection9EnterGameEv": _recorder("EnterGame", ("conn", "u32")),
    "_ZN11TConnection12GetIPAddressEv": _get_ip_address,
    "_ZN11TConnection3DieEv": _recorder("Die", ("conn", "u32")),
    "_Z16LeaveAllChannelsm": _recorder("LeaveAllChannels", ("char", "u32")),
    "_Z12SendInitGameP11TConnectionm": _recorder("SendInitGame", ("conn", "u32"), ("char", "u32")),
    "_Z10SendRightsP11TConnection": _recorder("SendRights", ("conn", "u32")),
    "_Z14SendFullScreenP11TConnection": _recorder("SendFullScreen", ("conn", "u32")),
    "_Z17SendBodyInventoryP11TConnectionm": _recorder("SendBodyInventory", ("conn", "u32"), ("char", "u32")),
    "_Z12SendAmbienteP11TConnection": _recorder("SendAmbiente", ("conn", "u32")),
    "_Z19KillStatisticsOrderiPcPiS0_": _kill_statistics_order,
    "_ZN11TConnection6LogoutEib": _recorder("ConnectionLogout", ("conn", "u32"), ("delay", "i32"), ("flag", "u8")),
    "_Z11LagDetectedv": _flag("LagDetected"),
    "_Z10GameEndingv": _flag("GameEnding"),
    "_ZN7TPlayer23ClearPlayerkillingMarksEv": _recorder("ClearPlayerkillingMarks", ("cr", "u32")),
    "_ZN9TCreature7ExecuteEv": _recorder("Execute", ("cr", "u32")),
    "_ZN9TCreatureD0Ev": _creature_delete,
    "_ZN9TCreature8SetOnMapEv": _set_on_map,
    "_ZN9TCreature21NotifyChangeInventoryEv": _recorder("NotifyChangeInventory", ("cr", "u32")),
    "_Z10SendOutfitP11TConnection": _recorder("SendOutfit", ("conn", "u32")),
    "_Z11LogoutOrderP7TPlayer": _recorder("LogoutOrder", ("cr", "u32")),
    "_Z10LeavePartymb": _recorder("LeaveParty", ("char", "u32"), ("flag", "u8")),
    "_Z15GraphicalEffectiiii": _recorder("GraphicalEffectAt", ("x", "i32"), ("y", "i32"), ("z", "i32"), ("effect", "i32")),
    "_ZN9TCreatureD2Ev": _recorder("DestroyCreature", ("cr", "u32")),
    "_Z15GetExitPositiontRiS_S_": _exit_position,
    "_Z10CreatePool6Object10ObjectTypem": _create_pool,
    "_Z6Delete6Objecti": _delete,
    "_Z13GetBodyObjectmi": _get_body_object,
    "_Z6randomii": _random,
    "_ZN7TPlayer13SaveInventoryEv": _recorder("SaveInventory", ("cr", "u32")),
    "_ZN9TCreature8DelOnMapEv": _recorder("DelOnMap", ("cr", "u32")),
    "_Z16SendMarkCreatureP11TConnectionmi": _recorder("SendMarkCreature", ("conn", "u32"), ("id", "u32"), ("mark", "i32")),
    "_ZN9TCreature9GetMasterEv": _get_master,
    "_ZN9TCreature14DamageStimulusEmii": _recorder("DamageStimulus", ("cr", "u32"), ("attacker", "u32"), ("damage", "i32"), ("kind", "i32")),
    "_ZN7TPlayer12RecordAttackEm": _recorder("RecordAttack", ("cr", "u32"), ("victim", "u32")),
    "_ZN7TPlayer17IsAttackJustifiedEm": _is_attack_justified,
    "_ZN7TPlayer12RecordMurderEm": _recorder("RecordMurder", ("cr", "u32"), ("victim", "u32")),
    "_ZN7TCombat16GetArmorStrengthEv": _armor_strength,
    "_ZN7TCombat21AddDamageToCombatListEmt": _recorder("AddDamageToCombatList", ("combat", "u32"), ("attacker", "u32"), ("damage", "u32")),
    "_ZN7TCombat24GetMostDangerousAttackerEv": _most_dangerous,
    "_Z6Change6Object10ObjectTypem": _change_type,
    "_Z13TextualEffect6ObjectiPcz": _textual_effect,
    "_Z16GetBodyContainermi": _get_body_container,
    "_Z15SendClearTargetP11TConnection": _recorder("SendClearTarget", ("conn", "u32")),
    "_ZN7TPlayer22GetEffectiveProfessionEv": _effective_profession,
    "_ZN7TPlayer18GetActivePromotionEv": _active_promotion,
    "_ZN7TPlayer14GetPartyLeaderEb": _party_leader,
    "_Z16CreateAtCreaturem10ObjectTypem": _create_at_creature,
    "_Z13CreateMonsteriiiiimb": _create_monster,
    "_Z16BroadcastMessageiPcz": _broadcast_message,
    "_Z16LoadMonsterRaidsv": _throwing_noarg("LoadMonsterRaids"),
    "_Z15LoadMonsterRaidPciPbPiS1_S1_": _recorder_throwing("LoadMonsterRaid", ("path", "str"), ("start", "i32")),
    "_Z15ConvinceMonsterP9TCreatureS0_": _recorder_throwing("ConvinceMonster", ("cr", "u32"), ("target", "u32")),
    "_Z16ChallengeMonsterP9TCreatureS0_": _recorder_throwing("ChallengeMonster", ("cr", "u32"), ("target", "u32")),
    "_Z9LoadRacesv": _throwing_noarg("LoadRaces"),
    "_Z10InitPlayerv": _recorder("InitPlayer"),
    "_Z10ExitPlayerv": _recorder("ExitPlayer"),
    "_Z13InitNonplayerv": _recorder("InitNonplayer"),
    "_Z13ExitNonplayerv": _recorder("ExitNonplayer"),
    "_Z19WriteKillStatisticsv": _recorder("WriteKillStatistics"),
    "_Z19CharacterDeathOrderP9TCreatureimPcb": _recorder("CharacterDeathOrder", ("cr", "u32"), ("level", "i32"), ("killer", "u32"), ("remark", "str"), ("unjustified", "u8")),
    # os envios dos anúncios (operate.c)
    "_Z16SendMoveCreatureP11TConnectionmiii": _recorder("SendMoveCreature", ("conn", "u32"), ("id", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32")),
    "_Z18SendCreatureHealthP11TConnectionm": _recorder("SendCreatureHealth", ("conn", "u32"), ("id", "u32")),
    "_Z17SendCreatureLightP11TConnectionm": _recorder("SendCreatureLight", ("conn", "u32"), ("id", "u32")),
    "_Z18SendCreatureOutfitP11TConnectionm": _recorder("SendCreatureOutfit", ("conn", "u32"), ("id", "u32")),
    "_Z17SendCreatureSpeedP11TConnectionm": _recorder("SendCreatureSpeed", ("conn", "u32"), ("id", "u32")),
    "_Z17SendCreaturePartyP11TConnectionm": _recorder("SendCreatureParty", ("conn", "u32"), ("id", "u32")),
    "_Z12SendAddFieldP11TConnectioniii6Object": _recorder("SendAddField", ("conn", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("obj", "ref")),
    "_Z15SendChangeFieldP11TConnectioniii6Object": _recorder("SendChangeField", ("conn", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("obj", "ref")),
    "_Z15SendDeleteFieldP11TConnectioniii6Object": _recorder("SendDeleteField", ("conn", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("obj", "ref")),
    "_Z21SendCreateInContainerP11TConnectioni6Object": _recorder("SendCreateInContainer", ("conn", "u32"), ("window", "i32"), ("obj", "ref")),
    "_Z21SendChangeInContainerP11TConnectioni6Object": _recorder("SendChangeInContainer", ("conn", "u32"), ("window", "i32"), ("obj", "ref")),
    "_Z21SendDeleteInContainerP11TConnectioni6Object": _recorder("SendDeleteInContainer", ("conn", "u32"), ("window", "i32"), ("obj", "ref")),
    "_Z19SendDeleteInventoryP11TConnectioni": _recorder("SendDeleteInventory", ("conn", "u32"), ("pos", "i32")),
    "_Z19SendGraphicalEffectP11TConnectioniiii": _recorder("SendGraphicalEffect", ("conn", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("effect", "i32")),
    "_Z17SendTextualEffectP11TConnectioniiiiPc": _recorder("SendTextualEffect", ("conn", "u32"), ("x", "i32"), ("y", "i32"), ("z", "i32"), ("color", "i32"), ("text", "str")),
    "_Z17SendMissileEffectP11TConnectioniiiiiii": _recorder("SendMissileEffect", ("conn", "u32"), ("x1", "i32"), ("y1", "i32"), ("z1", "i32"), ("x2", "i32"), ("y2", "i32"), ("z2", "i32"), ("missile", "i32")),
    "_Z13SendContainerP11TConnectioni": _recorder("SendContainer", ("conn", "u32"), ("window", "i32")),
    "_ZN11TConnection9IsVisibleEiii": _is_visible,
    "_ZN7TPlayer12InspectTradeEbi": _inspect_trade,
    "_ZN7TPlayer11RejectTradeEv": _recorder("RejectTrade", ("cr", "u32")),
    "_ZN9TCreature12MovePossibleEiiibb": _creature_move_possible,
    "_ZN9TCreature10IsPeacefulEv": _is_peaceful,
    "_Z13MovementEvent6ObjectS_S_": _event("MovementEvent", "obj", "start", "dest"),
    "_Z14CollisionEvent6ObjectS_": _event("CollisionEvent", "obj", "dest"),
    "_Z15SeparationEvent6ObjectS_": _event("SeparationEvent", "obj", "start"),
    "_ZN9TCreature12NotifyCreateEv": _recorder("NotifyCreate", ("cr", "u32")),
    "_ZN9TCreature12NotifyDeleteEv": _recorder("NotifyDelete", ("cr", "u32")),
    "_ZN9TCreature8NotifyGoEv": _recorder("NotifyGo", ("cr", "u32")),
    "_ZN9TCreature10NotifyTurnE6Object": _recorder("NotifyTurn", ("cr", "u32"), ("dest", "ref")),
    "_ZN9TCreature20CreatureMoveStimulusEmi": _recorder("CreatureMoveStimulus", ("cr", "u32"), ("id", "u32"), ("kind", "i32")),
    "_Z9LoadDepotP11TPlayerDatai6Object": _player_depot("LoadDepot"),
    "_Z9SaveDepotP11TPlayerDatai6Object": _player_depot("SaveDepot"),
    "_Z14GetDepotNumberPc": _get_depot_number,
    "_Z12GetDepotSizeib": _get_depot_size,
    "_Z23GetFirstContainerObject6Object": _first_container_seq,
    "_Z18LoadCharacterOrderm": _recorder("LoadCharacterOrder", ("char", "u32")),
    "_Z12SendEditTextP11TConnection6Object": _recorder("SendEditText", ("conn", "u32"), ("obj", "ref")),
    "_Z11DrinkPotionm6Object": _recorder_throwing("DrinkPotion", ("cr", "u32"), ("obj", "ref")),
    "_ZN6TSkill10TimerValueEv": _skill_value("TimerValue"),
    "_ZN6TSkill3GetEv": _skill_value("SkillGet"),
    "_ZN6TSkill11GetProgressEv": _skill_value("SkillProgress"),
    "_Z14MayOpenChannelm": _may_open_channel,
    "_Z19GetNumberOfChannelsv": _number_of_channels,
    "_Z16ChannelAvailableim": _channel_available,
    "_Z14GetChannelNameim": _channel_name,
    "_Z12GetSpellbookmPc": _get_spellbook,
    "_ZN10TSkillBase8SetTimerEtiiii": _skill_set_timer,
    "_Z4Copy6ObjectS_": _copy,
    "_Z18GetInventoryWeightm": _inventory_weight,
    "_Z7GetDateRiS_S_": _get_date,
    "_Z11HandleEvent9EventType6ObjectS0_S0_": _handle_event,
    "_Z11MayOpenDoor6ObjectP7TPlayer": _may_open_door,
    "_Z5Empty6Objecti": _recorder_throwing("Empty", ("obj", "ref"), ("remaining", "i32")),
    "_ZN11TConnection16NewKnownCreatureEm": _new_known_creature,
    "_ZN9TCreature9GetHealthEv": _skill_value("CreatureHealth"),
    "_ZN9TCreature8GetSpeedEv": _skill_value("CreatureSpeed"),
    "_Z16GetCreatureLightmRiS_": _creature_light,
    "_ZN7TPlayer12GetPartyMarkEPS_": _creature_mark("PartyMark"),
    "_ZN7TPlayer20GetPlayerkillingMarkEPS_": _creature_mark("PKMark"),
    # communication.c: os contadores do jogo e a mensagem de login
    "_Z16GetPlayersOnlinev": _qm_int("PlayersOnline"),
    "_Z16GetNewbiesOnlinev": _qm_int("NewbiesOnline"),
    "_Z19GetOrderBufferSpacev": _qm_int("OrderBufferSpace"),
    "_Z16SendLoginMessageP11TConnectioniPci": _recorder("SendLoginMessage", ("conn", "u32"), ("type", "i32"), ("text", "str"), ("wait", "i32")),
    "_Z16GetGameThreadPIDv": _qm_int("GameThreadPID"),
    "_Z11HandleLoginP11TConnection": _handle_login,
    # communication.c, o login
    "_ZN27TQueryManagerPoolConnectionC1EP27TQueryManagerConnectionPool": _qm_connect,
    "_ZN27TQueryManagerPoolConnectionC2EP27TQueryManagerConnectionPool": _qm_connect,
    "_ZN27TQueryManagerPoolConnectionD1Ev": _recorder("QMClose"),
    "_ZN27TQueryManagerPoolConnectionD2Ev": _recorder("QMClose"),
    "_ZN23TQueryManagerConnection9loginGameEmPcS0_S0_bbbRmRiS0_S0_S0_S2_PmPA30_cPhRb": _login_game,
    "_ZN23TQueryManagerConnection17decrementIsOnlineEm": _wq("decrementIsOnline", lambda m: ({"this": m.arg(0), "id": m.arg(1)}, [])),
    "_Z20AssignPlayerPoolSlotmb": _recorder_ret("AssignPlayerPoolSlot", "AssignSlot", 0, ("id", "u32"), ("dontWait", "u8")),
    "_Z28IncreasePlayerPoolSlotStickyP11TPlayerData": _recorder("IncreasePlayerPoolSlotSticky", ("slot", "u32")),
    "_Z28DecreasePlayerPoolSlotStickyP11TPlayerData": _recorder("DecreasePlayerPoolSlotStickySlot", ("slot", "u32")),
    "_Z21ReleasePlayerPoolSlotP11TPlayerData": _recorder("ReleasePlayerPoolSlot", ("slot", "u32")),
    "_Z14IsPlayerOnlinePc": _recorder_ret("IsPlayerOnline", "IsPlayerOnline", 0, ("name", "str")),
    "_Z12GameStartingv": _qm_int("GameStarting"),
    "_ZNK14TRSAPrivateKey7decryptEPh": _rsa_decrypt,
    # communication.c, as threads
    "_Z11StartThreadPFiPvES_jb": _recorder_ret("StartThread", "StartThreadRet", 1, ("func", "u32"), ("arg", "i32"), ("stack", "u32"), ("detach", "u8")),
    "_Z11StartThreadPFiPvES_b": _recorder_ret("StartAcceptor", "StartAcceptorRet", 0x7777, ("func", "u32"), ("arg", "u32"), ("detach", "u8")),
    "_Z10JoinThreadm": _recorder("JoinThread", ("id", "u32")),
    "_Z10FileExistsPc": _recorder_ret("FileExists", "FileExists", 0, ("path", "str")),
    "_ZN27TQueryManagerConnectionPool4initEv": _recorder("QMPoolInit"),
    "_ZN27TQueryManagerConnectionPool4exitEv": _recorder("QMPoolExit"),
    "_ZN14TRSAPrivateKey4initEPKcS1_": _recorder("RSAInit"),
    # writer.c: as consultas da thread de escrita
    "_ZN23TQueryManagerConnection10logoutGameEmiPcS0_li": _wq("logoutGame", lambda m: ({"id": m.arg(1), "level": _i32(m.arg(2)), "prof": _wq_str(m, m.arg(3)), "res": _wq_str(m, m.arg(4)), "login": _i32(m.arg(5)), "tutor": _i32(m.arg(6))}, [])),
    "_ZN23TQueryManagerConnection16createPlayerlistEiPPcPiPA30_cRb": _wq("createPlayerlist", lambda m: ({"n": _i32(m.arg(1)), "names": [_wq_str(m, x) for x in (_wq_u32s(m, m.arg(2), _i32(m.arg(1))) or [])] if m.arg(2) else None, "levels": _wq_u32s(m, m.arg(3), _i32(m.arg(1))), "profs": _wq_fixed(m, m.arg(4), _i32(m.arg(1)), 30)}, [(m.arg(5), "PlayerlistRecord", 1)])),
    "_ZN23TQueryManagerConnection18logKilledCreaturesEiPPcPiS2_": _wq("logKilledCreatures", lambda m: ({"n": _i32(m.arg(1)), "names": [_wq_str(m, x) for x in (_wq_u32s(m, m.arg(2), _i32(m.arg(1))) or [])], "killed": _wq_u32s(m, m.arg(3), _i32(m.arg(1))), "killers": _wq_u32s(m, m.arg(4), _i32(m.arg(1)))}, [])),
    "_ZN23TQueryManagerConnection11setNotationEmPcS0_S0_S0_Rm": _wq("setNotation", lambda m: (_wq_pun(m), [(m.arg(6), "NotationNumber", 4)])),
    "_ZN23TQueryManagerConnection11setNamelockEmPcS0_S0_S0_": _wq("setNamelock", lambda m: (_wq_pun(m), [])),
    "_ZN23TQueryManagerConnection13banishAccountEmPcS0_S0_S0_RbRiRm": _wq("banishAccount", lambda m: ({**_wq_pun(m), "final": m.read(m.arg(6), 1)[0]}, [(m.arg(6), "BanishFinal", 1), (m.arg(7), "BanishDays", 4), (m.arg(8), "BanishNumber", 4)])),
    "_ZN23TQueryManagerConnection15reportStatementEmPcS0_S0_mmiPmS1_S1_PA30_cPA256_c": _wq("reportStatement", lambda m: ({"gm": m.arg(1), "name": _wq_str(m, m.arg(2)), "reason": _wq_str(m, m.arg(3)), "comment": _wq_str(m, m.arg(4)), "number": m.arg(5), "sid": m.arg(6), "n": _i32(m.arg(7)), "ids": _wq_u32s(m, m.arg(8), _i32(m.arg(7))), "times": _wq_u32s(m, m.arg(9), _i32(m.arg(7))), "chars": _wq_u32s(m, m.arg(10), _i32(m.arg(7))), "channels": _wq_fixed(m, m.arg(11), _i32(m.arg(7)), 30), "texts": _wq_fixed(m, m.arg(12), _i32(m.arg(7)), 256)}, [])),
    "_ZN23TQueryManagerConnection15banishIPAddressEmPcS0_S0_S0_": _wq("banishIPAddress", lambda m: (_wq_pun(m), [])),
    "_ZN23TQueryManagerConnection17logCharacterDeathEmimPcbl": _wq("logCharacterDeath", lambda m: ({"id": m.arg(1), "level": _i32(m.arg(2)), "off": m.arg(3), "remark": _wq_str(m, m.arg(4)), "unj": m.arg(5) & 0xFF, "time": _i32(m.arg(6))}, [])),
    "_ZN23TQueryManagerConnection8addBuddyEmm": _wq("addBuddy", lambda m: ({"account": m.arg(1), "buddy": m.arg(2)}, [])),
    "_ZN23TQueryManagerConnection11removeBuddyEmm": _wq("removeBuddy", lambda m: ({"account": m.arg(1), "buddy": m.arg(2)}, [])),
    "_Z19GetBanishmentReasoni": _banishment_reason,
    "_Z19SavePlayerPoolSlotsv": _recorder("SavePlayerPoolSlots"),
    "_Z3LogPcS_z": _log_call,
    # o vetor das falas denunciadas como um array simples (0x114 cada)
    "_ZN6vectorI18TReportedStatementEclEi": lambda m: (m.arg(0) + 0x114 * _i32(m.arg(1))) & 0xFFFFFFFF,
    "_Z9GetPlayerPc": _get_player_by_name,
    "_ZN23TQueryManagerConnection13clearIsOnlineERi": _wq("clearIsOnline", lambda m: ({}, [(m.arg(1), "ClearIsOnlineCount", 4)])),
    "_Z13RefreshSectoriiiPhi": _refresh_sector,
    "_Z16ProcessCreaturesv": _recorder("ProcessCreatures"),
    "_Z17ProcessCronSystemv": _recorder("ProcessCronSystem"),
    "_Z13ProcessSkillsv": _recorder("ProcessSkills"),
    "_Z18ProcessConnectionsv": _recorder("ProcessConnections"),
    "_Z19ProcessMonsterhomesv": _recorder("ProcessMonsterhomes"),
    "_Z19ProcessMonsterRaidsv": _recorder("ProcessMonsterRaids"),
    "_Z27ProcessCommunicationControlv": _recorder("ProcessCommunicationControl"),
    "_Z26ProcessWriterThreadRepliesv": _recorder("ProcessWriterThreadReplies"),
    "_Z12NetLoadCheckv": _recorder("NetLoadCheck"),
    "_Z16RefreshCylindersv": _recorder("RefreshCylinders"),
    "_Z14NetLoadSummaryv": _recorder("NetLoadSummary"),
    "_Z16LogoutAllPlayersv": _recorder("LogoutAllPlayers"),
    "_Z7SendAllv": _recorder("SendAll"),
    "_Z10RefreshMapv": _recorder("RefreshMap"),
    "_Z7SaveMapv": _recorder("SaveMap"),
    "_Z21CleanupDynamicStringsv": _recorder("CleanupDynamicStrings"),
    "_Z26ProcessReaderThreadRepliesPFviiiPhiEPFvP11TPlayerDataE": _recorder("ProcessReaderThreadReplies", ("sector", "u32"), ("character", "u32")),
    "_Z16CreatePlayerListb": _recorder("CreatePlayerList", ("changed", "u8")),
    "_Z13MoveCreaturesi": _recorder("MoveCreatures", ("delay", "i32")),
    "_Z11GetRealTimeRiS_": _get_real_time,
    "_Z21GetRoundForNextMinutev": _seq_value("GetRoundForNextMinute", 0),
    "_Z19SavePlayerDataOrderv": _recorder("SavePlayerDataOrder"),
    "_Z11AbortWriterv": _recorder("AbortWriter"),
    "_Z10ReadConfigv": _lc_step("ReadConfig"),
    "_Z8LockGamev": _lc_step("LockGame"),
    "_Z10UnlockGamev": _lc_step("UnlockGame"),
    "_Z17InitSignalHandlerv": _lc_step("InitSignalHandler"),
    "_Z15InitConnectionsv": _lc_step("InitConnections"),
    "_Z17InitCommunicationv": _lc_step("InitCommunication"),
    "_Z11InitStringsv": _lc_step("InitStrings"),
    "_Z10InitWriterv": _lc_step("InitWriter"),
    "_Z10InitReaderv": _lc_step("InitReader"),
    "_Z11InitObjectsv": _lc_step("InitObjects"),
    "_Z7InitMapv": _lc_step("InitMap"),
    "_Z8InitInfov": _lc_step("InitInfo"),
    "_Z11InitMoveUsev": _lc_step("InitMoveUse"),
    "_Z9InitMagicv": _lc_step("InitMagic"),
    "_Z6InitCrv": _lc_step("InitCr"),
    "_Z10InitHousesv": _lc_step("InitHouses"),
    "_Z12ApplyPatchesv": _lc_step("ApplyPatches"),
    "_Z6ExitCrv": _lc_step("ExitCr"),
    "_Z9ExitMagicv": _lc_step("ExitMagic"),
    "_Z11ExitMoveUsev": _lc_step("ExitMoveUse"),
    "_Z8ExitInfov": _lc_step("ExitInfo"),
    "_Z10ExitHousesv": _lc_step("ExitHouses"),
    "_Z11ExitObjectsv": _lc_step("ExitObjects"),
    "_Z10ExitReaderv": _lc_step("ExitReader"),
    "_Z10ExitWriterv": _lc_step("ExitWriter"),
    "_Z11ExitStringsv": _lc_step("ExitStrings"),
    "_Z17ExitCommunicationv": _lc_step("ExitCommunication"),
    "_Z15ExitConnectionsv": _lc_step("ExitConnections"),
    "_Z7ExitSHMv": _lc_step("ExitSHM"),
    "_Z7InitAllv": _lc_step("InitAll"),
    "_Z7ExitAllv": _lc_step("ExitAll"),
    "_Z10LaunchGamev": _lc_step("LaunchGame"),
    "_Z11ReceiveDatav": _lc_step("ReceiveData"),
    "_Z24SetQueryManagerLoginDataiPc": _lc_step("SetQueryManagerLoginData", ("type", "i32"), ("password", "str")),
    "_Z7InitSHMb": _lc_step("InitSHM", ("verbose", "u8")),
    "_Z7InitLogPc": _lc_step("InitLog", ("name", "str")),
    "_Z7ExitMapb": _lc_step("ExitMap", ("save", "u8")),
    "_Z10DaemonInitb": _lc_step("DaemonInit", ("nofork", "u8")),
    "_Z11AdvanceGamei": _lc_step("AdvanceGame", ("delay", "i32")),
    "atexit": _lc_step("atexit", ("func", "u32")),
    "_ZN23TQueryManagerConnection15loadWorldConfigERiS0_PiS0_S0_S0_S0_S0_": _load_world_config,
}
