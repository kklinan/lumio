package lantransfer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/i18n"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/locales"
)

// Server hosts a local LAN HTTP endpoint so iPhone and Android users can scan a QR code
// and upload full-resolution original photos, videos, and Live Photos directly into Lumio.
type Server struct {
	mu           sync.Mutex
	listener     net.Listener
	httpSrv      *http.Server
	port         int
	token        string
	stageDir     string
	lanIPs       []string
	selectedIP   string
	received     atomic.Int64
	bytesRecv    atomic.Int64
	onItem       func(organizer.SourceItem)
}

// NewServer creates a LAN wireless upload server storing incoming originals in stageBaseDir.
func NewServer(stageBaseDir string, onItem func(organizer.SourceItem)) (*Server, error) {
	if strings.TrimSpace(stageBaseDir) == "" {
		stageBaseDir = os.TempDir()
	}
	stageDir := filepath.Join(stageBaseDir, fmt.Sprintf(".lumio-lan-stage-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return nil, err
	}

	var tok [3]byte
	_, _ = rand.Read(tok[:])
	token := hex.EncodeToString(tok[:])

	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		return nil, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ips := DiscoverLANIPv4s()
	selIP := "127.0.0.1"
	if len(ips) > 0 {
		selIP = ips[0]
	}

	s := &Server{
		listener:   ln,
		port:       port,
		token:      token,
		stageDir:   stageDir,
		lanIPs:     ips,
		selectedIP: selIP,
		onItem:     onItem,
	}

	mux := http.NewServeMux()
	prefix := "/s/" + token
	mux.HandleFunc(prefix, s.handleIndex)
	mux.HandleFunc(prefix+"/", s.handleIndex)
	mux.HandleFunc(prefix+"/upload", s.handleUpload)

	s.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		_ = s.httpSrv.Serve(ln)
	}()

	return s, nil
}

// URL returns the scannable LAN URL for the currently selected network interface IP.
func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("http://%s:%d/s/%s", s.selectedIP, s.port, s.token)
}

// IPs returns all detected LAN IPv4 addresses.
func (s *Server) IPs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.lanIPs)
}

// SelectedIP returns the active LAN IPv4 address encoded in the QR code.
func (s *Server) SelectedIP() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selectedIP
}

// SetSelectedIP switches the LAN IPv4 address used in URL() and refreshes QR display.
func (s *Server) SetSelectedIP(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ip != "" {
		s.selectedIP = ip
	}
}

// RefreshIPs re-detects LAN IPv4 addresses (e.g. if Wi-Fi connected after launch).
func (s *Server) RefreshIPs() {
	ips := DiscoverLANIPv4s()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lanIPs = ips
	if len(ips) > 0 && !slices.Contains(ips, s.selectedIP) {
		s.selectedIP = ips[0]
	}
}

// Stats returns total received media file count and bytes.
func (s *Server) Stats() (count int64, totalBytes int64) {
	return s.received.Load(), s.bytesRecv.Load()
}

// StageDir returns the temporary staging directory holding uploaded files.
func (s *Server) StageDir() string {
	return s.stageDir
}

// Token returns the active session path token.
func (s *Server) Token() string {
	return s.token
}

// Handler returns the underlying HTTP handler for routing requests.
func (s *Server) Handler() http.Handler {
	return s.httpSrv.Handler
}

