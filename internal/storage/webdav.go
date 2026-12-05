package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

// WebDAVConfig defines connection settings for archiving directly to a remote WebDAV / NAS server.
type WebDAVConfig struct {
	Enabled  bool   `json:"enabled"`
	BaseURL  string `json:"baseUrl,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	SubPath  string `json:"subPath,omitempty"`
}

// Active reports whether WebDAV remote target mode is enabled and has a valid URL.
func (c WebDAVConfig) Active() bool {
	return c.Enabled && strings.TrimSpace(c.BaseURL) != ""
}

// WebDAVClient is a lightweight pure-Go WebDAV client supporting MKCOL, HEAD, PROPFIND, and streaming PUT.
type WebDAVClient struct {
	cfg        WebDAVConfig
	httpClient *http.Client
	mu         sync.Mutex
	knownDirs  map[string]bool
}

// NewWebDAVClient creates a WebDAVClient for cfg.
func NewWebDAVClient(cfg WebDAVConfig) (*WebDAVClient, error) {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		return nil, errors.New("WebDAV URL is empty")
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid WebDAV URL: %q", base)
	}
	cfg.BaseURL = strings.TrimRight(base, "/")
	cfg.SubPath = strings.Trim(strings.TrimSpace(cfg.SubPath), "/")
	return &WebDAVClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
		knownDirs: map[string]bool{},
	}, nil
}

func (w *WebDAVClient) buildURL(relPath string) string {
	cleanRel := strings.TrimLeft(path.Clean("/"+strings.ReplaceAll(relPath, "\\", "/")), "/")
	var segments []string
	if w.cfg.SubPath != "" {
		for _, seg := range strings.Split(w.cfg.SubPath, "/") {
			if seg != "" {
				segments = append(segments, url.PathEscape(seg))
			}
		}
	}
	if cleanRel != "" && cleanRel != "." {
		for _, seg := range strings.Split(cleanRel, "/") {
			if seg != "" {
				segments = append(segments, url.PathEscape(seg))
			}
		}
	}
	if len(segments) == 0 {
		return w.cfg.BaseURL + "/"
	}
	return w.cfg.BaseURL + "/" + strings.Join(segments, "/")
}

func (w *WebDAVClient) applyAuth(req *http.Request) {
	if w.cfg.Username != "" || w.cfg.Password != "" {
		req.SetBasicAuth(w.cfg.Username, w.cfg.Password)
	}
}

// TestConnection verifies connectivity and credentials against the configured WebDAV root/subpath.
func (w *WebDAVClient) TestConnection(ctx context.Context) error {
	target := w.buildURL("")
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Depth", "0")
	w.applyAuth(req)
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("authentication failed (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return nil
	}
	// Fallback: try OPTIONS on base URL in case subpath doesn't exist yet (404).
	if resp.StatusCode == http.StatusNotFound && w.cfg.SubPath != "" {
		optReq, err2 := http.NewRequestWithContext(ctx, http.MethodOptions, w.cfg.BaseURL+"/", nil)
		if err2 == nil {
			w.applyAuth(optReq)
			if optResp, err3 := w.httpClient.Do(optReq); err3 == nil {
				_ = optResp.Body.Close()
				if optResp.StatusCode >= 200 && optResp.StatusCode < 400 {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("WebDAV server returned HTTP %d", resp.StatusCode)
}

// EnsureDir creates relDir and any missing parent collections on the WebDAV server via MKCOL.
func (w *WebDAVClient) EnsureDir(ctx context.Context, relDir string) error {
	clean := strings.Trim(strings.ReplaceAll(relDir, "\\", "/"), "/")
	var parts []string
	if w.cfg.SubPath != "" {
		parts = append(parts, strings.Split(w.cfg.SubPath, "/")...)
	}
	if clean != "" && clean != "." {
		parts = append(parts, strings.Split(clean, "/")...)
	}
	var built []string
	for _, seg := range parts {
		if seg == "" {
			continue
		}
		built = append(built, seg)
		key := strings.Join(built, "/")
		w.mu.Lock()
		already := w.knownDirs[key]
		w.mu.Unlock()
		if already {
			continue
		}

		escaped := make([]string, len(built))
		for i, s := range built {
			escaped[i] = url.PathEscape(s)
		}
		dirURL := w.cfg.BaseURL + "/" + strings.Join(escaped, "/") + "/"
		req, err := http.NewRequestWithContext(ctx, "MKCOL", dirURL, nil)
		if err != nil {
			return err
		}
		w.applyAuth(req)
		resp, err := w.httpClient.Do(req)
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()

		// 201 Created, 405 Method Not Allowed (already exists), 301/302/200 are all acceptable.
		switch resp.StatusCode {
		case http.StatusCreated, http.StatusOK, http.StatusNoContent, http.StatusMethodNotAllowed, http.StatusMovedPermanently:
			w.mu.Lock()
			w.knownDirs[key] = true
			w.mu.Unlock()
		default:
			return fmt.Errorf("MKCOL %s failed: HTTP %d", key, resp.StatusCode)
		}
	}
	return nil
}

// Exists checks whether relPath already exists on the WebDAV server and returns its Content-Length.
func (w *WebDAVClient) Exists(ctx context.Context, relPath string) (bool, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, w.buildURL(relPath), nil)
	if err != nil {
		return false, 0, err
	}
	w.applyAuth(req)
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return false, 0, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, 0, nil
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, resp.ContentLength, nil
	}
	return false, 0, fmt.Errorf("HEAD %s failed: HTTP %d", relPath, resp.StatusCode)
}

// UploadFile streams localPath to relPath via HTTP PUT with automatic retries on transient failures.
func (w *WebDAVClient) UploadFile(ctx context.Context, localPath, relPath string) error {
	if err := w.EnsureDir(ctx, path.Dir(strings.ReplaceAll(relPath, "\\", "/"))); err != nil {
		return err
	}
	info, err := os.Stat(localPath)
	if err != nil {
		return err
	}

	targetURL := w.buildURL(relPath)
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		f, err := os.Open(localPath)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, f)
		if err != nil {
			_ = f.Close()
			return err
		}
		req.ContentLength = info.Size()
		w.applyAuth(req)

		resp, doErr := w.httpClient.Do(req)
		_ = f.Close()
		if doErr != nil {
			lastErr = doErr
			time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		lastErr = fmt.Errorf("PUT %s failed: HTTP %d", relPath, resp.StatusCode)
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout {
			return lastErr
		}
		time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
	}
	return lastErr
}
