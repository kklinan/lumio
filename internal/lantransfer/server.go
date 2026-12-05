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

// OrganizeReceipt summarizes files archived on the desktop for display on the mobile page.
type OrganizeReceipt struct {
	ArchivedCount  int    `json:"archivedCount"`
	DuplicateCount int    `json:"duplicateCount"`
	MinDate        string `json:"minDate,omitempty"`
	MaxDate        string `json:"maxDate,omitempty"`
	UpdatedAt      int64  `json:"updatedAt"`
}

// Server hosts a local LAN HTTP endpoint so iPhone and Android users can scan a QR code
// and upload full-resolution original photos, videos, and Live Photos directly into Lumio.
type Server struct {
	mu         sync.Mutex
	listener   net.Listener
	httpSrv    *http.Server
	port       int
	token      string
	stageDir   string
	lanIPs     []string
	selectedIP string
	received   atomic.Int64
	bytesRecv  atomic.Int64
	receipt    OrganizeReceipt
	onItem     func(organizer.SourceItem)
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
	mux.HandleFunc(prefix+"/status", s.handleStatus)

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

// RecordOrganized updates the desktop organization receipt reported to connected phones.
func (s *Server) RecordOrganized(completed, duplicates int, minDate, maxDate string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.receipt.ArchivedCount += completed
	s.receipt.DuplicateCount += duplicates
	if minDate != "" && (s.receipt.MinDate == "" || minDate < s.receipt.MinDate) {
		s.receipt.MinDate = minDate
	}
	if maxDate != "" && (s.receipt.MaxDate == "" || maxDate > s.receipt.MaxDate) {
		s.receipt.MaxDate = maxDate
	}
	s.receipt.UpdatedAt = time.Now().UnixMilli()
}

// Receipt returns a snapshot of the current desktop organization receipt.
func (s *Server) Receipt() OrganizeReceipt {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.receipt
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

func resolveRequestLang(r *http.Request) (lang string, explicit bool) {
	if q := strings.TrimSpace(r.URL.Query().Get("lang")); q != "" {
		if matched := locales.MatchAcceptLanguage(q, ""); matched != "" {
			return matched, true
		}
	}
	return locales.MatchAcceptLanguage(r.Header.Get("Accept-Language"), i18n.Locale()), false
}

type mobileStrings struct {
	Title          string `json:"title"`
	Badge          string `json:"badge"`
	Heading        string `json:"heading"`
	Subtitle       string `json:"subtitle"`
	PickBtn        string `json:"pickBtn"`
	Preparing      string `json:"preparing"`
	Tip            string `json:"tip"`
	Sending        string `json:"sending"`
	Skipped        string `json:"skipped"`
	Failed         string `json:"failed"`
	DoneSent       string `json:"doneSent"`
	DoneUnit       string `json:"doneUnit"`
	SkippedPrefix  string `json:"skippedPrefix"`
	LangLabel      string `json:"langLabel"`
	QueueHeader    string `json:"queueHeader"`
	StartUpload    string `json:"startUpload"`
	AddMore        string `json:"addMore"`
	ClearQueue     string `json:"clearQueue"`
	RemoveItem     string `json:"removeItem"`
	ReceiptTitle   string `json:"receiptTitle"`
	ReceiptBody    string `json:"receiptBody"`
	ReceiptDates   string `json:"receiptDates"`
	ReceiptTip     string `json:"receiptTip"`
	ReceiptWaiting string `json:"receiptWaiting"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	rcpt := s.Receipt()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"received":       s.received.Load(),
		"archivedCount":  rcpt.ArchivedCount,
		"duplicateCount": rcpt.DuplicateCount,
		"minDate":        rcpt.MinDate,
		"maxDate":        rcpt.MaxDate,
		"updatedAt":      rcpt.UpdatedAt,
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	lang, explicit := resolveRequestLang(r)
	m := locales.In(lang)

	allPacks := make(map[string]mobileStrings, len(locales.SupportedLanguages))
	var optionsHTML strings.Builder
	for _, opt := range locales.SupportedLanguages {
		lm := locales.In(opt.Tag)
		allPacks[opt.Tag] = mobileStrings{
			Title:          lm.MobileTitle(),
			Badge:          lm.MobileBadge(),
			Heading:        lm.MobileHeading(),
			Subtitle:       lm.MobileSubtitle(),
			PickBtn:        lm.MobilePickBtn(),
			Preparing:      lm.MobilePreparing(),
			Tip:            lm.MobileTip(),
			Sending:        lm.MobileSending(),
			Skipped:        lm.MobileSkipped(),
			Failed:         lm.MobileFailed(),
			DoneSent:       lm.MobileDoneSent(),
			DoneUnit:       lm.MobileDoneUnit(),
			SkippedPrefix:  lm.MobileDoneSkippedPrefix(),
			LangLabel:      lm.LangSelectorLabel(),
			QueueHeader:    lm.MobileQueueHeader(),
			StartUpload:    lm.MobileStartUpload(),
			AddMore:        lm.MobileAddMore(),
			ClearQueue:     lm.MobileClearQueue(),
			RemoveItem:     lm.MobileRemoveItem(),
			ReceiptTitle:   lm.MobileReceiptTitle(),
			ReceiptBody:    lm.MobileReceiptBody(),
			ReceiptDates:   lm.MobileReceiptDates(),
			ReceiptTip:     lm.MobileReceiptTip(),
			ReceiptWaiting: lm.MobileReceiptWaiting(),
		}
		selAttr := ""
		if opt.Tag == lang {
			selAttr = " selected"
		}
		fmt.Fprintf(&optionsHTML, `<option value="%s"%s>%s</option>`,
			html.EscapeString(opt.Tag), selAttr, html.EscapeString(opt.Autonym))
	}

	allPacksJSON, _ := json.Marshal(allPacks)
	initialLangJSON, _ := json.Marshal(lang)
	explicitFlag := "false"
	if explicit {
		explicitFlag = "true"
	}

	replacer := strings.NewReplacer(
		"__HTML_LANG__", html.EscapeString(lang),
		"__UPLOAD_ENDPOINT__", "/s/"+s.token+"/upload",
		"__STATUS_ENDPOINT__", "/s/"+s.token+"/status",
		"__MOBILE_TITLE__", html.EscapeString(m.MobileTitle()),
		"__MOBILE_BADGE__", html.EscapeString(m.MobileBadge()),
		"__MOBILE_HEADING__", html.EscapeString(m.MobileHeading()),
		"__MOBILE_SUBTITLE__", html.EscapeString(m.MobileSubtitle()),
		"__MOBILE_PICK_BTN__", html.EscapeString(m.MobilePickBtn()),
		"__MOBILE_PREPARING__", html.EscapeString(m.MobilePreparing()),
		"__MOBILE_TIP__", html.EscapeString(m.MobileTip()),
		"__LANG_LABEL__", html.EscapeString(m.LangSelectorLabel()),
		"__LANG_OPTIONS__", optionsHTML.String(),
		"__INITIAL_LANG__", string(initialLangJSON),
		"__EXPLICIT_LANG__", explicitFlag,
		"__ALL_I18N__", string(allPacksJSON),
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

	lang, _ := resolveRequestLang(r)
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
			if strings.HasPrefix(lowerName, "en") || strings.HasPrefix(lowerName, "eth") ||
				strings.HasPrefix(lowerName, "wl") || strings.Contains(lowerName, "wi-fi") || strings.Contains(lowerName, "wlan") {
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
  .top-row {
    display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap;
  }
  .badge {
    display: inline-block; padding: 4px 10px; border-radius: 999px;
    background: rgba(59,130,246,0.18); color: #60a5fa; font-size: 12px; font-weight: 600;
  }
  .lang-select {
    background: #0f172a; color: #e2e8f0; border: 1px solid #334155; border-radius: 999px;
    padding: 5px 10px; font-size: 12px; font-weight: 500; cursor: pointer; outline: none;
  }
  .lang-select:focus { border-color: #3b82f6; }
  h1 { font-size: 22px; margin-top: 12px; font-weight: 700; }
  p.sub { color: #94a3b8; font-size: 14px; line-height: 1.5; margin-top: 6px; }
  .btn {
    display: flex; align-items: center; justify-content: center; width: 100%;
    margin-top: 20px; padding: 16px; border-radius: 14px; border: none;
    background: #2563eb; color: #fff; font-size: 16px; font-weight: 600;
    cursor: pointer; transition: opacity 0.15s;
  }
  .btn:active { opacity: 0.85; }
  .btn:disabled { opacity: 0.5; cursor: not-allowed; }
  .btn-secondary {
    display: inline-flex; align-items: center; justify-content: center;
    padding: 9px 14px; border-radius: 10px; border: 1px solid #334155;
    background: #0f172a; color: #e2e8f0; font-size: 13px; font-weight: 600; cursor: pointer;
  }
  .btn-secondary:disabled { opacity: 0.5; cursor: not-allowed; }
  input[type=file] { display: none; }
  .queue-wrap { margin-top: 16px; display: none; }
  .queue-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; font-size: 13px; color: #cbd5e1; font-weight: 600; }
  .queue-actions { display: flex; gap: 8px; }
  .queue-list { max-height: 240px; overflow-y: auto; display: flex; flex-direction: column; gap: 6px; }
  .q-item {
    display: flex; align-items: center; gap: 10px; padding: 7px 9px;
    border-radius: 10px; background: rgba(15,23,42,0.75); border: 1px solid #334155;
  }
  .q-thumb {
    width: 40px; height: 40px; border-radius: 7px; object-fit: cover; flex-shrink: 0;
    background: #0f172a; display: flex; align-items: center; justify-content: center;
    font-size: 11px; color: #60a5fa; font-weight: 700;
  }
  .q-info { flex: 1; min-width: 0; }
  .q-name { font-size: 13px; color: #f1f5f9; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .q-size { font-size: 11px; color: #94a3b8; margin-top: 2px; }
  .q-rm {
    border: none; background: rgba(239,68,68,0.16); color: #fca5a5;
    border-radius: 8px; padding: 5px 9px; font-size: 12px; font-weight: 600; cursor: pointer; flex-shrink: 0;
  }
  .progress-wrap { margin-top: 18px; display: none; }
  .bar-bg { width: 100%; height: 10px; background: #0f172a; border-radius: 999px; overflow: hidden; margin-top: 8px; }
  .bar-fill { height: 100%; width: 0%; background: linear-gradient(90deg,#3b82f6,#22c55e); transition: width 0.15s; }
  .stat { display: flex; justify-content: space-between; font-size: 13px; color: #cbd5e1; }
  .receipt {
    margin-top: 16px; display: none; padding: 14px; border-radius: 12px;
    background: rgba(34,197,94,0.12); border: 1px solid rgba(34,197,94,0.38);
  }
  .receipt.waiting {
    background: rgba(59,130,246,0.12); border-color: rgba(59,130,246,0.35);
  }
  .receipt-title { font-size: 14px; font-weight: 700; color: #4ade80; }
  .receipt.waiting .receipt-title { color: #60a5fa; }
  .receipt-body { font-size: 13px; color: #e2e8f0; margin-top: 5px; line-height: 1.5; }
  .receipt-note { font-size: 12px; color: #94a3b8; margin-top: 6px; line-height: 1.45; }
  .log { margin-top: 14px; max-height: 200px; overflow-y: auto; font-size: 12px; color: #94a3b8; line-height: 1.7; }
  .ok { color: #4ade80; }
  .skip { color: #fbbf24; }
  .tip { margin-top: 16px; padding: 12px; border-radius: 10px; background: rgba(15,23,42,0.6); font-size: 12px; color: #94a3b8; line-height: 1.5; }
</style>
</head>
<body>
  <div class="card">
    <div class="top-row">
      <span class="badge" id="badgeText">__MOBILE_BADGE__</span>
      <select class="lang-select" id="langSelect" aria-label="__LANG_LABEL__">__LANG_OPTIONS__</select>
    </div>
    <h1 id="headingText">__MOBILE_HEADING__</h1>
    <p class="sub" id="subtitleText">__MOBILE_SUBTITLE__</p>

    <label class="btn" id="pickLabel">
      <span id="pickBtnText">__MOBILE_PICK_BTN__</span>
      <input type="file" id="fileInput" multiple accept="image/*,video/*,.heic,.heif,.dng,.mov,.mp4">
    </label>

    <div class="queue-wrap" id="queueWrap">
      <div class="queue-head">
        <span id="queueHeaderText"></span>
        <div class="queue-actions">
          <button type="button" class="btn-secondary" id="addMoreBtn"></button>
          <button type="button" class="btn-secondary" id="clearQueueBtn"></button>
        </div>
      </div>
      <div class="queue-list" id="queueList"></div>
      <button type="button" class="btn" id="startUploadBtn"></button>
    </div>

    <div class="progress-wrap" id="progWrap">
      <div class="stat">
        <span id="progText">__MOBILE_PREPARING__</span>
        <span id="progPct">0%</span>
      </div>
      <div class="bar-bg"><div class="bar-fill" id="barFill"></div></div>
    </div>

    <div class="receipt" id="receiptBox">
      <div class="receipt-title" id="receiptTitle"></div>
      <div class="receipt-body" id="receiptBody"></div>
      <div class="receipt-note" id="receiptNote"></div>
    </div>

    <div class="log" id="logBox"></div>

    <div class="tip" id="tipText">__MOBILE_TIP__</div>
  </div>

<script>
const endpoint = "__UPLOAD_ENDPOINT__";
const statusEndpoint = "__STATUS_ENDPOINT__";
const ALL_I18N = __ALL_I18N__;
const hasExplicitLang = __EXPLICIT_LANG__;
let currentLang = __INITIAL_LANG__;
let I18N = ALL_I18N[currentLang] || ALL_I18N.en;

const langSelect = document.getElementById("langSelect");
const badgeText = document.getElementById("badgeText");
const headingText = document.getElementById("headingText");
const subtitleText = document.getElementById("subtitleText");
const pickBtnText = document.getElementById("pickBtnText");
const tipText = document.getElementById("tipText");
const input = document.getElementById("fileInput");
const label = document.getElementById("pickLabel");
const queueWrap = document.getElementById("queueWrap");
const queueHeaderText = document.getElementById("queueHeaderText");
const queueList = document.getElementById("queueList");
const addMoreBtn = document.getElementById("addMoreBtn");
const clearQueueBtn = document.getElementById("clearQueueBtn");
const startUploadBtn = document.getElementById("startUploadBtn");
const progWrap = document.getElementById("progWrap");
const progText = document.getElementById("progText");
const progPct = document.getElementById("progPct");
const barFill = document.getElementById("barFill");
const receiptBox = document.getElementById("receiptBox");
const receiptTitle = document.getElementById("receiptTitle");
const receiptBody = document.getElementById("receiptBody");
const receiptNote = document.getElementById("receiptNote");
const logBox = document.getElementById("logBox");

let queue = []; // { file, thumbUrl }
let uploading = false;
let lastReceipt = null;
let pollTimer = null;

function fmtBytes(n) {
  if (n >= 1024 * 1024 * 1024) return (n / (1024 * 1024 * 1024)).toFixed(2) + " GB";
  if (n >= 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + " MB";
  if (n >= 1024) return (n / 1024).toFixed(1) + " KB";
  return n + " B";
}

function renderQueue() {
  queueList.innerHTML = "";
  if (queue.length === 0) {
    queueWrap.style.display = "none";
    label.style.display = "flex";
    return;
  }
  label.style.display = "none";
  queueWrap.style.display = "block";
  queueHeaderText.textContent = I18N.queueHeader + " (" + queue.length + ")";
  addMoreBtn.textContent = I18N.addMore;
  clearQueueBtn.textContent = I18N.clearQueue;
  startUploadBtn.textContent = I18N.startUpload + " (" + queue.length + ")";
  startUploadBtn.disabled = uploading;
  addMoreBtn.disabled = uploading;
  clearQueueBtn.disabled = uploading;

  queue.forEach((entry, idx) => {
    const row = document.createElement("div");
    row.className = "q-item";

    if (entry.thumbUrl) {
      const img = document.createElement("img");
      img.className = "q-thumb";
      img.src = entry.thumbUrl;
      img.alt = "";
      row.appendChild(img);
    } else {
      const box = document.createElement("div");
      box.className = "q-thumb";
      const ext = (entry.file.name.split(".").pop() || "FILE").toUpperCase().slice(0, 4);
      box.textContent = ext;
      row.appendChild(box);
    }

    const info = document.createElement("div");
    info.className = "q-info";
    const nm = document.createElement("div");
    nm.className = "q-name";
    nm.textContent = entry.file.name;
    const sz = document.createElement("div");
    sz.className = "q-size";
    sz.textContent = fmtBytes(entry.file.size);
    info.appendChild(nm);
    info.appendChild(sz);
    row.appendChild(info);

    if (!uploading) {
      const rm = document.createElement("button");
      rm.type = "button";
      rm.className = "q-rm";
      rm.textContent = I18N.removeItem;
      rm.addEventListener("click", () => {
        if (entry.thumbUrl) URL.revokeObjectURL(entry.thumbUrl);
        queue.splice(idx, 1);
        renderQueue();
      });
      row.appendChild(rm);
    }
    queueList.appendChild(row);
  });
}

function clearQueue() {
  queue.forEach((e) => { if (e.thumbUrl) URL.revokeObjectURL(e.thumbUrl); });
  queue = [];
  renderQueue();
}

function renderReceipt() {
  if (!lastReceipt) return;
  receiptBox.style.display = "block";
  if (lastReceipt.archivedCount > 0) {
    receiptBox.classList.remove("waiting");
    receiptTitle.textContent = "✓ " + I18N.receiptTitle;
    let body = I18N.receiptBody + " " + lastReceipt.archivedCount + " " + I18N.doneUnit;
    if (lastReceipt.minDate) {
      const range = lastReceipt.maxDate && lastReceipt.maxDate !== lastReceipt.minDate
        ? lastReceipt.minDate + " ~ " + lastReceipt.maxDate
        : lastReceipt.minDate;
      body += " · " + I18N.receiptDates + " " + range;
    }
    receiptBody.textContent = body;
    receiptNote.textContent = I18N.receiptTip;
  } else {
    receiptBox.classList.add("waiting");
    receiptTitle.textContent = I18N.receiptTitle;
    receiptBody.textContent = I18N.receiptWaiting;
    receiptNote.textContent = I18N.receiptTip;
  }
}

async function pollStatus() {
  try {
    const resp = await fetch(statusEndpoint, { cache: "no-store" });
    if (!resp.ok) return;
    const data = await resp.json();
    lastReceipt = data;
    renderReceipt();
  } catch (_) {}
}

function startStatusPolling() {
  if (pollTimer) clearInterval(pollTimer);
  pollStatus();
  let ticks = 0;
  pollTimer = setInterval(() => {
    ticks++;
    pollStatus();
    if (ticks >= 45) {
      clearInterval(pollTimer);
      pollTimer = null;
    }
  }, 2000);
}

function applyLang(tag, persist) {
  const pack = ALL_I18N[tag];
  if (!pack) return;
  currentLang = tag;
  I18N = pack;
  document.documentElement.lang = tag;
  document.title = pack.title;
  badgeText.textContent = pack.badge;
  headingText.textContent = pack.heading;
  subtitleText.textContent = pack.subtitle;
  pickBtnText.textContent = pack.pickBtn;
  tipText.textContent = pack.tip;
  langSelect.setAttribute("aria-label", pack.langLabel);
  if (langSelect.value !== tag) langSelect.value = tag;
  if (progWrap.style.display === "none" || !progWrap.style.display) {
    progText.textContent = pack.preparing;
  }
  renderQueue();
  renderReceipt();
  if (persist) {
    try { localStorage.setItem("lumio_lang", tag); } catch (_) {}
  }
}

if (!hasExplicitLang) {
  try {
    const saved = localStorage.getItem("lumio_lang");
    if (saved && ALL_I18N[saved]) applyLang(saved, false);
  } catch (_) {}
}

langSelect.addEventListener("change", () => {
  applyLang(langSelect.value, true);
});

addMoreBtn.addEventListener("click", () => {
  if (!uploading) input.click();
});

clearQueueBtn.addEventListener("click", () => {
  if (!uploading) clearQueue();
});

function addLog(msg, cls) {
  const d = document.createElement("div");
  if (cls) d.className = cls;
  d.textContent = msg;
  logBox.prepend(d);
}

input.addEventListener("change", () => {
  const files = Array.from(input.files || []);
  if (!files.length) return;
  const seen = new Set(queue.map((e) => e.file.name + "|" + e.file.size + "|" + e.file.lastModified));
  for (const f of files) {
    const k = f.name + "|" + f.size + "|" + f.lastModified;
    if (seen.has(k)) continue;
    seen.add(k);
    let thumbUrl = "";
    if (f.type && f.type.startsWith("image/")) {
      try { thumbUrl = URL.createObjectURL(f); } catch (_) {}
    }
    queue.push({ file: f, thumbUrl });
  }
  input.value = "";
  renderQueue();
});

startUploadBtn.addEventListener("click", async () => {
  if (uploading || queue.length === 0) return;
  const batchFiles = queue.map((e) => e.file);
  uploading = true;
  input.disabled = true;
  renderQueue();
  progWrap.style.display = "block";
  barFill.style.width = "0%";
  progPct.textContent = "0%";

  const batch = Date.now().toString(36);
  let sent = 0, skipped = 0;
  for (let i = 0; i < batchFiles.length; i++) {
    const f = batchFiles[i];
    progText.textContent = I18N.sending + " (" + (i + 1) + "/" + batchFiles.length + "): " + f.name;
    const url = endpoint + "?name=" + encodeURIComponent(f.name)
      + "&lastModified=" + encodeURIComponent(f.lastModified || 0)
      + "&batch=" + encodeURIComponent(batch)
      + "&lang=" + encodeURIComponent(currentLang);

    await new Promise((resolve) => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", url, true);
      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable) {
          const overall = ((i + ev.loaded / ev.total) / batchFiles.length) * 100;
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
          let detail = I18N.skipped + ": " + f.name;
          try {
            const r = JSON.parse(xhr.responseText);
            if (r && r.error) detail = r.error;
          } catch (_) {}
          addLog(detail, "skip");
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
  uploading = false;
  input.disabled = false;
  clearQueue();
  if (sent > 0) {
    lastReceipt = lastReceipt || { archivedCount: 0 };
    renderReceipt();
    startStatusPolling();
  }
});
</script>
</body>
</html>`