// Close shuts down the HTTP server (keeping staged files until cleaned up by app).
func (s *Server) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.httpSrv.Shutdown(ctx)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	lang := locales.MatchAcceptLanguage(r.Header.Get("Accept-Language"), i18n.Locale())
	m := locales.In(lang)

	jsStrings, _ := json.Marshal(map[string]string{
		"sending":       m.MobileSending(),
		"skipped":       m.MobileSkipped(),
		"failed":        m.MobileFailed(),
		"doneSent":      m.MobileDoneSent(),
		"doneUnit":      m.MobileDoneUnit(),
		"skippedPrefix": m.MobileDoneSkippedPrefix(),
	})

	replacer := strings.NewReplacer(
		"__HTML_LANG__", html.EscapeString(lang),
		"__UPLOAD_ENDPOINT__", "/s/"+s.token+"/upload",
		"__MOBILE_TITLE__", html.EscapeString(m.MobileTitle()),
		"__MOBILE_BADGE__", html.EscapeString(m.MobileBadge()),
		"__MOBILE_HEADING__", html.EscapeString(m.MobileHeading()),
		"__MOBILE_SUBTITLE__", html.EscapeString(m.MobileSubtitle()),
		"__MOBILE_PICK_BTN__", html.EscapeString(m.MobilePickBtn()),
		"__MOBILE_PREPARING__", html.EscapeString(m.MobilePreparing()),
		"__MOBILE_TIP__", html.EscapeString(m.MobileTip()),
		"__JS_I18N__", string(jsStrings),
	)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, replacer.Replace(mobileUploadHTML))
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	lang := locales.MatchAcceptLanguage(r.Header.Get("Accept-Language"), i18n.Locale())
	m := locales.In(lang)

	rawName := strings.TrimSpace(r.URL.Query().Get("name"))
	if rawName == "" {
		rawName = r.Header.Get("X-File-Name")
	}
	baseName := sanitizeFileName(filepath.Base(rawName))
	if baseName == "" {
		http.Error(w, m.MobileErrMissingName(), http.StatusBadRequest)
		return
	}
	if metadata.ClassifyExtension(baseName) == metadata.MediaUnknown {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnsupportedMediaType)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": m.MobileErrUnsupported(baseName)})
		return
	}

	batchID := sanitizeFileName(r.URL.Query().Get("batch"))
	if batchID == "" {
		batchID = "mobile"
	}

	var fallbackTime time.Time
	if msStr := r.URL.Query().Get("lastModified"); msStr != "" {
		if ms, err := strconv.ParseInt(msStr, 10, 64); err == nil && ms > 0 {
			fallbackTime = time.UnixMilli(ms).In(time.Local)
		}
	}

	seq := s.received.Add(1)
	slotDir := filepath.Join(s.stageDir, fmt.Sprintf("%05d", seq))
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	localPath := filepath.Join(slotDir, baseName)

	out, err := os.OpenFile(localPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	written, copyErr := io.Copy(out, r.Body)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil || written == 0 {
		_ = os.RemoveAll(slotDir)
		http.Error(w, m.MobileErrInterrupted(), http.StatusBadRequest)
		return
	}

	if !fallbackTime.IsZero() {
		_ = os.Chtimes(localPath, fallbackTime, fallbackTime)
	}

	metaRes, err := metadata.ExtractFromFile(localPath, baseName, fallbackTime)
	if err != nil {
		_ = os.RemoveAll(slotDir)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.bytesRecv.Add(written)
	item := organizer.SourceItem{
		ID:            fmt.Sprintf("lan:%d:%s", seq, baseName),
		OrigName:      baseName,
		OrigExt:       strings.ToLower(filepath.Ext(baseName)),
		SourceGroup:   "lan:" + batchID,
		LocalPath:     localPath,
		DisplaySource: locales.MobileSourcePrefix(baseName),
		Size:          written,
		Kind:          metaRes.Kind,
		CaptureTime:   metaRes.CaptureTime,
		TimeSource:    metaRes.Source,
		ReadOnlySrc:   true,
		DeleteStaged:  true,
	}

	if s.onItem != nil {
		s.onItem(item)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":          true,
		"name":        baseName,
		"size":        written,
		"captureTime": metaRes.CaptureTime.Format("2006-01-02 15:04:05"),
	})
}

func sanitizeFileName(s string) string {
	s = strings.TrimSpace(s)
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", "\x00", "")
	return replacer.Replace(s)
}

// DiscoverLANIPv4s returns private LAN IPv4 addresses prioritized for Wi-Fi / Ethernet.
func DiscoverLANIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type scoredIP struct {
		ip    string
		score int
	}
	var found []scoredIP
	seen := map[string]bool{}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lowerName := strings.ToLower(iface.Name)
		if strings.Contains(lowerName, "utun") || strings.Contains(lowerName, "tun") ||
			strings.Contains(lowerName, "docker") || strings.Contains(lowerName, "veth") ||
			strings.Contains(lowerName, "vbox") || strings.Contains(lowerName, "vmnet") ||
			strings.Contains(lowerName, "wsl") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			str := ip4.String()
			if seen[str] {
				continue
			}
			seen[str] = true
			score := 10
			if ip4[0] == 192 && ip4[1] == 168 {
				score = 100
			} else if ip4[0] == 10 {
				score = 80
			} else if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
				score = 70
			}
			if strings.HasPrefix(lowerName, "en") || strings.Contains(lowerName, "wi-fi") || strings.Contains(lowerName, "wlan") {
				score += 20
			}
			found = append(found, scoredIP{ip: str, score: score})
		}
	}

	slices.SortFunc(found, func(a, b scoredIP) int {
		if a.score != b.score {
			return b.score - a.score
		}
		return strings.Compare(a.ip, b.ip)
	})

	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.ip
	}
	return out
}

