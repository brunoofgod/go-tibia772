"""Stubs mínimos da libstdc++ 3.2: um std::ifstream que lê inteiros do FakeOS.

Só o necessário para LoadConversionList (objects.c): construir e destruir o
ifstream, open/close do filebuf e operator>>(int&). O estado do stream
(goodbit/eofbit/failbit/badbit) fica na memória do objeto, onde o código
original o lê.

Layout de std::ifstream no ABI do GCC 3.2 (i386), conferido no binário:
  +0x00 istream (vptr, gcount)
  +0x08 filebuf
  +0x90 basic_ios (virtual base); o estado (_M_streambuf_state) fica em +0x14
"""
from __future__ import annotations

from typing import TYPE_CHECKING, Callable

if TYPE_CHECKING:
    from .machine import Machine

GOODBIT, BADBIT, EOFBIT, FAILBIT = 0, 1, 2, 4
IFSTREAM_FILEBUF = 0x08  # istream -> filebuf
IFSTREAM_IOS = 0x90      # istream -> basic_ios
IOS_STATE = 0x14         # basic_ios -> estado
INT_MIN, INT_MAX = -(1 << 31), (1 << 31) - 1
SPACE = b" \t\n\v\f\r"


def _ios_init(m: "Machine") -> int:
    m.write_u32(m.arg(0) + IOS_STATE, GOODBIT)
    return 0


def _ios_clear(m: "Machine") -> int:
    m.write_u32(m.arg(0) + IOS_STATE, m.arg(1))
    return 0


def _filebuf_open(m: "Machine") -> int:
    fs, fb = m.libc.os, m.arg(0)
    path = m.read_cstr(m.arg(1))
    if fs.fopen_fail or path not in fs.files:
        return 0
    # O ifstream fica na pilha: o mesmo endereço volta a cada chamada, e uma
    # exceção no meio da leitura não passa pelo destrutor.
    fs.streams[fb] = [path, 0]
    return fb


def _filebuf_close(m: "Machine") -> int:
    fs, fb = m.libc.os, m.arg(0)
    if fs.streams.pop(fb, None) is None:
        return 0
    return fb


def _extract_int(m: "Machine") -> int:
    """istream::operator>>(int&): pula espaços, lê sinal e dígitos.

    Como na libstdc++ 3.2: com o stream já em erro (ou no fim), só liga o
    failbit; sem dígitos ou com estouro, liga o failbit e não altera o
    destino; chegar ao fim do arquivo liga o eofbit.
    """
    fs, this, dst = m.libc.os, m.arg(0), m.arg(1)
    ios = this + IFSTREAM_IOS
    state = m.read_u32(ios + IOS_STATE)
    stream = fs.streams.get(this + IFSTREAM_FILEBUF)
    if state != GOODBIT or stream is None:
        m.write_u32(ios + IOS_STATE, state | FAILBIT)
        return this
    path, pos = stream
    data = bytes(fs.files.get(path, b""))
    while pos < len(data) and data[pos] in SPACE:
        pos += 1
    if pos >= len(data):
        stream[1] = pos
        m.write_u32(ios + IOS_STATE, state | EOFBIT | FAILBIT)
        return this
    start = pos
    if data[pos] in b"+-":
        pos += 1
    digits = pos
    while pos < len(data) and 0x30 <= data[pos] <= 0x39:
        pos += 1
    stream[1] = pos
    if pos >= len(data):
        state |= EOFBIT
    if pos == digits:
        state |= FAILBIT
    else:
        v = int(data[start:pos])
        if INT_MIN <= v <= INT_MAX:
            m.write_u32(dst, v & 0xFFFFFFFF)
        else:
            state |= FAILBIT
    m.write_u32(ios + IOS_STATE, state)
    return this


def _noop(_m: "Machine") -> int:
    return 0


def stubs() -> dict[str, Callable]:
    return {
        "_ZNSt8ios_baseC2Ev": _noop,
        "_ZNSt8ios_baseD2Ev": _noop,
        "_ZNSiC2EPSt15basic_streambufIcSt11char_traitsIcEE": _noop,
        "_ZNSiD2Ev": _noop,
        "_ZNSt13basic_filebufIcSt11char_traitsIcEEC1Ev": _noop,
        "_ZNSt13basic_filebufIcSt11char_traitsIcEED1Ev": _filebuf_close,
        "_ZNSt12__basic_fileIcED1Ev": _noop,
        "_ZNSt15basic_streambufIcSt11char_traitsIcEED2Ev": _noop,
        "_ZNSt9basic_iosIcSt11char_traitsIcEED2Ev": _noop,
        "_ZNSt9basic_iosIcSt11char_traitsIcEE4initEPSt15basic_streambufIcS1_E": _ios_init,
        "_ZNSt9basic_iosIcSt11char_traitsIcEE5clearESt12_Ios_Iostate": _ios_clear,
        "_ZNSt13basic_filebufIcSt11char_traitsIcEE4openEPKcSt13_Ios_Openmode": _filebuf_open,
        "_ZNSt13basic_filebufIcSt11char_traitsIcEE5closeEv": _filebuf_close,
        "_ZNSirsERi": _extract_int,
    }
