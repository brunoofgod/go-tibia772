"""Gera o inventario de funcoes/tipos do bin/game a partir do DWARF.
Uso (na raiz do repo): python -I specs/tools/gen_inventory.py <tarball>/bin/game specs/inventory
O binario original NUNCA entra no repositorio; aponte para a copia local do tarball.
Requer: pip install pyelftools
"""
import sys, os, csv, collections
from elftools.elf.elffile import ELFFile

SKIP = {'start.S','init.c','crti.S','crtn.S'}

def name_of(d):
    a = d.attributes.get('DW_AT_name')
    return a.value.decode() if a else None

def main(binpath, outdir):
    e = ELFFile(open(binpath, 'rb')); dw = e.get_dwarf_info()
    # tamanhos via symtab
    sizes = {}
    for s in e.get_section_by_name('.symtab').iter_symbols():
        if s['st_info']['type'] == 'STT_FUNC' and s['st_value']:
            sizes[s['st_value']] = (s.name, s['st_size'])
    funcs = []; types = []; mods = collections.OrderedDict()
    for cu in dw.iter_CUs():
        top = cu.get_top_DIE(); cuname = os.path.basename(name_of(top) or '?')
        if cuname in SKIP: continue
        m = mods.setdefault(cuname, {'funcs':0,'bytes':0})
        # mapa offset->DIE para resolver DW_AT_specification (metodos)
        for d in cu.iter_DIEs():
            if d.tag == 'DW_TAG_subprogram' and 'DW_AT_low_pc' in d.attributes:
                lo = d.attributes['DW_AT_low_pc'].value
                hi = d.attributes['DW_AT_high_pc'].value
                size = hi - lo if hi > lo else hi
                if lo == 0: continue  # copia descartada (COMDAT/inline)
                nm = name_of(d); line = d.attributes.get('DW_AT_decl_line')
                src = d
                if 'DW_AT_abstract_origin' in src.attributes:
                    src = src.get_DIE_from_attribute('DW_AT_abstract_origin')
                    nm = nm or name_of(src); line = line or src.attributes.get('DW_AT_decl_line')
                if 'DW_AT_specification' in src.attributes:
                    sd = src.get_DIE_from_attribute('DW_AT_specification')
                    nm = nm or name_of(sd)
                    par = sd.get_parent()
                    if par is not None and par.tag in ('DW_TAG_structure_type','DW_TAG_class_type'):
                        nm = f"{name_of(par)}::{nm}"
                    line = line or sd.attributes.get('DW_AT_decl_line')
                mangled = sizes.get(lo, (None,))[0]
                if (nm or '').startswith(('__static_initialization','_GLOBAL_','__tcf')) or nm is None:
                    nm = nm or mangled or '?'
                nparams = sum(1 for c in d.iter_children() if c.tag == 'DW_TAG_formal_parameter')
                nlocals = sum(1 for c in d.iter_children() if c.tag == 'DW_TAG_variable')
                funcs.append([cuname, nm, mangled or '', f"0x{lo:08x}", size,
                              line.value if line else '', nparams, nlocals])
                m['funcs'] += 1; m['bytes'] += size
            elif d.tag in ('DW_TAG_structure_type','DW_TAG_enumeration_type') and name_of(d) \
                    and 'DW_AT_declaration' not in d.attributes and d.get_parent().tag == 'DW_TAG_compile_unit':
                dl = d.attributes.get('DW_AT_decl_file')
                types.append([cuname, d.tag.replace('DW_TAG_',''), name_of(d),
                              d.attributes['DW_AT_byte_size'].value if 'DW_AT_byte_size' in d.attributes else ''])
    os.makedirs(outdir, exist_ok=True)
    with open(os.path.join(outdir,'functions.csv'),'w',newline='',encoding='utf-8') as f:
        w = csv.writer(f); w.writerow(['module','function','mangled','address','size','decl_line','params','locals'])
        w.writerows(sorted(funcs, key=lambda r:(r[0], int(r[3],16))))
    seen=set(); uniq=[]
    for t in types:
        if t[2] in seen or t[2].startswith('_'): continue
        seen.add(t[2]); uniq.append(t)
    with open(os.path.join(outdir,'types.csv'),'w',newline='',encoding='utf-8') as f:
        w = csv.writer(f); w.writerow(['first_seen_module','kind','name','byte_size'])
        w.writerows(sorted(uniq, key=lambda r:(r[1], r[2])))
    with open(os.path.join(outdir,'modules.csv'),'w',newline='',encoding='utf-8') as f:
        w = csv.writer(f); w.writerow(['module','functions','code_bytes'])
        for k,v in sorted(mods.items(), key=lambda kv:-kv[1]['bytes']): w.writerow([k,v['funcs'],v['bytes']])
    merge_tracking(os.path.join(outdir,'tracking.csv'), funcs)
    print(f"funcs={len(funcs)} types={len(uniq)} modules={len(mods)} bytes={sum(m['bytes'] for m in mods.values())}")

TRACK_COLS = ['address','module','original','size','mapping','go_package','go_symbol','status','notes']

def merge_tracking(path, funcs):
    """tracking.csv guarda o trabalho manual (destino Go, status). Nunca sobrescreve
    colunas preenchidas: so adiciona enderecos novos e atualiza module/original/size."""
    rows = collections.OrderedDict()
    if os.path.exists(path):
        with open(path, newline='', encoding='utf-8') as f:
            for r in csv.DictReader(f): rows[r['address']] = r
    for m, nm, mangled, addr, size, *_ in funcs:
        r = rows.get(addr)
        if r is None:
            r = {c: '' for c in TRACK_COLS}; r['status'] = 'todo'
            # C1/C2 (ctor/dtor completos e base) e static init: candidatos obvios
            if mangled.startswith(('_Z41__static_initialization','_GLOBAL__')) or nm.startswith('__tcf'):
                r['mapping'] = 'drop'; r['notes'] = 'gerado pelo compilador'
            rows[addr] = r
        r.update(address=addr, module=m, original=nm, size=str(size))
    with open(path, 'w', newline='', encoding='utf-8') as f:
        w = csv.DictWriter(f, fieldnames=TRACK_COLS); w.writeheader()
        for r in sorted(rows.values(), key=lambda r:(r['module'], int(r['address'],16))): w.writerow(r)

if __name__ == '__main__':
    main(sys.argv[1], sys.argv[2])
