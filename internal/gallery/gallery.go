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
	YearMonth       string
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

				var itemDate, itemYM string
				if info, statErr := os.Stat(srcPath); statErr == nil {
					itemDate = info.ModTime().Format("2006-01-02")
					itemYM = info.ModTime().Format("2006-01")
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
					YearMonth:       itemYM,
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
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Android Backup Gallery</title>
    <style>
        :root { color-scheme: dark; }
        body { font-family: system-ui, -apple-system, sans-serif; background: #1e1e2e; color: #cdd6f4; margin: 0; padding: 20px; }
        .toolbar { position: sticky; top: 0; z-index: 10; background: #181825ee; backdrop-filter: blur(8px); padding: 12px 16px; border-radius: 10px; margin-bottom: 18px; display: flex; flex-wrap: wrap; gap: 10px; align-items: center; border: 1px solid #313244; }
        .toolbar h1 { margin: 0 auto 0 0; font-size: 1.2rem; }
        .toolbar input, .toolbar select { background: #11111b; color: #cdd6f4; border: 1px solid #45475a; border-radius: 6px; padding: 7px 10px; font-size: 0.9rem; }
        .toolbar input:focus, .toolbar select:focus { outline: 2px solid #89b4fa; border-color: transparent; }
        .count { color: #a6adc8; font-size: 0.85rem; }
        .gallery { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 14px; }
        .item { background: #313244; padding: 10px; border-radius: 8px; text-align: center; transition: transform 0.12s ease; }
        .item:hover { transform: translateY(-2px); }
        .item.hidden { display: none; }
        .item img { width: 100%; aspect-ratio: 1 / 1; object-fit: cover; border-radius: 5px; display: block; margin-bottom: 6px; cursor: pointer; }
        .item a { color: #89b4fa; text-decoration: none; font-size: 0.88em; word-break: break-all; }
        .date { display: block; color: #a6adc8; font-size: 0.75em; margin-top: 3px; }
        .video-badge { display: inline-block; margin-top: 4px; background: #fab387; color: #11111b; padding: 2px 6px; border-radius: 4px; font-weight: bold; font-size: 0.72em; }
        .lightbox { position: fixed; inset: 0; background: rgba(17,17,27,0.94); display: none; align-items: center; justify-content: center; flex-direction: column; z-index: 100; padding: 20px; }
        .lightbox.open { display: flex; }
        .lightbox-media { max-width: 90vw; max-height: 78vh; border-radius: 6px; box-shadow: 0 12px 40px rgba(0,0,0,0.6); }
        .lightbox-bar { margin-top: 12px; display: flex; align-items: center; gap: 14px; color: #cdd6f4; }
        .lightbox-btn { background: #313244; color: #fff; border: 1px solid #45475a; border-radius: 6px; padding: 8px 14px; cursor: pointer; font-size: 0.95rem; }
        .lightbox-btn:hover { background: #45475a; }
        .lightbox-close { position: absolute; top: 16px; right: 20px; }
    </style>
</head>
<body>
    <div class="toolbar">
        <h1>Backup Gallery <span class="count" id="visibleCount">({{.Count}} items)</span></h1>
        <input type="search" id="searchInput" placeholder="Search filename…">
        <select id="ymSelect"><option value="">All dates</option></select>
        <select id="typeSelect">
            <option value="">All media</option>
            <option value="photo">Photos</option>
            <option value="video">Videos</option>
        </select>
    </div>
    <p class="count">Generated on {{.Date}}</p>
    <div class="gallery" id="galleryGrid">
        {{range .Items}}
        <div class="item" data-name="{{.Name}}" data-date="{{.Date}}" data-ym="{{.YearMonth}}" data-type="{{if .IsVideo}}video{{else}}photo{{end}}" data-src="{{.OriginalRelPath}}">
            <a href="{{.OriginalRelPath}}" target="_blank">
                <img src="{{.ThumbRelPath}}" alt="{{.Name}}" loading="lazy">
                {{.Name}}
            </a>
            {{if .Date}}<small class="date">{{.Date}}</small>{{end}}
            {{if .IsVideo}}<span class="video-badge">VIDEO</span>{{end}}
        </div>
        {{end}}
    </div>

    <div class="lightbox" id="lightbox" role="dialog" aria-modal="true">
        <button class="lightbox-btn lightbox-close" id="lbClose" aria-label="Close">✕</button>
        <div id="lbStage"></div>
        <div class="lightbox-bar">
            <button class="lightbox-btn" id="lbPrev">← Prev</button>
            <span id="lbCaption"></span>
            <a class="lightbox-btn" id="lbOpen" target="_blank">Open file</a>
            <button class="lightbox-btn" id="lbNext">Next →</button>
        </div>
    </div>

    <script>
    (function () {
        var items = Array.prototype.slice.call(document.querySelectorAll('#galleryGrid .item'));
        var searchInput = document.getElementById('searchInput');
        var ymSelect = document.getElementById('ymSelect');
        var typeSelect = document.getElementById('typeSelect');
        var visibleCount = document.getElementById('visibleCount');

        // Populate Year-Month filter
        var yms = {};
        items.forEach(function (el) {
            if (el.dataset.ym) yms[el.dataset.ym] = true;
        });
        Object.keys(yms).sort().reverse().forEach(function (ym) {
            var opt = document.createElement('option');
            opt.value = ym;
            opt.textContent = ym;
            ymSelect.appendChild(opt);
        });

        function visibleItems() {
            return items.filter(function (el) { return !el.classList.contains('hidden'); });
        }

        function applyFilters() {
            var q = searchInput.value.trim().toLowerCase();
            var ym = ymSelect.value;
            var tp = typeSelect.value;
            var shown = 0;
            items.forEach(function (el) {
                var okName = !q || el.dataset.name.toLowerCase().indexOf(q) !== -1;
                var okYM = !ym || el.dataset.ym === ym;
                var okType = !tp || el.dataset.type === tp;
                if (okName && okYM && okType) {
                    el.classList.remove('hidden');
                    shown++;
                } else {
                    el.classList.add('hidden');
                }
            });
            visibleCount.textContent = '(' + shown + ' / ' + items.length + ' items)';
        }

        searchInput.addEventListener('input', applyFilters);
        ymSelect.addEventListener('change', applyFilters);
        typeSelect.addEventListener('change', applyFilters);

        // Lightbox modal
        var lb = document.getElementById('lightbox');
        var lbStage = document.getElementById('lbStage');
        var lbCaption = document.getElementById('lbCaption');
        var lbOpen = document.getElementById('lbOpen');
        var curIdx = -1;

        function closeLB() {
            lb.classList.remove('open');
            lbStage.innerHTML = '';
            curIdx = -1;
        }

        function showAt(idx) {
            var vis = visibleItems();
            if (vis.length === 0) return;
            if (idx < 0) idx = vis.length - 1;
            if (idx >= vis.length) idx = 0;
            curIdx = idx;
            var el = vis[curIdx];
            lbStage.innerHTML = '';
            if (el.dataset.type === 'video') {
                var v = document.createElement('video');
                v.src = el.dataset.src;
                v.controls = true;
                v.autoplay = true;
                v.className = 'lightbox-media';
                lbStage.appendChild(v);
            } else {
                var img = document.createElement('img');
                img.src = el.dataset.src;
                img.alt = el.dataset.name;
                img.className = 'lightbox-media';
                lbStage.appendChild(img);
            }
            lbCaption.textContent = el.dataset.name + (el.dataset.date ? ' (' + el.dataset.date + ')' : '');
            lbOpen.href = el.dataset.src;
            lb.classList.add('open');
        }

        items.forEach(function (el) {
            var link = el.querySelector('a');
            link.addEventListener('click', function (ev) {
                ev.preventDefault();
                var vis = visibleItems();
                var idx = vis.indexOf(el);
                showAt(idx >= 0 ? idx : 0);
            });
        });

        document.getElementById('lbClose').addEventListener('click', closeLB);
        document.getElementById('lbPrev').addEventListener('click', function () { showAt(curIdx - 1); });
        document.getElementById('lbNext').addEventListener('click', function () { showAt(curIdx + 1); });
        lb.addEventListener('click', function (ev) { if (ev.target === lb) closeLB(); });
        document.addEventListener('keydown', function (ev) {
            if (!lb.classList.contains('open')) return;
            if (ev.key === 'Escape') closeLB();
            else if (ev.key === 'ArrowLeft') showAt(curIdx - 1);
            else if (ev.key === 'ArrowRight') showAt(curIdx + 1);
        });
    })();
    </script>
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
