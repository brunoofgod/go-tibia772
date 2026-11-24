// Package config: parser do arquivo de configuração no formato .tibia (MAPPATH, Beat, QueryManager, World...). Só pode ser importado por camadas infrastructure e por cmd/.
//
// Área sem camada: não é checada pelo go-cleanarch; regras extras no tools/archlint.
//
// Origem no binário original: config.c.
// O mapeamento função a função está em specs/inventory/tracking.csv.
package config
