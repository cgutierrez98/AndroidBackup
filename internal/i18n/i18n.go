package i18n

import "sync"

// Language represents a supported UI language.
type Language string

const (
	English Language = "en"
	Spanish Language = "es"
)

// Strings holds all translatable UI strings.
type Strings struct {
	// App
	AppTitle string

	// Device Status
	DeviceStatus       string
	AndroidDevice      string
	CheckingConn       string
	Connected          string
	NoDevice           string
	ADBNotFound        string
	ADBNotInitialized  string
	ADBError           string
	WaitingDevice      string
	DeviceConnected    string
	DeviceUnauthorized string
	DeviceOffline      string

	// Configuration
	Configuration string
	SourcePath    string
	SourceHint    string
	DestPath      string
	BrowseFolder  string
	QuickSelect   string
	FileTypes     string
	IncludeDocs   string
	KillADBOnExit string
	Language      string

	// Actions
	Actions         string
	ScanFiles       string
	StartBackup     string
	GenerateGallery string
	Restore         string

	// Log & Progress
	ActivityLog       string
	Scanning          string
	FoundFiles        string
	ScanFailed        string
	StartingBackup    string
	BackupCancelled   string
	LoadingIndex      string
	RegistryWarning   string
	Finished          string
	ManifestSaved     string
	ManifestSaveFail  string
	GeneratingGallery string
	GalleryCreated    string
	GalleryCancelled  string
	GalleryError      string
	GalleryIncomplete string
	NoMediaFiles      string

	// Restore
	ConfirmRestore      string
	RestoreNow          string
	Cancel              string
	NoManifestMsg       string
	ManifestFoundMsg    string
	RestoreToOriginal   string
	RestoreCancelled    string
	RestoringTo         string
	RestoringToOriginal string
	RestoreComplete     string
	RestoreFailed       string
	Progress            string

	// File status
	Fail string
	Skip string
	OK   string

	// Validation & Disk Warning
	InfoTitle    string
	ScanFirst    string
	LowDiskTitle string
	LowDiskMsg   string

	// Resume backup
	ResumeTitle string
	ResumeMsg   string
	ResumeYes   string
	ResumeNo    string
	Resuming    string

	// Tabs
	TabBackup   string
	TabGallery  string
	TabRestore  string
	TabSettings string

	// Enhanced UI controls
	AdvancedOptions     string
	AddFolder           string
	BrowseDevice        string
	SelectDeviceFolders string
	NoDeviceFolders     string
	Apply               string
	ClearLog            string
	LogFilterAll        string
	LogFilterErrors     string
	DryRunSearch        string
	ColFile             string
	ColSize             string
	ColPath             string
	ManifestReady       string
	ManifestMissing     string
	DeviceAndroid       string
	DeviceBattery       string
	DeviceStorage       string
	CurrentFilePrefix   string

	// Status bar
	StatusReady   string
	StatusWorkers string
	StatusSpeed   string
	StatusFreeGB  string
	StatusFreeErr string

	// Pre-backup stats
	StatsNew     string
	StatsSkipped string
	StatsMB      string

	// Workers slider
	WorkersLabel string

	// Notification
	NotifyTitle   string
	NotifyBackup  string
	NotifyGallery string

	// Profiles
	ProfileLabel string
	ProfileSave  string
	ProfileSaved string
	ProfileLoad  string
	ProfileNew   string

	// Gallery open in browser
	OpenInBrowser string

	// Exclusions
	ExcludeLabel       string
	ExcludePresets     string
	ExcludeCustom      string
	ExcludePlaceholder string
	PresetWhatsApp     string
	PresetThumbnails   string
	PresetTempFiles    string
	PresetAndroidData  string
	PresetScreenshots  string
	PresetVoice        string
	PresetTrash        string

	// Dry-run preview
	DryRun       string
	DryRunTitle  string
	DryRunHeader string
	DryRunEmpty  string
	MoreItems    string

	// ETA
	StatusETA     string
	StatusETACalc string

	// Verification
	VerifyFiles string
	VerifyOK    string
	VerifyFail  string

	// Post-op quick actions
	OpenFolder  string
	OpenGallery string

	// Profile export/import
	ProfileExport     string
	ProfileImport     string
	ProfileExportDone string
	ProfileImportDone string
	ProfileImportErr  string

	// Profile delete
	ProfileDelete        string
	ProfileDeleted       string
	ProfileConfirmDelete string

	// Status bar file progress
	StatusFiles string

	// Device selector
	DeviceSelectLabel string

	// Export log
	ExportLog     string
	LogSaved      string
	LogSaveFailed string

	// Date filter
	DateFilterLabel string
	DateFilterHint  string
	DateFilterErr   string
}

