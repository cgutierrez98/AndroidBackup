# AndroidSafeLocal

Aplicación de escritorio en **Go** y **Fyne v2** para realizar copias de seguridad locales, incrementales y verificables de dispositivos Android por USB mediante **ADB** (*Android Debug Bridge*), sin depender de servicios en la nube.

---

## Características principales

- **Detección multidispositivo por ADB**: lista dispositivos conectados indicando su estado (`device`, `unauthorized`, `offline`) y permite seleccionar el dispositivo activo desde la barra lateral.
- **Escaneo de múltiples rutas origen**: admite una o varias carpetas del dispositivo separadas por comas (por ejemplo, `/sdcard/DCIM, /sdcard/Pictures`) con selección rápida de rutas habituales.
- **Organización inteligente y prevención de colisiones**:
  - Clasifica fotos y vídeos en carpetas `Año/Mes` usando la fecha EXIF (`DateTimeOriginal`), patrones de fecha en el nombre del archivo o la fecha de modificación del dispositivo.
  - Organiza documentos (`.pdf`, `.doc`, `.docx`, `.xls`, `.xlsx`, `.ppt`, `.pptx`, `.txt`, `.md`, etc.) en `Documents/<ruta-relativa>`.
  - Sanitiza caracteres inválidos en sistemas Windows y resuelve colisiones de nombres (`_1`, `_2`, ...) entre distintas carpetas.
- **Deduplicación en dos niveles**:
  - Registro por `nombre|tamaño` sobre archivos ya existentes en destino.
  - Detección de duplicados de contenido mediante **xxHash64**.
- **Verificación de integridad y reintentos**: valida el tamaño transferido con reintentos automáticos y backoff; opcionalmente verifica checksums (`sha256sum` / `md5sum`) directamente contra el dispositivo.
- **Filtros avanzados**: presets de exclusión en un clic (estados de WhatsApp, `.thumbnails`, `.tmp`/`.temp`, `/Android/data/`, capturas, notas de voz, `.trash`), patrones personalizados (`*glob*` o subcadena) y filtro por fecha mínima (`YYYY-MM-DD`).
- **Vista previa (*Dry-Run*) y comprobación de espacio**: calcula archivos nuevos, omitidos, tamaño pendiente y advierte si supera el espacio libre en disco antes de iniciar.
- **Cancelación segura y reanudación**: permite cancelar Escaneo, Backup, Galería o Restauración en cualquier momento; un backup interrumpido conserva `backup-state.json` para reanudarlo posteriormente.
- **Manifiesto atómico y restauración inteligente**:
  - Guarda `manifest.json` de forma incremental y atómica (sin sobrescribir copias previas).
  - Con manifiesto, precrea los directorios padre en Android y restaura cada archivo en paralelo a su ruta original; sin manifiesto, restaura la carpeta completa en `/sdcard/Restored`.
- **Generador de galería HTML**: genera `index.html` y miniaturas en `thumbnails/` en paralelo (con auto-orientación EXIF, soporte WebP/BMP y extracción de fotogramas de vídeo con `ffmpeg` si está instalado).
- **Perfiles e interfaz bilingüe**: guarda, elimina, exporta e importa perfiles de configuración en JSON; interfaz disponible en **Español** e **Inglés** con tema oscuro (*Midnight*).

---

## Requisitos

- **Go 1.25+** con **CGO habilitado** (`gcc` / MinGW-w64 en Windows; `libgl1-mesa-dev` y `xorg-dev` en Linux).
- **ADB** (*Android Debug Bridge*) disponible en el `PATH` del sistema.
- **Depuración USB** activada en el dispositivo Android.
- *(Opcional)* **ffmpeg** en el `PATH` para generar miniaturas de vídeo en la galería HTML.

---

## Compilación y ejecución

### Windows

```powershell
.\build.bat
```

O manualmente:

```powershell
set CGO_ENABLED=1
go build -ldflags "-H=windowsgui" -o AndroidSafeLocal.exe ./cmd/android-safe-local
```

### Linux / macOS

```bash
CGO_ENABLED=1 go build -o AndroidSafeLocal ./cmd/android-safe-local
./AndroidSafeLocal
```

---

## Flujo de uso habitual

1. **Conecta el móvil por USB** con la depuración USB activada y acepta el diálogo de autorización RSA en la pantalla del dispositivo.
2. **Configura origen y destino** en la pestaña **Backup** (puedes indicar varias rutas origen separadas por comas y elegir la carpeta de destino con **Examinar…**).
3. Pulsa **Escanear** para descubrir los archivos del dispositivo y ver las estadísticas pendientes.
4. *(Opcional)* Usa **Vista Previa** para revisar qué archivos se transferirán antes de copiar nada.
5. Pulsa **Iniciar Backup**. Al finalizar, se actualizará `manifest.json`.
6. *(Opcional)* En la pestaña **Galería**, pulsa **Generar Galería** para crear `index.html`.
7. Para recuperar archivos al dispositivo, utiliza la pestaña **Restaurar**.

---

## Arquitectura del proyecto

```text
AndroidSafeLocal/
├── .github/workflows/
│   └── ci.yml                   # Integración continua (vet, tests con -race y build)
├── build.bat                    # Script de compilación para Windows
├── go.mod / go.sum              # Dependencias del módulo Go
├── cmd/android-safe-local/
│   └── main.go                  # Punto de entrada mínimo de la aplicación
└── internal/
    ├── adb/                     # Cliente ADB thread-safe con context.Context
    ├── backup/                  # Motor (Engine), pools de workers, TransferAgent y estado
    ├── dedup/                   # Índice de deduplicación por nombre|tamaño y xxHash64
    ├── device/                  # Escáner recursivo de archivos vía ADB (Walker)
    ├── filter/                  # Extensiones, presets de exclusión y filtros por fecha
    ├── gallery/                 # Generador concurrente de galería HTML y miniaturas
    ├── i18n/                    # Traducciones en Español e Inglés
    ├── manifest/                # Gestión incremental y atómica de manifest.json
    ├── platform/                # Utilidades de sistema (espacio libre, ventanas, abrir rutas)
    ├── profiles/                # Persistencia, migración y exportación/importación de perfiles
    ├── sorter/                  # Organización Año/Mes (EXIF/nombre/fecha) y colisiones
    └── ui/                      # Interfaz gráfica Fyne v2 (pestañas, sidebar, LogView, tema)
```

---

## Pruebas y verificación

Ejecutar el análisis estático y la batería de pruebas con detector de condiciones de carrera (`-race`):

```powershell
go vet ./...
go test -v -race ./internal/platform/... ./internal/adb/... ./internal/device/... ./internal/filter/... ./internal/sorter/... ./internal/dedup/... ./internal/manifest/... ./internal/backup/... ./internal/gallery/... ./internal/profiles/... ./internal/i18n/...
```

---

## Documentación adicional

Para detalles técnicos sobre flujos internos y módulos, consulta [documentation.md](documentation.md).
