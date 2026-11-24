"""Leitura do ELF original: segmentos, relocações dinâmicas e símbolos.

Nada aqui executa código; só descreve o binário para a Machine.
"""
from __future__ import annotations

import csv
import os
from dataclasses import dataclass, field

from elftools.elf.elffile import ELFFile

# Tipos de relocação i386 que aparecem no bin/game.
R_386_32 = 1
R_386_COPY = 5
R_386_GLOB_DAT = 6
R_386_JUMP_SLOT = 7


@dataclass
class Segment:
    vaddr: int
    memsz: int
    data: bytes  # conteúdo do arquivo (filesz); o resto é zero (BSS)


@dataclass
class Reloc:
    offset: int  # endereço que recebe o valor
    type: int
    sym: str
    sym_is_func: bool


@dataclass
class Image:
    path: str
    entry: int
    segments: list[Segment]
    relocs: list[Reloc]
    # nome do símbolo (.symtab) -> endereço; inclui funções e objetos
    symbols: dict[str, int]
    sym_sizes: dict[str, int]
    # nome original (DWARF, do functions.csv) -> lista de (endereço, tamanho)
    functions_by_name: dict[str, list[tuple[int, int]]] = field(default_factory=dict)
    # nome da seção -> (endereço, tamanho); para .eh_frame e .gcc_except_table
    sections: dict[str, tuple[int, int]] = field(default_factory=dict)


def load_image(path: str, functions_csv: str | None = None) -> Image:
    with open(path, "rb") as f:
        elf = ELFFile(f)
        segments = [
            Segment(s["p_vaddr"], s["p_memsz"], s.data())
            for s in elf.iter_segments()
            if s["p_type"] == "PT_LOAD"
        ]

        dynsym = elf.get_section_by_name(".dynsym")
        relocs: list[Reloc] = []
        for secname in (".rel.dyn", ".rel.plt"):
            sec = elf.get_section_by_name(secname)
            if sec is None:
                continue
            for r in sec.iter_relocations():
                sym = dynsym.get_symbol(r["r_info_sym"])
                relocs.append(Reloc(
                    offset=r["r_offset"],
                    type=r["r_info_type"],
                    sym=sym.name,
                    sym_is_func=sym["st_info"]["type"] == "STT_FUNC" or r["r_info_type"] == R_386_JUMP_SLOT,
                ))

        symbols: dict[str, int] = {}
        sizes: dict[str, int] = {}
        symtab = elf.get_section_by_name(".symtab")
        for s in symtab.iter_symbols():
            if s.name and s["st_value"] and s["st_shndx"] != "SHN_UNDEF":
                symbols.setdefault(s.name, s["st_value"])
                sizes.setdefault(s.name, s["st_size"])

        img = Image(path, elf.header["e_entry"], segments, relocs, symbols, sizes)
        for sec in elf.iter_sections():
            if sec["sh_addr"]:
                img.sections[sec.name] = (sec["sh_addr"], sec["sh_size"])

    if functions_csv and os.path.exists(functions_csv):
        with open(functions_csv, newline="") as f:
            for row in csv.DictReader(f):
                img.functions_by_name.setdefault(row["function"], []).append(
                    (int(row["address"], 16), int(row["size"])))
    return img
