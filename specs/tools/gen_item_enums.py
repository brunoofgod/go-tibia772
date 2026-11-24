"""Gera internal/game/domain/item/enums.go a partir do bin/game original.

As enums (FLAG, TYPEATTRIBUTE, INSTANCEATTRIBUTE, SPECIALMEANING) vêm do
DWARF de objects.c; os nomes e as tabelas de flags, de .data
(FlagNames, TypeAttributeNames, TypeAttributeFlags, InstanceAttributeFlags).

uso: python -I specs/tools/gen_item_enums.py <bin/game> <saída.go>
Depois: gofmt -w <saída.go>
"""
import struct
import sys

from elftools.elf.elffile import ELFFile

INSTANCE_NAMES = {
    "CONTENT": "Content", "CHESTQUESTNUMBER": "ChestQuestNumber", "AMOUNT": "Amount",
    "KEYNUMBER": "KeyNumber", "KEYHOLENUMBER": "KeyholeNumber", "DOORLEVEL": "DoorLevel",
    "DOORQUESTNUMBER": "DoorQuestNumber", "DOORQUESTVALUE": "DoorQuestValue", "CHARGES": "Charges",
    "TEXTSTRING": "TextString", "EDITOR": "Editor", "CONTAINERLIQUIDTYPE": "ContainerLiquidType",
    "POOLLIQUIDTYPE": "PoolLiquidType", "ABSTELEPORTDESTINATION": "AbsTeleportDestination",
    "RESPONSIBLE": "Responsible", "REMAININGEXPIRETIME": "RemainingExpireTime",
    "SAVEDEXPIRETIME": "SavedExpireTime", "REMAININGUSES": "RemainingUses",
}
# Nomes do arquivo com maiúsculas consistentes no Go.
ATTR_GO = {"KeydoorTarget": "KeyDoorTarget", "NamedoorTarget": "NameDoorTarget",
           "LeveldoorTarget": "LevelDoorTarget", "QuestdoorTarget": "QuestDoorTarget",
           "WearoutTarget": "WearOutTarget"}


