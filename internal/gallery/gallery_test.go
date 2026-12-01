package gallery

import (
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncodeRelURL(t *testing.T) {
	rel := filepath.Join("2024", "05", "photo #1 (test)%20.jpg")
	got := encodeRelURL(rel)
	want := "2024/05/photo%20%231%20%28test%29%2520.jpg"
	if got != want {
		t.Errorf("encodeRelURL(%q) = %q, want %q", rel, got, want)
	}
}

func TestCreatePlaceholderNonBlack(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ph.jpg")
	createPlaceholder(p)
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(10, 10).RGBA()
	if r == 0 && g == 0 && b == 0 {
		t.Errorf("expected non-black gray placeholder pixel, got RGB(0,0,0)")
	}
}

func TestGenerateGallery(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2024", "05")
	_ = os.MkdirAll(dir, 0755)

	imgPath := filepath.Join(dir, "sample #1.jpg")
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{0x89, 0xB4, 0xFA, 0xFF})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = jpeg.Encode(f, img, nil)
	_ = f.Close()

	gen := NewGenerator()
	count, err := gen.GenerateContext(context.Background(), root, nil)
	if err != nil {
		t.Fatalf("GenerateContext failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 gallery item, got %d", count)
	}

	htmlBytes, err := os.ReadFile(filepath.Join(root, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlBytes)
	if !strings.Contains(html, "2024/05/sample%20%231.jpg") {
		t.Errorf("expected URL-escaped forward-slash href in index.html, got:\n%s", html)
	}
	for _, marker := range []string{`id="searchInput"`, `id="ymSelect"`, `id="typeSelect"`, `id="lightbox"`} {
		if !strings.Contains(html, marker) {
			t.Errorf("expected %s in generated gallery HTML", marker)
		}
	}
}
