// Package sectorfile: formato dos setores do mapa (MAPPATH/xxxx-yyyy-zz.sec),
// a carga e a gravação do mapa inteiro.
//
// Um arquivo de setor é um script com um campo por linha:
//
//	12-5: Refresh, NoLogout, ProtectionZone, Content={101, 2000 Amount=3, 1987 Content={3031 Amount=100}}
//
// O campo vem como sequência de bytes x-y (0..31 dentro do setor). As
// flags e o conteúdo são opcionais; os objetos são tipos seguidos dos
// atributos de instância com os nomes de item.InstanceAttribute.Name.
//
// Módulo game, camada interfaces (3: tradução de formatos; nunca importa infrastructure).
//
// Origem no binário original: map.c (LoadObjects, LoadSector, LoadMap,
// SaveObjects, SaveSector, SaveMap, ExitMap). O mapeamento função a função
// está em specs/inventory/tracking.csv.
package sectorfile