const mobileUploadHTML = `<!DOCTYPE html>
<html lang="__HTML_LANG__">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1,user-scalable=no">
<title>__MOBILE_TITLE__</title>
<style>
  :root { color-scheme: light dark; }
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body {
    font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans", "Apple SD Gothic Neo", "Microsoft YaHei", sans-serif;
    background: #0f172a; color: #f8fafc; min-height: 100vh; padding: 24px 18px;
    display: flex; flex-direction: column; align-items: center;
  }
  .card {
    width: 100%; max-width: 440px; background: #1e293b; border: 1px solid #334155;
    border-radius: 20px; padding: 24px 20px; box-shadow: 0 20px 40px rgba(0,0,0,0.35);
  }
  .badge {
    display: inline-block; padding: 4px 10px; border-radius: 999px;
    background: rgba(59,130,246,0.18); color: #60a5fa; font-size: 12px; font-weight: 600;
  }
  h1 { font-size: 22px; margin-top: 10px; font-weight: 700; }
  p.sub { color: #94a3b8; font-size: 14px; line-height: 1.5; margin-top: 6px; }
  .btn {
    display: flex; align-items: center; justify-content: center; width: 100%;
    margin-top: 20px; padding: 16px; border-radius: 14px; border: none;
    background: #2563eb; color: #fff; font-size: 16px; font-weight: 600;
    cursor: pointer; transition: opacity 0.15s;
  }
  .btn:active { opacity: 0.85; }
  .btn:disabled { opacity: 0.5; cursor: not-allowed; }
  input[type=file] { display: none; }
  .progress-wrap { margin-top: 20px; display: none; }
  .bar-bg { width: 100%; height: 10px; background: #0f172a; border-radius: 999px; overflow: hidden; margin-top: 8px; }
  .bar-fill { height: 100%; width: 0%; background: linear-gradient(90deg,#3b82f6,#22c55e); transition: width 0.15s; }
  .stat { display: flex; justify-content: space-between; font-size: 13px; color: #cbd5e1; }
  .log { margin-top: 16px; max-height: 220px; overflow-y: auto; font-size: 12px; color: #94a3b8; line-height: 1.7; }
  .ok { color: #4ade80; }
  .skip { color: #fbbf24; }
  .tip { margin-top: 16px; padding: 12px; border-radius: 10px; background: rgba(15,23,42,0.6); font-size: 12px; color: #94a3b8; line-height: 1.5; }
</style>
</head>
<body>
  <div class="card">
    <span class="badge">__MOBILE_BADGE__</span>
    <h1>__MOBILE_HEADING__</h1>
    <p class="sub">__MOBILE_SUBTITLE__</p>

    <label class="btn" id="pickLabel">
      <span>__MOBILE_PICK_BTN__</span>
      <input type="file" id="fileInput" multiple accept="image/*,video/*,.heic,.heif,.dng,.mov,.mp4">
    </label>

    <div class="progress-wrap" id="progWrap">
      <div class="stat">
        <span id="progText">__MOBILE_PREPARING__</span>
        <span id="progPct">0%</span>
      </div>
      <div class="bar-bg"><div class="bar-fill" id="barFill"></div></div>
    </div>

    <div class="log" id="logBox"></div>

    <div class="tip">__MOBILE_TIP__</div>
  </div>

<script>
const endpoint = "__UPLOAD_ENDPOINT__";
const I18N = __JS_I18N__;
const input = document.getElementById("fileInput");
const label = document.getElementById("pickLabel");
const progWrap = document.getElementById("progWrap");
const progText = document.getElementById("progText");
const progPct = document.getElementById("progPct");
const barFill = document.getElementById("barFill");
const logBox = document.getElementById("logBox");

function addLog(msg, cls) {
  const d = document.createElement("div");
  if (cls) d.className = cls;
  d.textContent = msg;
  logBox.prepend(d);
}

input.addEventListener("change", async () => {
  const files = Array.from(input.files || []);
  if (!files.length) return;
  input.disabled = true;
  label.style.opacity = "0.55";
  progWrap.style.display = "block";

  const batch = Date.now().toString(36);
  let sent = 0, skipped = 0;
  for (let i = 0; i < files.length; i++) {
    const f = files[i];
    progText.textContent = I18N.sending + " (" + (i + 1) + "/" + files.length + "): " + f.name;
    const url = endpoint + "?name=" + encodeURIComponent(f.name)
      + "&lastModified=" + encodeURIComponent(f.lastModified || 0)
      + "&batch=" + encodeURIComponent(batch);

    await new Promise((resolve) => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", url, true);
      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable) {
          const overall = ((i + ev.loaded / ev.total) / files.length) * 100;
          progPct.textContent = Math.round(overall) + "%";
          barFill.style.width = overall.toFixed(1) + "%";
        }
      };
      xhr.onload = () => {
        if (xhr.status >= 200 && xhr.status < 300) {
          sent++;
          try {
            const r = JSON.parse(xhr.responseText);
            addLog("✓ " + f.name + " (" + r.captureTime + ")", "ok");
          } catch (_) {
            addLog("✓ " + f.name, "ok");
          }
        } else {
          skipped++;
          addLog(I18N.skipped + ": " + f.name, "skip");
        }
        resolve();
      };
      xhr.onerror = () => {
        skipped++;
        addLog(I18N.failed + ": " + f.name, "skip");
        resolve();
      };
      xhr.send(f);
    });
  }

  barFill.style.width = "100%";
  progPct.textContent = "100%";
  progText.textContent = I18N.doneSent + " " + sent + " " + I18N.doneUnit + (skipped ? " (" + I18N.skippedPrefix + " " + skipped + ")" : "");
  input.value = "";
  input.disabled = false;
  label.style.opacity = "1";
});
</script>
</body>
</html>`
