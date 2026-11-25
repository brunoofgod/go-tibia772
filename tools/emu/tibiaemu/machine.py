"""Máquina i386 que executa funções isoladas do bin/game no Unicorn.

Mapa de memória:
    0x08048000..   segmentos PT_LOAD do binário (texto, dados, BSS de ~106 MB)
    0x30000000     heap (malloc/new), alocador simples
    0x60000000     área de dados externos (objetos da libc/libstdc++ referenciados)
    0x70000000     thunks: um slot por import da PLT; interceptados por hook
    0x7F000000     pilha

Chamadas seguem o cdecl do G++ 3.2 em i386: argumentos na pilha, da direita
para a esquerda; `this` é o primeiro argumento; referências são ponteiros;
retorno em EAX (EDX:EAX para 64 bits). Funções que devolvem struct por valor
recebem um ponteiro oculto como primeiro argumento (passe-o explicitamente).
"""
from __future__ import annotations

import struct
from typing import Callable

from unicorn import (UC_ARCH_X86, UC_HOOK_CODE, UC_HOOK_MEM_INVALID, UC_MODE_32,
                     UC_PROT_ALL, Uc, UcError)
from unicorn.x86_const import (UC_X86_REG_EAX, UC_X86_REG_EBP, UC_X86_REG_EBX,
                               UC_X86_REG_EDI, UC_X86_REG_EDX, UC_X86_REG_EIP,
                               UC_X86_REG_ESI, UC_X86_REG_ESP, UC_X86_REG_FPCW)

from . import loader

PAGE = 0x1000
HEAP_BASE, HEAP_SIZE = 0x30000000, 64 << 20
EXT_BASE, EXT_SIZE = 0x60000000, 1 << 20
THUNK_BASE, THUNK_SLOT = 0x70000000, 16
STACK_BASE, STACK_SIZE = 0x7F000000, 8 << 20
RETURN_SENTINEL = THUNK_BASE + 0xFFFF0  # endereço de retorno da chamada externa
NO_RETURN = object()  # um stub que devolve isto já ajustou EIP/ESP (throw)


class EmuError(Exception):
    """Falha na emulação, com contexto para depuração."""


class CxxException(Exception):
    """O código original lançou uma exceção C++ (__cxa_throw).

    Só sai daqui o que nenhum catch pega (ver unwind.py). type_name é o
    símbolo do typeinfo (ex.: "_ZTIPKc" para const char*) e value é o
    valor lido do objeto quando o tipo é conhecido (o texto, para const
    char*).
    """

    def __init__(self, type_name: str, value):
        super().__init__(f"exceção C++ {type_name}: {value!r}")
        self.type_name = type_name
        self.value = value


def _align_down(x: int) -> int:
    return x & ~(PAGE - 1)


def _align_up(x: int) -> int:
    return (x + PAGE - 1) & ~(PAGE - 1)