var (
	langMu      sync.RWMutex
	currentLang Language = English
)

var translations = map[Language]Strings{
	English: {
		AppTitle:           "AndroidSafeLocal",
		DeviceStatus:       "Device Status",
		AndroidDevice:      "Android Device",
		CheckingConn:       "Checking connection...",
		Connected:          "Connected",
		NoDevice:           "No Device Connected.\nCheck USB Cable.",
		ADBNotFound:        "Error: ADB not found",
		ADBNotInitialized:  "ADB not initialized",
		ADBError:           "ADB Error",
		WaitingDevice:      "Waiting for device...",
		DeviceConnected:    "Device connected",
		DeviceUnauthorized: "Device unauthorized.\nAccept USB debugging prompt on phone.",
		DeviceOffline:      "Device offline.\nReconnect USB cable.",

		Configuration: "Configuration",
		SourcePath:    "Source Path(s) (Mobile)",
		SourceHint:    "/sdcard/DCIM (separate multiple paths with commas)",
		DestPath:      "Destination Path (PC)",
		BrowseFolder:  "Browse…",
		QuickSelect:   "Quick Select...",
		FileTypes:     "Options",
		IncludeDocs:   "Include Documents (PDF, Word, Excel)",
		KillADBOnExit: "Stop ADB server on exit",
		Language:      "Language",

		Actions:         "Actions",
		ScanFiles:       "Scan Files",
		StartBackup:     "Start Backup",
		GenerateGallery: "Generate Gallery",
		Restore:         "Restore",

		ActivityLog:       "Activity Log",
		Scanning:          "Scanning",
		FoundFiles:        "Found %d files.",
		ScanFailed:        "Scan failed",
		StartingBackup:    "Starting backup...",
		BackupCancelled:   "Backup cancelled. Resume state preserved.",
		LoadingIndex:      "Loading local index...",
		RegistryWarning:   "Registry warning",
		Finished:          "Finished. Processed: %d. Failures: %d",
		ManifestSaved:     "Manifest saved.",
		ManifestSaveFail:  "Warning: Failed to save manifest",
		GeneratingGallery: "Generating Gallery...",
		GalleryCreated:    "Gallery Created! (%d items)",
		GalleryCancelled:  "Gallery generation cancelled.",
		GalleryError:      "Gallery Error",
		GalleryIncomplete: "Gallery incomplete (%d items). Error: %s",
		NoMediaFiles:      "No media files found.",

		ConfirmRestore:      "Confirm Restore",
		RestoreNow:          "Restore Now",
		Cancel:              "Cancel",
		NoManifestMsg:       "No manifest found.\nRestore entire folder to:\n%s\n\nExisting files may be overwritten.",
		ManifestFoundMsg:    "Manifest found with %d files.\nRestore each file to its ORIGINAL location on the device?\n\nExisting files with same name will be overwritten.",
		RestoreToOriginal:   "Restore to Original",
		RestoreCancelled:    "Restore cancelled.",
		RestoringTo:         "Restoring folder to",
		RestoringToOriginal: "Restoring to original locations...",
		RestoreComplete:     "Restore Complete. Success: %d, Failures: %d",
		RestoreFailed:       "Restore failed",
		Progress:            "Progress: %d/%d files restored...",

		Fail: "FAIL",
		Skip: "SKIP",
		OK:   "OK",

		InfoTitle:    "Info",
		ScanFirst:    "Please scan for files first.",
		LowDiskTitle: "Low Disk Space",
		LowDiskMsg:   "Pending backup (~%.2f GB) may exceed available free space (%.2f GB).\nContinue anyway?",

		ResumeTitle: "Resume Backup",
		ResumeMsg:   "A previous backup was interrupted.\nResume from where it stopped?",
		ResumeYes:   "Resume",
		ResumeNo:    "Start Fresh",
		Resuming:    "Resuming previous backup...",

		TabBackup:   "Backup",
		TabGallery:  "Gallery",
		TabRestore:  "Restore",
		TabSettings: "Settings",

		AdvancedOptions:     "Advanced Options",
		AddFolder:           "Add",
		BrowseDevice:        "Device Folders…",
		SelectDeviceFolders: "Select folders on device",
		NoDeviceFolders:     "No subfolders found on device.",
		Apply:               "Apply",
		ClearLog:            "Clear",
		LogFilterAll:        "All",
		LogFilterErrors:     "Errors & Warnings",
		DryRunSearch:        "Filter files…",
		ColFile:             "File",
		ColSize:             "Size",
		ColPath:             "Path",
		ManifestReady:       "Manifest detected: %d files (%.1f MB) ready to restore to original paths.",
		ManifestMissing:     "No manifest.json found in this folder. Restore will copy everything to /sdcard/Restored.",
		DeviceAndroid:       "Android %s",
		DeviceBattery:       "Battery: %d%%",
		DeviceStorage:       "Storage: %s",
		CurrentFilePrefix:   "Current: %s",

		StatusReady:   "Ready",
		StatusWorkers: "Workers: %d",
		StatusSpeed:   "%.1f MB/s",
		StatusFreeGB:  "Free: %.1f GB",
		StatusFreeErr: "Free: —",

		StatsNew:     "New: %d",
		StatsSkipped: "Already backed up: %d",
		StatsMB:      "Pending: %.1f MB",

		WorkersLabel: "Concurrent Workers",

		NotifyTitle:   "AndroidSafeLocal",
		NotifyBackup:  "Backup complete. %d files transferred.",
		NotifyGallery: "Gallery generated. %d items.",

		ProfileLabel: "Profile",
		ProfileSave:  "Save Profile",
		ProfileSaved: "Profile saved.",
		ProfileLoad:  "Load Profile",
		ProfileNew:   "New Profile...",

		OpenInBrowser: "Open in browser when done",

		ExcludeLabel:       "Exclusions",
		ExcludePresets:     "Common presets",
		ExcludeCustom:      "Custom patterns (substring or *.glob):",
		ExcludePlaceholder: "*.tmp, /vacation/",
		PresetWhatsApp:     "WhatsApp Status (.statuses)",
		PresetThumbnails:   "Thumbnails (.thumbnails)",
		PresetTempFiles:    "Temp files (.tmp / .temp)",
		PresetAndroidData:  "Android app cache (/Android/data/)",
		PresetScreenshots:  "Screenshots (/screenshots/)",
		PresetVoice:        "Voice messages (/voice/)",
		PresetTrash:        "Trash (.trash)",

		DryRun:       "Preview",
		DryRunTitle:  "Backup Preview",
		DryRunHeader: "To transfer: %d files (%.1f MB)  ·  Already backed up: %d",
		DryRunEmpty:  "Nothing new to back up.",
		MoreItems:    "... +%d more",

		StatusETA:     "ETA %s",
		StatusETACalc: "ETA …",

		VerifyFiles: "Verify checksums against device (slower)",
		VerifyOK:    "✓ verified: %s",
		VerifyFail:  "⚠ verify FAILED: %s",

		OpenFolder:  "Open Folder",
		OpenGallery: "Open Gallery",

		ProfileExport:     "Export…",
		ProfileImport:     "Import…",
		ProfileExportDone: "Profiles exported: %s",
		ProfileImportDone: "%d profile(s) imported.",
		ProfileImportErr:  "Import error: %s",

		ProfileDelete:        "Delete Profile",
		ProfileDeleted:       "Profile '%s' deleted.",
		ProfileConfirmDelete: "Delete profile '%s'? This cannot be undone.",

		StatusFiles: "%d / %d files",

		DeviceSelectLabel: "Select device",

		ExportLog:     "Save Log",
		LogSaved:      "Log saved to %s",
		LogSaveFailed: "Failed to save log: %s",

		DateFilterLabel: "Only files since",
		DateFilterHint:  "YYYY-MM-DD (leave empty for all)",
		DateFilterErr:   "Invalid date format (use YYYY-MM-DD)",
	},
	Spanish: {
		AppTitle:           "AndroidSafeLocal",
		DeviceStatus:       "Estado del Dispositivo",
		AndroidDevice:      "Dispositivo Android",
		CheckingConn:       "Comprobando conexión...",
		Connected:          "Conectado",
		NoDevice:           "Sin Dispositivo.\nRevisa el cable USB.",
		ADBNotFound:        "Error: ADB no encontrado",
		ADBNotInitialized:  "ADB no inicializado",
		ADBError:           "Error ADB",
		WaitingDevice:      "Esperando dispositivo...",
		DeviceConnected:    "Dispositivo conectado",
		DeviceUnauthorized: "Dispositivo no autorizado.\nAcepta la depuración USB en el móvil.",
		DeviceOffline:      "Dispositivo sin conexión (offline).\nReconecta el cable USB.",

		Configuration: "Configuración",
		SourcePath:    "Ruta(s) Origen (Móvil)",
		SourceHint:    "/sdcard/DCIM (separa varias rutas con comas)",
		DestPath:      "Ruta Destino (PC)",
		BrowseFolder:  "Examinar…",
		QuickSelect:   "Selección Rápida...",
		FileTypes:     "Opciones",
		IncludeDocs:   "Incluir Documentos (PDF, Word, Excel)",
		KillADBOnExit: "Detener servidor ADB al salir",
		Language:      "Idioma",

		Actions:         "Acciones",
		ScanFiles:       "Escanear",
		StartBackup:     "Iniciar Backup",
		GenerateGallery: "Generar Galería",
		Restore:         "Restaurar",

		ActivityLog:       "Registro de Actividad",
		Scanning:          "Escaneando",
		FoundFiles:        "Encontrados %d archivos.",
		ScanFailed:        "Escaneo fallido",
		StartingBackup:    "Iniciando backup...",
		BackupCancelled:   "Backup cancelado. Estado guardado para reanudar.",
		LoadingIndex:      "Cargando índice local...",
		RegistryWarning:   "Aviso del registro",
		Finished:          "Finalizado. Procesados: %d. Fallos: %d",
		ManifestSaved:     "Manifiesto guardado.",
		ManifestSaveFail:  "Aviso: Error al guardar manifiesto",
		GeneratingGallery: "Generando Galería...",
		GalleryCreated:    "¡Galería Creada! (%d elementos)",
		GalleryCancelled:  "Generación de galería cancelada.",
		GalleryError:      "Error de Galería",
		GalleryIncomplete: "Galería incompleta (%d elementos). Error: %s",
		NoMediaFiles:      "No se encontraron archivos multimedia.",

		ConfirmRestore:      "Confirmar Restauración",
		RestoreNow:          "Restaurar Ahora",
		Cancel:              "Cancelar",
		NoManifestMsg:       "No se encontró manifiesto.\nRestaurar carpeta completa a:\n%s\n\nLos archivos existentes pueden sobrescribirse.",
		ManifestFoundMsg:    "Manifiesto encontrado con %d archivos.\n¿Restaurar cada archivo a su ubicación ORIGINAL en el dispositivo?\n\nLos archivos existentes se sobrescribirán.",
		RestoreToOriginal:   "Restaurar a Original",
		RestoreCancelled:    "Restauración cancelada.",
		RestoringTo:         "Restaurando carpeta a",
		RestoringToOriginal: "Restaurando a ubicaciones originales...",
		RestoreComplete:     "Restauración Completa. Éxito: %d, Fallos: %d",
		RestoreFailed:       "Restauración fallida",
		Progress:            "Progreso: %d/%d archivos restaurados...",

		Fail: "FALLO",
		Skip: "OMITIDO",
		OK:   "OK",

		InfoTitle:    "Info",
		ScanFirst:    "Por favor, escanea los archivos primero.",
		LowDiskTitle: "Poco Espacio en Disco",
		LowDiskMsg:   "El backup pendiente (~%.2f GB) puede superar el espacio libre (%.2f GB).\n¿Continuar de todos modos?",

		ResumeTitle: "Reanudar Backup",
		ResumeMsg:   "El backup anterior fue interrumpido.\n¿Reanudar desde donde se detuvo?",
		ResumeYes:   "Reanudar",
		ResumeNo:    "Empezar de Nuevo",
		Resuming:    "Reanudando backup anterior...",

		TabBackup:   "Backup",
		TabGallery:  "Galería",
		TabRestore:  "Restaurar",
		TabSettings: "Ajustes",

		AdvancedOptions:     "Opciones Avanzadas",
		AddFolder:           "Añadir",
		BrowseDevice:        "Carpetas del móvil…",
		SelectDeviceFolders: "Seleccionar carpetas del móvil",
		NoDeviceFolders:     "No se encontraron subcarpetas en el dispositivo.",
		Apply:               "Aplicar",
		ClearLog:            "Limpiar",
		LogFilterAll:        "Todos",
		LogFilterErrors:     "Errores y avisos",
		DryRunSearch:        "Filtrar archivos…",
		ColFile:             "Archivo",
		ColSize:             "Tamaño",
		ColPath:             "Ruta",
		ManifestReady:       "Manifiesto detectado: %d archivos (%.1f MB) listos para restaurar a su ruta original.",
		ManifestMissing:     "No se encontró manifest.json en esta carpeta. Se restaurará todo en /sdcard/Restored.",
		DeviceAndroid:       "Android %s",
		DeviceBattery:       "Batería: %d%%",
		DeviceStorage:       "Almacenamiento: %s",
		CurrentFilePrefix:   "Actual: %s",

		StatusReady:   "Listo",
		StatusWorkers: "Workers: %d",
		StatusSpeed:   "%.1f MB/s",
		StatusFreeGB:  "Libre: %.1f GB",
		StatusFreeErr: "Libre: —",

		StatsNew:     "Nuevos: %d",
		StatsSkipped: "Ya respaldados: %d",
		StatsMB:      "Pendiente: %.1f MB",

		WorkersLabel: "Workers concurrentes",

		NotifyTitle:   "AndroidSafeLocal",
		NotifyBackup:  "Backup completado. %d archivos transferidos.",
		NotifyGallery: "Galería generada. %d elementos.",

		ProfileLabel: "Perfil",
		ProfileSave:  "Guardar Perfil",
		ProfileSaved: "Perfil guardado.",
		ProfileLoad:  "Cargar Perfil",
		ProfileNew:   "Nuevo perfil...",

		OpenInBrowser: "Abrir en navegador al terminar",

		ExcludeLabel:       "Exclusiones",
		ExcludePresets:     "Presets comunes",
		ExcludeCustom:      "Patrones personalizados (subcadena o *.glob):",
		ExcludePlaceholder: "*.tmp, /vacaciones/",
		PresetWhatsApp:     "Estados de WhatsApp (.statuses)",
		PresetThumbnails:   "Miniaturas (.thumbnails)",
		PresetTempFiles:    "Archivos temporales (.tmp / .temp)",
		PresetAndroidData:  "Caché de apps (/Android/data/)",
		PresetScreenshots:  "Capturas de pantalla (/screenshots/)",
		PresetVoice:        "Notas de voz (/voice/)",
		PresetTrash:        "Papelera (.trash)",

		DryRun:       "Vista Previa",
		DryRunTitle:  "Vista Previa del Backup",
		DryRunHeader: "A transferir: %d archivos (%.1f MB)  ·  Ya respaldados: %d",
		DryRunEmpty:  "Nada nuevo para respaldar.",
		MoreItems:    "... +%d más",

		StatusETA:     "ETA %s",
		StatusETACalc: "ETA …",

		VerifyFiles: "Verificar checksums con el móvil (más lento)",
		VerifyOK:    "✓ verificado: %s",
		VerifyFail:  "⚠ verificación FALLIDA: %s",

		OpenFolder:  "Abrir Carpeta",
		OpenGallery: "Abrir Galería",

		ProfileExport:     "Exportar…",
		ProfileImport:     "Importar…",
		ProfileExportDone: "Perfiles exportados: %s",
		ProfileImportDone: "%d perfil(es) importado(s).",
		ProfileImportErr:  "Error al importar: %s",

		ProfileDelete:        "Eliminar Perfil",
		ProfileDeleted:       "Perfil '%s' eliminado.",
		ProfileConfirmDelete: "¿Eliminar perfil '%s'? Esta acción no se puede deshacer.",

		StatusFiles: "%d / %d archivos",

		DeviceSelectLabel: "Seleccionar dispositivo",

		ExportLog:     "Guardar Log",
		LogSaved:      "Log guardado en %s",
		LogSaveFailed: "Error al guardar log: %s",

		DateFilterLabel: "Solo archivos desde",
		DateFilterHint:  "YYYY-MM-DD (vacío = todos)",
		DateFilterErr:   "Formato de fecha inválido (usa YYYY-MM-DD)",
	},
}

// PresetLabel returns the localized label for a given preset ID.
func PresetLabel(s Strings, id string) string {
	switch id {
	case "whatsapp_status":
		return s.PresetWhatsApp
	case "thumbnails":
		return s.PresetThumbnails
	case "temp_files":
		return s.PresetTempFiles
	case "android_data":
		return s.PresetAndroidData
	case "screenshots":
		return s.PresetScreenshots
	case "voice":
		return s.PresetVoice
	case "trash":
		return s.PresetTrash
	default:
		return id
	}
}

// SetLanguage changes the active UI language safely.
func SetLanguage(lang Language) {
	langMu.Lock()
	currentLang = lang
	langMu.Unlock()
}

// GetLanguage returns the active UI language safely.
func GetLanguage() Language {
	langMu.RLock()
	l := currentLang
	langMu.RUnlock()
	return l
}

// T returns the translation bundle for the active language.
func T() Strings {
	langMu.RLock()
	l := currentLang
	langMu.RUnlock()
	if s, ok := translations[l]; ok {
		return s
	}
	return translations[English]
}

// LanguageNames returns display names for supported languages.
func LanguageNames() map[Language]string {
	return map[Language]string{
		English: "English",
		Spanish: "Español",
	}
}
