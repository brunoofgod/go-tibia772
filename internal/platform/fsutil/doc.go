// Package fsutil: funções de sistema de arquivos do original (existência de
// arquivo e percorrer um diretório por extensão) e as ligações do léxico,
// do escritor de scripts e dos arquivos binários com o sistema de arquivos
// real (ScriptEnv, BinaryFS).
//
// Área sem camada: não é checada pelo go-cleanarch; regras extras no tools/archlint.
//
// Origem no binário original: utils.c (FileExists, TreatAllFiles).
// O mapeamento função a função está em specs/inventory/tracking.csv.
package fsutil
