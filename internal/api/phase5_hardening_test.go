package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStaticNoDirListingFS(t *testing.T) {
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "sub")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "app.css"), []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}

	handler := http.FileServer(noDirListingFS{http.Dir(tmpDir)})

	// Directory request must NOT return directory listing (200)
	reqDir := httptest.NewRequest("GET", "/sub/", nil)
	wDir := httptest.NewRecorder()
	handler.ServeHTTP(wDir, reqDir)
	if wDir.Code == http.StatusOK {
		t.Fatalf("expected directory listing to be blocked, got 200: %s", wDir.Body.String())
	}

	// Valid file request must still succeed
	reqFile := httptest.NewRequest("GET", "/sub/app.css", nil)
	wFile := httptest.NewRecorder()
	handler.ServeHTTP(wFile, reqFile)
	if wFile.Code != http.StatusOK {
		t.Fatalf("expected static file to return 200, got %d", wFile.Code)
	}
}