def main(binary: str, out: str) -> None:
    f = open(binary, "rb")
    elf = ELFFile(f)
    enums: dict[str, list[tuple[str, int]]] = {}
    for cu in elf.get_dwarf_info().iter_CUs():
        top = cu.get_top_DIE()
        if b"objects.c" not in top.attributes["DW_AT_name"].value:
            continue
        for die in top.iter_children():
            if die.tag == "DW_TAG_enumeration_type" and "DW_AT_name" in die.attributes:
                enums[die.attributes["DW_AT_name"].value.decode()] = [
                    (c.attributes["DW_AT_name"].value.decode(), c.attributes["DW_AT_const_value"].value)
                    for c in die.iter_children() if c.tag == "DW_TAG_enumerator"]
    syms = {s.name: s["st_value"] for s in elf.get_section_by_name(".symtab").iter_symbols()}
    segs = [(s["p_vaddr"], s["p_memsz"], s.data()) for s in elf.iter_segments() if s["p_type"] == "PT_LOAD"]

    def rd(a, n):
        for va, sz, data in segs:
            if va <= a < va + sz:
                d = data[a - va:a - va + n]
                return d + bytes(n - len(d))
        raise KeyError(hex(a))

    flag_names = [rd(syms["FlagNames"] + 20 * i, 20).split(b"\0")[0].decode() for i in range(66)]
    attr_names = [rd(syms["TypeAttributeNames"] + 30 * i, 30).split(b"\0")[0].decode() for i in range(62)]
    taf = struct.unpack("<62i", rd(syms["TypeAttributeFlags"], 248))
    iaf = struct.unpack("<18i", rd(syms["InstanceAttributeFlags"], 72))
    def camel(s):
        out = "".join(w.capitalize() for w in s.lower().split("_"))
        for a, b in (("Magicfield", "MagicField"), ("Magicwall", "MagicWall"), ("Tenthousand", "TenThousand"),
                     ("Righthand", "RightHand"), ("Lefthand", "LeftHand")):
            out = out.replace(a, b)
        return out
    attr_go = lambda n: ATTR_GO.get(n, n)  # noqa: E731

    o = ["// Código gerado a partir do DWARF e das tabelas FlagNames, TypeAttributeNames,",
         "// TypeAttributeFlags e InstanceAttributeFlags do bin/game; não edite à mão.",
         "// Gerador: specs/tools/gen_item_enums.py.",
         "", "package item", "",
         "// Flag é uma propriedade de um tipo de objeto (Flags = {…} em objects.srv).",
         "//", "// origin: FLAG (objects.c), 66 valores", "type Flag int32", "", "const ("]
    o += [f"\tFlag{n} Flag = {v} // {e}" for (e, v), n in zip(enums["FLAG"], flag_names)]
    o += [")", "", "// NumFlags é o número de flags (FLAGS do original).", "const NumFlags = 66", "",
          "// TypeAttribute é um valor numérico de um tipo de objeto (Attributes = {…}).",
          "//", "// origin: TYPEATTRIBUTE (objects.c), 62 valores", "type TypeAttribute int32", "", "const ("]
    o += [f"\tAttr{attr_go(n)} TypeAttribute = {v} // {e}" for (e, v), n in zip(enums["TYPEATTRIBUTE"], attr_names)]
    o += [")", "", "// NumTypeAttributes é o número de atributos de tipo (TYPEATTRIBUTES).",
          "const NumTypeAttributes = 62", "",
          "// InstanceAttribute é um valor guardado em cada instância de objeto.",
          "//", "// origin: INSTANCEATTRIBUTE (objects.c), 18 valores", "type InstanceAttribute int32", "", "const ("]
    o += [f"\tInstance{INSTANCE_NAMES[e]} InstanceAttribute = {v} // {e}" for e, v in enums["INSTANCEATTRIBUTE"]]
    o += [")", "", "// NumInstanceAttributes é o número de atributos de instância (INSTANCEATTRIBUTES).",
          "const NumInstanceAttributes = 18", "",
          "// SpecialMeaning identifica um tipo de objeto com papel fixo nas regras",
          "// (moedas, depot, sangue, campos mágicos…), marcado com o atributo Meaning.",
          "//", "// origin: SPECIALMEANING (objects.c)", "type SpecialMeaning int32", "", "const ("]
    o += [f"\tMeaning{camel(e)} SpecialMeaning = {v} // {e}" for e, v in enums["SPECIALMEANING"]]
    o += [")", "", "// maxMeaning é o maior SpecialMeaning aceito (SPECIALMEANINGS do original).",
          "const maxMeaning = 49", "",
          "// flagNames são os nomes aceitos em objects.srv (FlagNames[66][20]).",
          "var flagNames = [NumFlags]string{"]
    o += [f'\t"{n}",' for n in flag_names]
    o += ["}", "", "// typeAttributeNames são os nomes aceitos em objects.srv (TypeAttributeNames[62][30]).",
          "var typeAttributeNames = [NumTypeAttributes]string{"]
    o += [f'\t"{n}",' for n in attr_names]
    o += ["}", "",
          "// typeAttributeFlags é a flag que um tipo precisa ter para que o atributo",
          "// seja lido (TypeAttributeFlags[62]).",
          "//", "// QUIRK: Meaning depende de Bank (0), não de Special.",
          "var typeAttributeFlags = [NumTypeAttributes]Flag{"]
    o += [f"\tFlag{flag_names[fl]}, // Attr{attr_go(attr_names[i])}" for i, fl in enumerate(taf)]
    o += ["}", "", "// instanceAttributeFlags é a flag que dá a um tipo cada atributo de",
          "// instância (InstanceAttributeFlags[18]).", "var instanceAttributeFlags = [NumInstanceAttributes]Flag{"]
    o += [f"\tFlag{flag_names[fl]}, // Instance{INSTANCE_NAMES[enums['INSTANCEATTRIBUTE'][i][0]]}"
          for i, fl in enumerate(iaf)]
    o += ["}", ""]
    open(out, "w", encoding="utf-8", newline="\n").write("\n".join(o))


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
