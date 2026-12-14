# Fix 002: save interrompido corta o arquivo e o servidor não sobe

- **Status da spec:** implementado
- **Data:** 2026-12-13
- **Tipo:** `CUSTOM` (o binário original trunca o destino e grava por cima)
- **Repositório da correção:** `brunoofgod/go-tibia772`, depois merge no `brunoofgod/go-tibia`
- **Destinos:** `internal/platform/fsutil`, `internal/kernel/script`, `internal/kernel/stream`

## 1. Sintoma

O processo morreu no meio do `SaveMap` do desligamento. O `1020-1029-08.sec` ficou com 16384 bytes e, em toda subida seguinte:

```
# Fehler: error in script-file "1020-1029-08.sec", line 808: special-char expected
panic: Cannot load sector
```

## 2. Correção

Toda gravação pelo `fsutil` (`ScriptEnv` e `BinaryFS`) vai para `<arquivo>.tmp` e só toma o lugar do destino, por `rename`, num `Close` sem erro. `Fail` e `Destroy` dos escritores descartam o temporário. O formato e os logs não mudam.

## 3. Limites

- Um save interrompido ainda deixa setores novos e antigos misturados; só não deixa arquivo cortado.
- Não há `fsync` (milhares de setores dentro do prazo de parada do Docker): a garantia vale para a morte do processo, não para queda de energia.
- Um `.tmp` pode sobrar da queda; é ignorado na leitura e reaproveitado na próxima gravação.
- Um arquivo que já está cortado não é recuperado.

## 4. Testes

`TestAtomicWrite` (`internal/platform/fsutil/files_test.go`).