class Machine:
    def __init__(self, image: loader.Image, stubs: dict[str, Callable] | None = None) -> None:
        from .libc import default_stubs, LibcState

        self.image = image
        self.uc = Uc(UC_ARCH_X86, UC_MODE_32)
        self.stubs = dict(default_stubs())
        if stubs:
            self.stubs.update(stubs)
        self._error: Exception | None = None
        self.calls: list[str] = []  # imports chamados na última execução (diagnóstico)

        for seg in image.segments:
            start, end = _align_down(seg.vaddr), _align_up(seg.vaddr + seg.memsz)
            self.uc.mem_map(start, end - start, UC_PROT_ALL)
            self.uc.mem_write(seg.vaddr, seg.data)

        self.uc.mem_map(HEAP_BASE, HEAP_SIZE, UC_PROT_ALL)
        self._heap_top = HEAP_BASE
        self._allocs: dict[int, int] = {}
        self.uc.mem_map(EXT_BASE, EXT_SIZE, UC_PROT_ALL)
        self._ext_top = EXT_BASE
        self._ext: dict[str, int] = {}
        self.libc = LibcState(self)
        self.uc.mem_map(STACK_BASE, STACK_SIZE, UC_PROT_ALL)
        self.uc.mem_map(THUNK_BASE, 0x100000, UC_PROT_ALL)
        self.uc.mem_write(THUNK_BASE, b"\xf4" * 0x100000)  # hlt: falha visível se o hook não pegar

        self._thunk_names: list[str] = []
        self._thunk_addr: dict[str, int] = {}
        self._apply_relocations()

        self.uc.hook_add(UC_HOOK_CODE, self._on_thunk, begin=THUNK_BASE, end=THUNK_BASE + 0xFFFEF)
        self.uc.hook_add(UC_HOOK_MEM_INVALID, self._on_invalid_mem)

        from .libc import default_overrides
        self.overrides: dict[int, str] = {}
        self._override_hooks: dict[int, int] = {}
        for sym, impl in default_overrides().items():
            if sym in image.symbols:
                self.override(sym, impl)

    def override(self, fn: str | int, impl: Callable) -> None:
        """Substitui uma função INTERNA do binário por um stub Python.

        Serve para funções de infraestrutura do original (ex.: error(), que
        escreve no log) que não fazem parte do que se quer verificar. O stub
        segue o mesmo contrato dos stubs de import.
        """
        addr = self.resolve(fn)
        name = fn if isinstance(fn, str) else f"{addr:#x}"
        self.restore(addr)
        self.overrides[addr] = name

        def hook(uc: Uc, address: int, size: int, _user) -> None:
            self._run_stub(uc, name, impl)

        self._override_hooks[addr] = self.uc.hook_add(UC_HOOK_CODE, hook, begin=addr, end=addr)

    def restore(self, fn: str | int) -> None:
        """Desfaz override(): a função original volta a ser executada."""
        addr = self.resolve(fn)
        handle = self._override_hooks.pop(addr, None)
        if handle is not None:
            self.uc.hook_del(handle)
        self.overrides.pop(addr, None)

    def callback(self, impl: Callable, name: str = "callback") -> int:
        """Cria um ponteiro de função que chama impl (contrato de stub).

        Serve para passar callbacks a funções originais (ex.: o tratador de
        TreatAllFiles). Devolve o endereço a passar como argumento.
        """
        cb_name = f"{name}#{len(self._thunk_names)}"
        addr = self._thunk_for(cb_name)
        self.stubs[cb_name] = impl
        return addr

    # ------------------------------------------------------------ relocações
    def _thunk_for(self, name: str) -> int:
        if name not in self._thunk_addr:
            addr = THUNK_BASE + len(self._thunk_names) * THUNK_SLOT
            self._thunk_names.append(name)
            self._thunk_addr[name] = addr
        return self._thunk_addr[name]

    def ext_object(self, name: str, size: int = 64) -> int:
        """Endereço de um objeto externo (da libc/libstdc++) simulado."""
        if name not in self._ext:
            self._ext[name] = self._ext_top
            self._ext_top += (max(size, 16) + 15) & ~15
            if self._ext_top > EXT_BASE + EXT_SIZE:
                raise EmuError("área de objetos externos esgotada")
        return self._ext[name]

    def _apply_relocations(self) -> None:
        for r in self.image.relocs:
            if r.type == loader.R_386_JUMP_SLOT:
                self.write_u32(r.offset, self._thunk_for(r.sym))
            elif r.type in (loader.R_386_GLOB_DAT, loader.R_386_32):
                if r.sym == "__gmon_start__":
                    self.write_u32(r.offset, 0)  # símbolo fraco ausente
                elif r.sym in self.image.symbols:
                    self.write_u32(r.offset, self.image.symbols[r.sym])  # cópia local (R_386_COPY)
                elif r.sym_is_func:
                    self.write_u32(r.offset, self._thunk_for(r.sym))
                else:
                    base = self.read_u32(r.offset) if r.type == loader.R_386_32 else 0
                    self.write_u32(r.offset, self.ext_object(r.sym) + base)
            elif r.type == loader.R_386_COPY:
                pass  # o espaço já existe no BSS do binário, zerado
            else:
                raise EmuError(f"relocação não suportada: tipo {r.type} em {r.offset:#x} ({r.sym})")

    # ------------------------------------------------------------ memória
    def read(self, addr: int, size: int) -> bytes:
        return bytes(self.uc.mem_read(addr, size))

    def write(self, addr: int, data: bytes) -> None:
        self.uc.mem_write(addr, data)

    def read_u32(self, addr: int) -> int:
        return struct.unpack("<I", self.read(addr, 4))[0]

    def read_i32(self, addr: int) -> int:
        return struct.unpack("<i", self.read(addr, 4))[0]

    def write_u32(self, addr: int, value: int) -> None:
        self.write(addr, struct.pack("<I", value & 0xFFFFFFFF))

    def read_cstr(self, addr: int, limit: int = 16 << 20) -> bytes:
        out = bytearray()
        while len(out) < limit:
            chunk = self.read(addr + len(out), 256)
            i = chunk.find(b"\0")
            if i >= 0:
                out += chunk[:i]
                return bytes(out)
            out += chunk
        raise EmuError(f"string sem terminador em {addr:#x}")

    def malloc(self, size: int) -> int:
        size = max(size, 1)
        addr = self._heap_top
        self._heap_top += (size + 15) & ~15
        if self._heap_top > HEAP_BASE + HEAP_SIZE:
            raise EmuError("heap do emulador esgotado")
        self._allocs[addr] = size
        self.write(addr, b"\0" * size)
        return addr

    def free(self, addr: int) -> None:
        self._allocs.pop(addr, None)  # alocador de avanço: nunca reaproveita

    def alloc_size(self, addr: int) -> int | None:
        return self._allocs.get(addr)

    def cstring(self, s: bytes | str) -> int:
        if isinstance(s, str):
            s = s.encode("latin-1")
        addr = self.malloc(len(s) + 1)
        self.write(addr, s + b"\0")
        return addr

    # ------------------------------------------------------------ símbolos
    def resolve(self, fn: str | int) -> int:
        """Endereço por inteiro, '0x…', símbolo mangled ou nome do DWARF."""
        if isinstance(fn, int):
            return fn
        if fn.startswith("0x"):
            return int(fn, 16)
        if fn in self.image.symbols:
            return self.image.symbols[fn]
        cands = self.image.functions_by_name.get(fn, [])
        if not cands:
            raise EmuError(f"função desconhecida: {fn}")
        if len({size for _, size in cands}) > 1:
            lst = ", ".join(f"{a:#x}" for a, _ in cands)
            raise EmuError(f"nome ambíguo {fn}: {lst}; use o endereço")
        return cands[0][0]  # C1/C2 duplicados têm o mesmo corpo

    def global_addr(self, name: str) -> int:
        if name not in self.image.symbols:
            raise EmuError(f"global desconhecida: {name}")
        return self.image.symbols[name]

    # ------------------------------------------------------------ execução
    def call(self, fn: str | int, args: list[int] | tuple[int, ...] = (),
             max_instructions: int = 50_000_000) -> tuple[int, int]:
        """Executa a função e devolve (EAX, EDX)."""
        addr = self.resolve(fn)
        esp = STACK_BASE + STACK_SIZE - 0x1000
        for a in reversed(list(args)):
            esp -= 4
            self.write_u32(esp, a)
        esp -= 4
        self.write_u32(esp, RETURN_SENTINEL)
        self.uc.reg_write(UC_X86_REG_ESP, esp)
        for reg in (UC_X86_REG_EBP, UC_X86_REG_EAX, UC_X86_REG_EBX, UC_X86_REG_ESI,
                    UC_X86_REG_EDI, UC_X86_REG_EDX):
            self.uc.reg_write(reg, 0)
        # x87 como num processo Linux (FNINIT): precisão estendida (64 bits)
        # e arredondamento ao mais próximo. O Unicorn começa com 0, que é
        # precisão simples.
        self.uc.reg_write(UC_X86_REG_FPCW, 0x37F)
        self._error = None
        self.calls = []
        self.libc.exceptions.clear()
        self.libc.caught.clear()
        try:
            self.uc.emu_start(addr, RETURN_SENTINEL, count=max_instructions)
        except UcError as e:
            if self._error is None:
                eip = self.uc.reg_read(UC_X86_REG_EIP)
                raise EmuError(f"{e} em EIP={eip:#x} ao executar {fn} ({addr:#x}); imports: {self.calls[-5:]}") from None
        if self._error is not None:
            raise self._error
        eip = self.uc.reg_read(UC_X86_REG_EIP)
        if eip != RETURN_SENTINEL:
            raise EmuError(f"{fn} não retornou em {max_instructions} instruções (EIP={eip:#x})")
        return self.uc.reg_read(UC_X86_REG_EAX), self.uc.reg_read(UC_X86_REG_EDX)

    def unwinder(self):
        """O desempilhador de exceções (lê o .eh_frame na primeira vez)."""
        if getattr(self, "_unwinder", None) is None:
            from .unwind import Unwinder
            self._unwinder = Unwinder(self)
        return self._unwinder

    def uc_esp(self) -> int:
        """ESP atual. Dentro de um stub, [ESP] é o endereço de retorno."""
        return self.uc.reg_read(UC_X86_REG_ESP)

    def arg(self, i: int) -> int:
        """i-ésimo argumento (base 0) dentro de um stub."""
        return self.read_u32(self.uc_esp() + 4 + 4 * i)

    def _on_thunk(self, uc: Uc, address: int, size: int, _user) -> None:
        if address == RETURN_SENTINEL:
            return
        name = self._thunk_names[(address - THUNK_BASE) // THUNK_SLOT]
        self._run_stub(uc, name, self.stubs.get(name))

    def _run_stub(self, uc: Uc, name: str, impl: Callable | None) -> None:
        esp = uc.reg_read(UC_X86_REG_ESP)
        ret = self.read_u32(esp)
        self.calls.append(name)
        try:
            if impl is None:
                raise EmuError(f"stub não implementado: {name} (chamado de {ret:#x}). "
                               "Implemente em tools/emu/tibiaemu/libc.py")
            result = impl(self)
            if result is NO_RETURN:
                return
            if isinstance(result, tuple):
                uc.reg_write(UC_X86_REG_EAX, result[0] & 0xFFFFFFFF)
                uc.reg_write(UC_X86_REG_EDX, result[1] & 0xFFFFFFFF)
            elif result is not None:
                uc.reg_write(UC_X86_REG_EAX, result & 0xFFFFFFFF)
        except Exception as e:  # noqa: BLE001 — repassado depois do emu_stop
            from .libc import ProcessExit
            passthrough = (EmuError, CxxException, ProcessExit)
            self._error = e if isinstance(e, passthrough) else EmuError(f"{name}: {e!r}")
            uc.emu_stop()
            return
        uc.reg_write(UC_X86_REG_ESP, esp + 4)  # ret (cdecl: quem chamou limpa os args)
        uc.reg_write(UC_X86_REG_EIP, ret)

    def _on_invalid_mem(self, uc: Uc, access: int, address: int, size: int, value: int, _user) -> bool:
        eip = uc.reg_read(UC_X86_REG_EIP)
        self._error = EmuError(f"acesso inválido à memória em {address:#x} (EIP={eip:#x}); imports: {self.calls[-5:]}")
        return False
