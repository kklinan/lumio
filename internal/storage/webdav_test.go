package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestWebDAVClientEndToEnd(t *testing.T) {
	var mu sync.Mutex
	dirs := map[string]bool{"/": true}
	files := map[string][]byte{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "nas" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		p := r.URL.Path
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "PROPFIND", http.MethodOptions:
			w.WriteHeader(http.StatusMultiStatus)
		case "MKCOL":
			key := strings.TrimRight(p, "/")
			if dirs[key] {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			dirs[key] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodHead:
			data, exists := files[p]
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			files[p] = body
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	// 1. Wrong password must fail TestConnection
	badClient, err := NewWebDAVClient(WebDAVConfig{
		Enabled:  true,
		BaseURL:  srv.URL,
		Username: "nas",
		Password: "wrong",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := badClient.TestConnection(context.Background()); err == nil {
		t.Fatalf("expected auth error with wrong password")
	}

	// 2. Valid credentials -> TestConnection -> UploadFile (creates subdirs via MKCOL) -> Exists
	client, err := NewWebDAVClient(WebDAVConfig{
		Enabled:  true,
		BaseURL:  srv.URL,
		Username: "nas",
		Password: "secret",
		SubPath:  "Photos/Lumio",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}

	localFile := filepath.Join(t.TempDir(), "sample.jpg")
	payload := []byte("webdav-photo-payload-bytes")
	if err := os.WriteFile(localFile, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	rel := "2026/11/20261126094101001.jpg"
	exists, _, err := client.Exists(context.Background(), rel)
	if err != nil || exists {
		t.Fatalf("expected file not to exist before upload, exists=%v err=%v", exists, err)
	}

	if err := client.UploadFile(context.Background(), localFile, rel); err != nil {
		t.Fatalf("UploadFile failed: %v", err)
	}

	exists, size, err := client.Exists(context.Background(), rel)
	if err != nil || !exists || size != int64(len(payload)) {
		t.Fatalf("expected file to exist with size %d after upload, got exists=%v size=%d err=%v", len(payload), exists, size, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !dirs["/Photos/Lumio/2026/11"] {
		t.Fatalf("expected MKCOL to create /Photos/Lumio/2026/11, got dirs=%v", dirs)
	}
	if string(files["/Photos/Lumio/2026/11/20261126094101001.jpg"]) != string(payload) {
		t.Fatalf("uploaded payload mismatch")
	}
}
