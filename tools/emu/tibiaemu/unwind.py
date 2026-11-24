"""Desempilhamento de exceções C++ (ABI Itanium do G++ 3.2, i386).

Faz o que o libgcc_s/libsupc++ fariam com um throw: procura, frame a frame,
um catch compatível (fase 1); se achar, executa as limpezas (destrutores)
dos frames no caminho e entra no catch (fase 2). Os frames são
desempilhados pelas regras de CFI do .eh_frame, e os call sites, landing
pads e tipos de catch vêm da LSDA (.gcc_except_table) de cada função.

Sem catch compatível no original, a chamada externa faz o papel do catch
de quem chamaria a função no jogo: as limpezas rodam e a exceção sai como
CxxException.

Limites (suficientes para o bin/game): os tipos casam pelo typeinfo exato,
com char* casando com const char* e catch(...) casando com tudo; não há
hierarquia de classes. Especificações de exceção (filtros negativos) são
ignoradas.
"""
from __future__ import annotations

import struct
from dataclasses import dataclass

from unicorn.x86_const import (UC_X86_REG_EAX, UC_X86_REG_EBP, UC_X86_REG_EBX,
                               UC_X86_REG_EDI, UC_X86_REG_EDX, UC_X86_REG_EIP,
                               UC_X86_REG_ESI, UC_X86_REG_ESP)

# Registradores DWARF do i386.
EBX, ESP, EBP, ESI, EDI, RA = 3, 4, 5, 6, 7, 8
_UC = {EBX: UC_X86_REG_EBX, EBP: UC_X86_REG_EBP, ESI: UC_X86_REG_ESI, EDI: UC_X86_REG_EDI}

# Typeinfos de ponteiro: o catch recebe o valor do ponteiro, não o objeto.
POINTER_TYPES = ("_ZTIPKc", "_ZTIPc")


def _uleb(b: bytes, p: int) -> tuple[int, int]:
    v = shift = 0
    while True:
        c = b[p]
        p += 1
        v |= (c & 0x7F) << shift
        shift += 7
        if c < 0x80:
            return v, p


def _sleb(b: bytes, p: int) -> tuple[int, int]:
    v = shift = 0
    while True:
        c = b[p]
        p += 1
        v |= (c & 0x7F) << shift
        shift += 7
        if c < 0x80:
            if c & 0x40:
                v -= 1 << shift
            return v, p


@dataclass
class _CIE:
    code_align: int
    data_align: int
    ra: int
    lsda_enc: int | None
    instructions: bytes


@dataclass
class FDE:
    start: int
    end: int
    cie: _CIE
    lsda: int  # 0 = sem LSDA
    instructions: bytes


def _read_ptr(b: bytes, p: int, enc: int, addr_of_p: int) -> tuple[int, int]:
    """Lê um ponteiro DW_EH_PE_* (só os formatos que o G++ 3.2 gera)."""
    if enc == 0xFF:
        return 0, p
    fmt = enc & 0x0F
    if fmt in (0x00, 0x03):  # absptr, udata4
        v = struct.unpack_from("<I", b, p)[0]
        p2 = p + 4
    elif fmt == 0x0B:  # sdata4
        v = struct.unpack_from("<i", b, p)[0]
        p2 = p + 4
    elif fmt == 0x01:  # uleb128
        v, p2 = _uleb(b, p)
    else:
        raise NotImplementedError(f"codificação de ponteiro {enc:#x}")
    if enc & 0x70 == 0x10:  # pcrel
        v = (v + addr_of_p) & 0xFFFFFFFF
    return v, p2


