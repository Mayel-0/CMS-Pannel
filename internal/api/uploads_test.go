package api

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/photo"
)

func testImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.RGBA{R: 200, A: 255})
	}
	return img
}

func jpegBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImage(40, 30), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, testImage(40, 30)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withEXIF insère un segment APP1 « Exif » juste après le SOI d'un JPEG.
func withEXIF(jpg []byte) []byte {
	payload := append([]byte("Exif\x00\x00"), []byte("GPS-SECRET-48.85N")...)
	seg := []byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	seg = append(seg, payload...)
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

func upload(h http.Handler, filename string, data []byte) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest("POST", "/api/uploads", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var uploadPath = regexp.MustCompile(`"path":"(uploads/[0-9a-f]{32}\.(jpg|png))"`)

func TestUploadJPEGStripsEXIFAndUsesServerName(t *testing.T) {
	h, root := setup(t)
	src := withEXIF(jpegBytes(t))
	rec := upload(h, "../../evil name.jpg", src)
	if rec.Code != 201 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	m := uploadPath.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("chemin inattendu : %s", rec.Body)
	}
	saved, err := os.ReadFile(filepath.Join(root, m[1]))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(saved, []byte("GPS-SECRET")) || bytes.Contains(saved, []byte("Exif")) {
		t.Fatal("les métadonnées EXIF sont restées dans l'image")
	}
	if _, err := jpeg.Decode(bytes.NewReader(saved)); err != nil {
		t.Fatalf("image enregistrée illisible : %v", err)
	}
}

func TestUploadPNGAccepted(t *testing.T) {
	h, _ := setup(t)
	rec := upload(h, "logo.png", pngBytes(t))
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `.png"`) {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
}

func TestUploadRejectsFakeJPEG(t *testing.T) {
	h, root := setup(t)
	rec := upload(h, "photo.jpg", []byte("<?php system($_GET['c']); ?>"))
	if rec.Code != 415 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	assertNoUpload(t, root)
}

func TestUploadRejectsSVGEvenNamedPNG(t *testing.T) {
	h, root := setup(t)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	for _, name := range []string{"a.svg", "a.png"} {
		if rec := upload(h, name, svg); rec.Code != 415 {
			t.Fatalf("%s : code %d", name, rec.Code)
		}
	}
	assertNoUpload(t, root)
}

func TestUploadRejectsTooHeavy(t *testing.T) {
	h, root := setup(t)
	big := append(jpegBytes(t), make([]byte, maxUploadBytes+1)...)
	if rec := upload(h, "big.jpg", big); rec.Code != 413 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	assertNoUpload(t, root)
}

func TestUploadRejectsHugeDimensions(t *testing.T) {
	h, _ := setup(t)
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, photo.MaxPixels/2+1, 3)))
	if rec := upload(h, "bomb.png", b.Bytes()); rec.Code != 413 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
}

func TestUploadRequiresFileField(t *testing.T) {
	h, _ := setup(t)
	if rec := do(h, "POST", "/api/uploads", "rien"); rec.Code != 400 {
		t.Fatalf("code %d", rec.Code)
	}
}

func assertNoUpload(t *testing.T, root string) {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(root, "uploads"))
	if len(entries) != 0 {
		t.Fatalf("fichier écrit malgré le refus : %v", entries)
	}
}

func getUpload(h http.Handler, name string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/uploads/"+name, nil))
	return rec
}

func TestGetUploadServesImageWithSafeHeaders(t *testing.T) {
	h, _ := setup(t)
	m := uploadPath.FindStringSubmatch(upload(h, "a.jpg", jpegBytes(t)).Body.String())
	rec := getUpload(h, strings.TrimPrefix(m[1], "uploads/"))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("code %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("nosniff manquant")
	}
}

func TestGetUploadRefusesForeignNamesAndMissingFiles(t *testing.T) {
	h, _ := setup(t)
	for _, name := range []string{"..%2F..%2Fsites.yaml", "evil.php", "0123456789abcdef0123456789abcdef.jpg"} {
		if rec := getUpload(h, name); rec.Code != 404 {
			t.Errorf("%s : code %d, attendu 404", name, rec.Code)
		}
	}
}

// MAEL-450 : les images d'origine du site (ex. uploads/caliente.jpg) doivent s'afficher en miniature dans le panel.
func TestGetUploadServesOriginalSiteImages(t *testing.T) {
	h, root := setup(t)
	if err := os.MkdirAll(filepath.Join(root, "uploads"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"caliente.jpg", "logo-crousty.png", "burrata_grand.jpeg"} {
		if err := os.WriteFile(filepath.Join(root, "uploads", name), jpegBytes(t), 0o644); err != nil {
			t.Fatal(err)
		}
		rec := getUpload(h, name)
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/") {
			t.Errorf("%s : code %d, type %q", name, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	for _, name := range []string{".htaccess.png", "a..b.jpg", "Caliente.svg", "x.jpg.php"} {
		if rec := getUpload(h, name); rec.Code != 404 {
			t.Errorf("%s : code %d, attendu 404", name, rec.Code)
		}
	}
}
