package gallery

import (
	"AndroidSafeLocal/internal/platform"
	"context"
	"fmt"
	"html/template"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

const (
	galleryThumbSize   = 300
	galleryWorkerCount = 8
)

var (
	imageExtensions = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true,
		".gif": true, ".bmp": true, ".webp": true,
	}
	videoExtensions = map[string]bool{
		".mp4": true, ".mov": true, ".mkv": true,
		".webm": true, ".3gp": true, ".m4v": true,
	}
)

// Generator creates an HTML gallery with thumbnails for backed-up media.
type Generator struct{}

// MediaItem represents one image or video entry in the generated HTML gallery.
type MediaItem struct {
	OriginalRelPath string
	ThumbRelPath    string
	Name            string
	Date            string
	IsVideo         bool
}

// NewGenerator creates a new gallery Generator.
func NewGenerator() *Generator {
	return &Generator{}
}

// Generate scans rootPath and creates an index.html with thumbnails.
func (g *Generator) Generate(rootPath string, progressCallback func(current, total int)) (int, error) {
	return g.GenerateContext(context.Background(), rootPath, progressCallback)
}

type galleryJob struct {
	index   int
	srcPath string
}

// GenerateContext scans rootPath and creates index.html + thumbnails/, respecting ctx.
func (g *Generator) GenerateContext(ctx context.Context, rootPath string, progressCallback func(current, total int)) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var media []string
	err := filepath.Walk(rootPath, func(p string, info os.FileInfo, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if info.Name() == "thumbnails" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if imageExtensions[ext] || videoExtensions[ext] {
			media = append(media, p)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("failed to scan directory: %w", err)
	}

	total := len(media)
	if total == 0 {
		return 0, nil
	}

	thumbDir := filepath.Join(rootPath, "thumbnails")
	if err := os.MkdirAll(thumbDir, 0755); err != nil {
		return 0, fmt.Errorf("failed to create thumbnails dir: %w", err)
	}

	// Look up ffmpeg once for the entire run.
	ffmpegPath, _ := exec.LookPath("ffmpeg")

	items := make([]MediaItem, total)
	valid := make([]bool, total)
	jobs := make(chan galleryJob, total)
	var processed atomic.Int64
	var wg sync.WaitGroup

	workerCount := galleryWorkerCount
	if total < workerCount {
		workerCount = total
	}

	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					continue
				}
				srcPath := j.srcPath
				relPath, _ := filepath.Rel(rootPath, srcPath)
				name := filepath.Base(srcPath)
				ext := strings.ToLower(filepath.Ext(srcPath))
				isVideo := videoExtensions[ext]

				flatName := strings.ReplaceAll(relPath, string(os.PathSeparator), "_")
				flatName = strings.ReplaceAll(flatName, ":", "")
				if isVideo {
					flatName += ".jpg"
				} else if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
					// Ensure imaging.Save uses a supported thumbnail extension (e.g., for .webp).
					flatName += ".jpg"
				}
				thumbName := "thumb_" + flatName
				thumbPath := filepath.Join(thumbDir, thumbName)

				var itemDate string
				if info, statErr := os.Stat(srcPath); statErr == nil {
					itemDate = info.ModTime().Format("2006-01-02")
				}

				if _, statErr := os.Stat(thumbPath); os.IsNotExist(statErr) {
					if isVideo {
						if !extractVideoFrame(ctx, ffmpegPath, srcPath, thumbPath) {
							createPlaceholder(thumbPath)
						}
					} else {
						img, openErr := imaging.Open(srcPath, imaging.AutoOrientation(true))
						if openErr == nil {
							thumb := imaging.Fill(img, galleryThumbSize, galleryThumbSize, imaging.Center, imaging.Lanczos)
							if saveErr := imaging.Save(thumb, thumbPath); saveErr != nil {
								log.Printf("gallery: imaging.Save failed for %s: %v", thumbPath, saveErr)
								createPlaceholder(thumbPath)
							}
						} else {
							log.Printf("gallery: imaging.Open failed for %s: %v", srcPath, openErr)
							createPlaceholder(thumbPath)
						}
					}
				}

				items[j.index] = MediaItem{
					OriginalRelPath: encodeRelURL(relPath),
					ThumbRelPath:    encodeRelURL(filepath.Join("thumbnails", thumbName)),
					Name:            name,
					Date:            itemDate,
					IsVideo:         isVideo,
				}
				valid[j.index] = true

				cur := int(processed.Add(1))
				if progressCallback != nil {
					progressCallback(cur, total)
				}
			}
		}()
	}

	for i, p := range media {
		if ctx.Err() != nil {
			break
		}
		jobs <- galleryJob{index: i, srcPath: p}
	}
	close(jobs)
	wg.Wait()

	if ctx.Err() != nil {
		return int(processed.Load()), ctx.Err()
	}

	collected := make([]MediaItem, 0, total)
	for i, ok := range valid {
		if ok {
			collected = append(collected, items[i])
		}
	}
	sort.Slice(collected, func(i, j int) bool {
		if collected[i].Date != collected[j].Date {
			return collected[i].Date > collected[j].Date
		}
		return collected[i].Name < collected[j].Name
	})

	if err := generateHTML(rootPath, collected); err != nil {
		return len(collected), err
	}
	return len(collected), nil
}