class Unwinder:
    def __init__(self, m) -> None:
        self.m = m
        self.fdes: list[FDE] = []
        addr, size = m.image.sections[".eh_frame"]
        data = m.read(addr, size)
        cies: dict[int, _CIE] = {}
        off = 0
        while off + 4 <= len(data):
            length = struct.unpack_from("<I", data, off)[0]
            if length == 0:
                break
            body = off + 4
            cid = struct.unpack_from("<I", data, body)[0]
            end = body + length
            if cid == 0:
                cies[off] = self._parse_cie(data, body + 4, end)
            else:
                cie = cies[body - cid]
                p = body + 4
                start, p = _read_ptr(data, p, 0x00, addr + p)
                rng, p = _read_ptr(data, p, 0x00, addr + p)
                aug_len, p = _uleb(data, p)
                lsda = 0
                if cie.lsda_enc is not None:
                    lsda, _ = _read_ptr(data, p, cie.lsda_enc, addr + p)
                p += aug_len
                self.fdes.append(FDE(start, start + rng, cie, lsda, data[p:end]))
            off = end
        self.fdes.sort(key=lambda f: f.start)

    @staticmethod
    def _parse_cie(b: bytes, p: int, end: int) -> _CIE:
        p += 1  # versão
        z = b.index(b"\0", p)
        aug = b[p:z].decode()
        p = z + 1
        code_align, p = _uleb(b, p)
        data_align, p = _sleb(b, p)
        ra = b[p]
        p += 1
        lsda_enc = None
        if aug.startswith("z"):
            aug_len, p = _uleb(b, p)
            q = p
            for ch in aug[1:]:
                if ch == "P":
                    enc = b[q]
                    q += 1
                    _, q = _read_ptr(b, q, enc, 0)
                elif ch == "L":
                    lsda_enc = b[q]
                    q += 1
                elif ch == "R":
                    q += 1
                else:
                    raise NotImplementedError(f"aumento de CIE {aug!r}")
            p += aug_len
        return _CIE(code_align, data_align, ra, lsda_enc, b[p:end])

    def find(self, pc: int) -> FDE | None:
        lo, hi = 0, len(self.fdes)
        while lo < hi:
            mid = (lo + hi) // 2
            if self.fdes[mid].start <= pc:
                lo = mid + 1
            else:
                hi = mid
        if lo and self.fdes[lo - 1].start <= pc < self.fdes[lo - 1].end:
            return self.fdes[lo - 1]
        return None

    # ---------------------------------------------------------------- CFI
    def _rules(self, fde: FDE, pc: int) -> tuple[int, int, dict[int, int]]:
        """Regras em pc: (registrador do CFA, deslocamento, {reg: CFA+off})."""
        cie = fde.cie
        state = {"cfa": (ESP, 4), "regs": {}}
        initial: dict[int, int] = {}
        stack: list = []

        def run(code: bytes, loc: int, limit: int | None) -> int:
            p = 0
            while p < len(code):
                op = code[p]
                p += 1
                hi, lo = op & 0xC0, op & 0x3F
                if hi == 0x40:  # advance_loc
                    loc += lo * cie.code_align
                    if limit is not None and loc > limit:
                        return loc
                elif hi == 0x80:  # offset
                    v, p = _uleb(code, p)
                    state["regs"][lo] = v * cie.data_align
                elif hi == 0xC0:  # restore
                    if lo in initial:
                        state["regs"][lo] = initial[lo]
                    else:
                        state["regs"].pop(lo, None)
                elif op == 0x00:  # nop
                    pass
                elif op in (0x02, 0x03, 0x04):  # advance_loc1/2/4
                    n = {0x02: 1, 0x03: 2, 0x04: 4}[op]
                    d = int.from_bytes(code[p:p + n], "little")
                    p += n
                    loc += d * cie.code_align
                    if limit is not None and loc > limit:
                        return loc
                elif op == 0x01:  # set_loc
                    loc = struct.unpack_from("<I", code, p)[0]
                    p += 4
                    if limit is not None and loc > limit:
                        return loc
                elif op == 0x05:  # offset_extended
                    r, p = _uleb(code, p)
                    v, p = _uleb(code, p)
                    state["regs"][r] = v * cie.data_align
                elif op in (0x06, 0x07, 0x08):  # restore_extended, undefined, same_value
                    r, p = _uleb(code, p)
                    state["regs"].pop(r, None)
                elif op == 0x09:  # register
                    _, p = _uleb(code, p)
                    _, p = _uleb(code, p)
                    raise NotImplementedError("DW_CFA_register")
                elif op == 0x0A:  # remember_state
                    stack.append((state["cfa"], dict(state["regs"])))
                elif op == 0x0B:  # restore_state
                    state["cfa"], state["regs"] = stack.pop()
                elif op == 0x0C:  # def_cfa
                    r, p = _uleb(code, p)
                    o, p = _uleb(code, p)
                    state["cfa"] = (r, o)
                elif op == 0x0D:  # def_cfa_register
                    r, p = _uleb(code, p)
                    state["cfa"] = (r, state["cfa"][1])
                elif op == 0x0E:  # def_cfa_offset
                    o, p = _uleb(code, p)
                    state["cfa"] = (state["cfa"][0], o)
                elif op == 0x2E:  # GNU_args_size
                    _, p = _uleb(code, p)
                elif op == 0x11:  # offset_extended_sf
                    r, p = _uleb(code, p)
                    v, p = _sleb(code, p)
                    state["regs"][r] = v * cie.data_align
                else:
                    raise NotImplementedError(f"instrução de CFA {op:#x}")
            return loc

        run(cie.instructions, fde.start, None)
        initial.update(state["regs"])
        run(fde.instructions, fde.start, pc)
        reg, off = state["cfa"]
        return reg, off, dict(state["regs"])

    def step(self, regs: dict[int, int]) -> dict[int, int] | None:
        """Desempilha um frame. regs tem RA (o endereço de retorno no frame),
        ESP, EBP, EBX, ESI e EDI. Devolve os registradores do chamador, ou
        None se pc não está em nenhuma função conhecida."""
        pc = regs[RA] - 1
        fde = self.find(pc)
        if fde is None:
            return None
        reg, off, saved = self._rules(fde, pc)
        cfa = (regs[reg] + off) & 0xFFFFFFFF
        out = dict(regs)
        for r, o in saved.items():
            if r in (EBX, EBP, ESI, EDI, RA):
                out[r] = self.m.read_u32((cfa + o) & 0xFFFFFFFF)
        out[ESP] = cfa
        return out

    # ---------------------------------------------------------------- LSDA
    def _landing(self, fde: FDE, pc: int, tinfo: int) -> tuple[int, int, bool] | None:
        """(landing pad, seletor, é catch) para pc na função, ou None se o
        frame não tem nada a fazer. Seletor 0 = só limpeza."""
        if not fde.lsda:
            return None
        m = self.m
        b = m.read(fde.lsda, 4096)
        p = 0
        lp_enc = b[p]
        p += 1
        lp_start = fde.start
        if lp_enc != 0xFF:
            lp_start, p = _read_ptr(b, p, lp_enc, fde.lsda + p)
        tt_enc = b[p]
        p += 1
        tt_base = None
        if tt_enc != 0xFF:
            tt_off, p = _uleb(b, p)
            tt_base = p + tt_off
        cs_enc = b[p]
        p += 1
        cs_len, p = _uleb(b, p)
        cs_end = p + cs_len
        actions = cs_end
        while p < cs_end:
            start, p = _read_ptr(b, p, cs_enc, fde.lsda + p)
            length, p = _read_ptr(b, p, cs_enc, fde.lsda + p)
            lp, p = _read_ptr(b, p, cs_enc, fde.lsda + p)
            action, p = _uleb(b, p)
            if lp_start + start <= pc < lp_start + start + length:
                if lp == 0:
                    return None
                if action == 0:
                    return lp_start + lp, 0, False
                a = actions + action - 1
                cleanup = False
                while True:
                    flt, q = _sleb(b, a)
                    nxt, _ = _sleb(b, q)
                    if flt > 0:
                        t = struct.unpack_from("<I", b, tt_base - 4 * flt)[0]
                        if t == 0 or self._matches(t, tinfo):
                            return lp_start + lp, flt, True
                    elif flt == 0:
                        cleanup = True
                    if nxt == 0:
                        break
                    a = q + nxt
                return (lp_start + lp, 0, False) if cleanup else None
        # Fora da tabela o libgcc chamaria terminate(); aqui o frame só é
        # desempilhado (acontece no call site do próprio _Unwind_Resume).
        return None

    def _matches(self, catch: int, thrown: int) -> bool:
        if catch == thrown:
            return True
        # char* lançado casa com catch (const char*).
        return self._type_name(catch) == "_ZTIPKc" and self._type_name(thrown) == "_ZTIPc"

    def _type_name(self, tinfo: int) -> str:
        if not hasattr(self, "_names"):
            self._names = {a: n.split("@")[0] for n, a in self.m.image.symbols.items()}
        return self._names.get(tinfo, "")

    # ------------------------------------------------------------ throw
    def throw(self, regs: dict[int, int], obj: int, tinfo: int, type_name: str, value) -> None:
        """Procura o catch a partir de regs (o frame que fez a chamada de
        throw ou _Unwind_Resume) e instala o primeiro landing pad do caminho
        (uma limpeza ou o próprio catch).

        A chamada externa (o harness) conta como um catch(...): sem catch no
        original, as limpezas rodam até ela e só então sai CxxException,
        como quando quem chama a função no jogo captura a exceção."""
        from .machine import RETURN_SENTINEL, CxxException
        r: dict[int, int] | None = regs
        caught = False
        while r is not None and r[RA] != RETURN_SENTINEL:  # fase 1: só procura
            fde = self.find(r[RA] - 1)
            if fde is None:
                break
            land = self._landing(fde, r[RA] - 1, tinfo)
            if land and land[2]:
                caught = True
                break
            r = self.step(r)
        if not caught and (r is None or r[RA] != RETURN_SENTINEL):
            raise CxxException(type_name, value)  # frame desconhecido (callback)
        r = regs
        while r is not None and r[RA] != RETURN_SENTINEL:  # fase 2
            fde = self.find(r[RA] - 1)
            if fde is None:
                break
            land = self._landing(fde, r[RA] - 1, tinfo)
            if land:
                self._install(r, land[0], obj, land[1])
                return
            r = self.step(r)
        raise CxxException(type_name, value)

    def _install(self, regs: dict[int, int], lp: int, obj: int, selector: int) -> None:
        uc = self.m.uc
        # regs descreve o frame no ponto da chamada: ESP é o do chamador já
        # sem o endereço de retorno; o landing pad roda nesse frame.
        uc.reg_write(UC_X86_REG_ESP, regs[ESP])
        for r, u in _UC.items():
            uc.reg_write(u, regs[r])
        uc.reg_write(UC_X86_REG_EAX, obj)
        uc.reg_write(UC_X86_REG_EDX, selector)
        uc.reg_write(UC_X86_REG_EIP, lp)


def frame_regs(m) -> dict[int, int]:
    """Registradores do frame que chamou o stub atual ([ESP] = retorno)."""
    uc = m.uc
    esp = uc.reg_read(UC_X86_REG_ESP)
    regs = {r: uc.reg_read(u) for r, u in _UC.items()}
    regs[RA] = m.read_u32(esp)
    regs[ESP] = esp + 4
    return regs
