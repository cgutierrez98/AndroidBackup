# Documentación de AndroidSafeLocal

## 1. Arquitectura General

```mermaid
graph TD
    UI["Fyne UI (internal/ui)"] --> Engine["Backup Engine (internal/backup)"]
    UI --> Gallery["Gallery Generator (internal/gallery)"]
    UI --> Profiles["Profiles Store (internal/profiles)"]
    UI --> Platform["Platform Helpers (internal/platform)"]

    Engine --> Walker["Device Walker (internal/device)"]
    Engine --> Filter["Filter Rules (internal/filter)"]
    Engine --> Sorter["Path Sorter + EXIF (internal/sorter)"]
    Engine --> Dedup["Dedup Registry (internal/dedup)"]
    Engine --> Manifest["Atomic Manifest (internal/manifest)"]
    Engine --> Pools["Backup & Restore Pools"]

    Walker --> ADB["ADB Client (internal/adb)"]
    Pools --> ADB
    ADB -->|pull / push / shell| Device["Android Device"]
```

## 2. Módulos Internos

| Paquete | Responsabilidad |
|---------|-----------------|
| `cmd/android-safe-local` | Punto de entrada mínimo que invoca `ui.Run()`. |
| `internal/adb` | Cliente ADB thread-safe con `context.Context`, separación entre comandos de servidor (`devices`, `kill-server`) y comandos de dispositivo (`-s <serial>`), `ShellQuote`, `MkdirAllContext` y `RemoteHashContext`. |
| `internal/backup` | `Engine` (Scan, ComputeStats, DryRun, RunBackup, RunRestore), pools cancelables (`Pool`, `RestorePool`), `TransferAgent` con reintentos/backoff y verificación de tamaño/checksum, y `BackupState` atómico (`backup-state.json`). |
| `internal/dedup` | Registro en memoria de `Nombre|Tamaño` y hashes xxHash64, ignorando `thumbnails/`, `manifest.json`, `backup-state.json` e `index.html`. |
| `internal/device` | `Walker` recursivo mediante `ls -R -l` seguro para rutas con espacios, años previos al 2000 y filtrado de enlaces simbólicos. |
| `internal/filter` | Filtros por extensión multimedia/documento, presets de exclusión con IDs estables, patrones glob/subcadena, filtro de fecha `YYYY-MM-DD` (`IsAfterDate`) y múltiples rutas de origen (`SplitSources`). |
| `internal/gallery` | Pool fijo de workers, auto-orientación EXIF, soporte WebP/BMP, extracción de frames de vídeo con `ffmpeg` sin ventana CMD, URLs escapadas y ordenación descendente por fecha. |
| `internal/i18n` | Traducciones EN/ES protegidas con `sync.RWMutex` incluyendo presets, estados de dispositivo y avisos de espacio en disco. |
| `internal/manifest` | `manifest.json` incremental con `Upsert` (preserva copias anteriores) y guardado atómico (`.tmp` + `os.Rename`). |
| `internal/platform` | `HideWindow` (Windows), `DiskFreeGB` multiplataforma (`windows` / `unix`), y `OpenPath` sin invocación de shell `cmd /c`. |
| `internal/profiles` | Persistencia JSON en preferencias Fyne (`profiles.v2.json`), migración automática del formato legado y exportación/importación. |
| `internal/sorter` | Organización `Año/Mes` (EXIF → nombre → timestamp), documentos en `Documents/<rel>`, sanitización de nombres en Windows y resolución de colisiones (`ResolveUniquePath`). |
| `internal/ui` | Interfaz Fyne v2 con `MidnightTheme`, binding compartido de destino con selector de carpeta, pestaña Backup con scroll, `LogView` con ring buffer y `fyne.Do` para thread-safety. |

## 3. Flujos Clave

### Backup Incremental y Reanudable
1. **Scan**: Recorre todas las rutas origen separadas por comas con `Walker.WalkContext`.
2. **Pre-check**: `ComputeStats` estima archivos nuevos, omitidos y espacio necesario; si supera el disco libre, solicita confirmación.
3. **Transferencia**: Cada worker descarga con hasta 3 reintentos, valida tamaño y (si está activado) contrasta `sha256sum`/`md5sum` contra el móvil, calculando xxHash64 en paralelo.
4. **Post-proceso**: Reubica imágenes según EXIF `DateTimeOriginal`, resuelve colisiones, descarta duplicados por hash y actualiza `manifest.json` de forma incremental y atómica.
5. **Cancelación / Resume**: Al cancelar, los workers se detienen de inmediato y `backup-state.json` se conserva para reanudar más adelante.

### Restauración
- **Con `manifest.json`**: Pre-crea los directorios padre en Android (`mkdir -p` por lotes) y sube los archivos en paralelo mediante `RestorePool` con reintentos.
- **Sin `manifest.json`**: Sube la carpeta completa a `/sdcard/Restored`.