// encodeRelURL converts a relative OS path into a forward-slash URL with each
// path segment escaped so characters like '#', '?', '%', and spaces work safely.
func encodeRelURL(relPath string) string {
	slashed := filepath.ToSlash(relPath)
	parts := strings.Split(slashed, "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	return strings.Join(parts, "/")
}

func extractVideoFrame(ctx context.Context, ffmpegPath, videoPath, thumbPath string) bool {
	if ffmpegPath == "" {
		return false
	}
	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-y",
		"-i", videoPath,
		"-ss", "00:00:01",
		"-vframes", "1",
		"-vf", fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
			galleryThumbSize, galleryThumbSize, galleryThumbSize, galleryThumbSize),
		thumbPath,
	)
	platform.HideWindow(cmd)
	if err := cmd.Run(); err != nil {
		log.Printf("gallery: ffmpeg frame extraction failed for %s: %v", videoPath, err)
		return false
	}
	return true
}

func createPlaceholder(p string) {
	rect := image.Rect(0, 0, galleryThumbSize, galleryThumbSize)
	img := image.NewRGBA(rect)
	draw.Draw(img, rect, &image.Uniform{C: color.RGBA{0x45, 0x47, 0x5A, 0xFF}}, image.Point{}, draw.Src)

	f, err := os.Create(p)
	if err != nil {
		log.Printf("gallery: createPlaceholder: failed to create %s: %v", p, err)
		return
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 80}); err != nil {
		log.Printf("gallery: jpeg.Encode failed for %s: %v", p, err)
	}
}

const htmlTemplate = `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>Android Backup Gallery</title>
    <style>
        body { font-family: sans-serif; background: #1e1e2e; color: #cdd6f4; margin: 0; padding: 20px; }
        .gallery { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 15px; }
        .item { background: #313244; padding: 10px; border-radius: 8px; text-align: center; }
        .item img { width: 100%; aspect-ratio: 1 / 1; object-fit: cover; border-radius: 4px; display: block; margin-bottom: 5px; }
        .item a { color: #89b4fa; text-decoration: none; font-size: 0.9em; word-break: break-all; }
        .date { display: block; color: #a6adc8; font-size: 0.75em; margin-top: 3px; }
        .video-badge { display: inline-block; margin-top: 4px; background: #fab387; color: #1e1e2e; padding: 2px 6px; border-radius: 4px; font-weight: bold; font-size: 0.75em; }
    </style>
</head>
<body>
    <h1>Backup Gallery <span>({{.Count}} items)</span></h1>
    <p>Generated on {{.Date}}</p>
    <div class="gallery">
        {{range .Items}}
        <div class="item">
            <a href="{{.OriginalRelPath}}" target="_blank">
                <img src="{{.ThumbRelPath}}" alt="{{.Name}}" loading="lazy">
                {{.Name}}
            </a>
            {{if .Date}}<small class="date">{{.Date}}</small>{{end}}
            {{if .IsVideo}}<span class="video-badge">VIDEO</span>{{end}}
        </div>
        {{end}}
    </div>
</body>
</html>
`

func generateHTML(rootPath string, items []MediaItem) error {
	tmpl, err := template.New("gallery").Parse(htmlTemplate)
	if err != nil {
		return err
	}

	data := struct {
		Items []MediaItem
		Count int
		Date  string
	}{
		Items: items,
		Count: len(items),
		Date:  time.Now().Format("2006-01-02 15:04"),
	}

	target := filepath.Join(rootPath, "index.html")
	tmp := target + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if execErr := tmpl.Execute(f, data); execErr != nil {
		f.Close()
		_ = os.Remove(tmp)
		return execErr
	}
	if closeErr := f.Close(); closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, target)
}
