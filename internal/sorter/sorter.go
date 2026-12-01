package sorter

import (
	"AndroidSafeLocal/internal/device"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

// DocumentExtensions is the set of file extensions considered documents.
var DocumentExtensions = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
	".ppt": true, ".pptx": true, ".txt": true, ".rtf": true, ".odt": true,
	".ods": true, ".odp": true, ".csv": true, ".md": true,
}

// Sorter determines the relative destination path for a backed-up file.
type Sorter struct{}

var (
	// YYYYMMDD
	regexYMDCompact = regexp.MustCompile(`(19\d{2}|20\d{2})(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])`)
	// YYYY-MM-DD or YYYY_MM_DD
	regexYMDSeperated = regexp.MustCompile(`(19\d{2}|20\d{2})[-_](0[1-9]|1[0-2])[-_](0[1-9]|[12]\d|3[01])`)
)

// NewSorter creates a new Sorter.
func NewSorter() *Sorter {
	return &Sorter{}
}

// exifExtensions is the set of image formats that commonly embed EXIF metadata.
var exifExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".heic": true, ".heif": true,
	".tiff": true, ".tif": true,
}

// SanitizeFileName replaces characters invalid on Windows/FAT filesystems with '_'.
func SanitizeFileName(name string) string {
	replacer := strings.NewReplacer(
		"<", "_",
		">", "_",
		":", "_",
		`"`, "_",
		"|", "_",
		"?", "_",
		"*", "_",
	)
	cleaned := strings.TrimSpace(replacer.Replace(name))
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "file"
	}
	return cleaned
}

// GetDestinationWithEXIF returns the relative destination path using EXIF
// DateTimeOriginal when available, falling back to GetDestination otherwise.
// localPath is the already-downloaded copy of the file on the local disk.
func (s *Sorter) GetDestinationWithEXIF(file device.File, localPath string) string {
	ext := strings.ToLower(path.Ext(filepath.ToSlash(file.Path)))
	if exifExtensions[ext] {
		if year, month, ok := exifDate(localPath); ok {
			baseName := SanitizeFileName(path.Base(filepath.ToSlash(file.Path)))
			return filepath.Join(year, month, baseName)
		}
	}
	return s.GetDestination(file)
}

// exifDate reads the EXIF DateTimeOriginal from a local image file.
func exifDate(localPath string) (year, month string, ok bool) {
	f, err := os.Open(localPath)
	if err != nil {
		return "", "", false
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return "", "", false
	}
	dt, err := x.DateTime()
	if err != nil {
		return "", "", false
	}
	return fmt.Sprintf("%d", dt.Year()), fmt.Sprintf("%02d", int(dt.Month())), true
}

// IsDocument returns true if filePath has a document extension.
func IsDocument(filePath string) bool {
	ext := strings.ToLower(path.Ext(filepath.ToSlash(filePath)))
	return DocumentExtensions[ext]
}

// GetDocumentDestination returns the backup destination for a document file.
// Structure: Documents/<path-relative-to-sourceRoot>
func (s *Sorter) GetDocumentDestination(file device.File, sourceRoot string) string {
	posixPath := filepath.ToSlash(file.Path)
	src := strings.TrimSuffix(filepath.ToSlash(sourceRoot), "/")
	if src != "" && strings.HasPrefix(posixPath, src+"/") {
		rel := posixPath[len(src)+1:]
		parts := strings.Split(rel, "/")
		for i, p := range parts {
			parts[i] = SanitizeFileName(p)
		}
		return filepath.Join(append([]string{"Documents"}, parts...)...)
	}
	return filepath.Join("Documents", SanitizeFileName(path.Base(posixPath)))
}

// GetDestination returns the relative destination path (Year/Month/Filename).
func (s *Sorter) GetDestination(file device.File) string {
	fileName := SanitizeFileName(path.Base(filepath.ToSlash(file.Path)))
	year, month := s.extractDate(fileName)

	if year == "" {
		t, err := time.Parse("2006-01-02 15:04", strings.TrimSpace(file.Timestamp))
		if err != nil {
			t, err = time.Parse("2006-01-02", strings.TrimSpace(file.Timestamp))
		}
		if err == nil {
			year = fmt.Sprintf("%d", t.Year())
			month = fmt.Sprintf("%02d", int(t.Month()))
		} else {
			year = "Unknown_Date"
			month = "Misc"
		}
	}

	return filepath.Join(year, month, fileName)
}

func (s *Sorter) extractDate(filename string) (string, string) {
	if matches := regexYMDSeperated.FindStringSubmatch(filename); len(matches) > 3 {
		return matches[1], matches[2]
	}
	if matches := regexYMDCompact.FindStringSubmatch(filename); len(matches) > 3 {
		return matches[1], matches[2]
	}
	return "", ""
}

// ResolveUniquePath ensures destPath does not collide with any already-taken
// path or existing file on disk by appending _1, _2, etc. before the extension.
func ResolveUniquePath(destPath string, isTaken func(string) bool) string {
	taken := func(candidate string) bool {
		if isTaken != nil && isTaken(candidate) {
			return true
		}
		_, err := os.Stat(candidate)
		return err == nil
	}

	if !taken(destPath) {
		return destPath
	}

	dir := filepath.Dir(destPath)
	base := filepath.Base(destPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, i, ext))
		if !taken(candidate) {
			return candidate
		}
	}
}
