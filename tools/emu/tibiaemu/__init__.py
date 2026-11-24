"""tibiaemu: executa funções isoladas do bin/game original (i386) no Unicorn.

Uso básico:

    from tibiaemu import open_machine
    m = open_machine("../tibia-game.tarball/bin/game")
    m.libc.now = 1147953600
    h, mi = m.malloc(4), m.malloc(4)
    m.call("GetRealTime", [h, mi])
    print(m.read_i32(h), m.read_i32(mi))
"""
from __future__ import annotations

import os

from .loader import Image, load_image
from .machine import EmuError, Machine

__all__ = ["EmuError", "Image", "Machine", "load_image", "open_machine", "default_functions_csv"]


def default_functions_csv() -> str:
    here = os.path.dirname(os.path.abspath(__file__))
    return os.path.normpath(os.path.join(here, "..", "..", "..", "specs", "inventory", "functions.csv"))


def open_machine(binary: str | None = None, functions_csv: str | None = None) -> Machine:
    binary = binary or os.environ.get("TIBIA_GAME_BIN")
    if not binary:
        raise EmuError("informe o caminho do bin/game (argumento ou TIBIA_GAME_BIN)")
    return Machine(load_image(binary, functions_csv or default_functions_csv()))
