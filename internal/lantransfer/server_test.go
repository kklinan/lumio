package lantransfer

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"lumio/internal/organizer"
)

func TestLANServerUploadEndToEnd(t *testing.T) {
	stageBase := t.TempDir()
	receivedCh := make(chan organizer.SourceItem, 1)

	srv, err := NewServer(stageBase, func(item organizer.SourceItem) {
		receivedCh <- item
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	srv.SetSelectedIP("192.168.1.88")
	if !strings.Contains(srv.URL(), "http://192.168.1.88:") {
		t.Fatalf("unexpected server URL: %s", srv.URL())
	}

	prefix := "/s/" + srv.Token()

	// 1. Fetch mobile HTML page in default (English) and verify language selector + all 8 language packs
	getReq := httptest.NewRequest(http.MethodGet, prefix, nil)
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, getReq)
	body := getRec.Body.String()
	if getRec.Code != http.StatusOK || !strings.Contains(body, "Lumio Phone Album Import") {
		t.Fatalf("expected 200 OK English mobile upload HTML, got code=%d", getRec.Code)
	}
	for _, wantOpt := range []string{`id="langSelect"`, `id="queueWrap"`, `id="startUploadBtn"`, `id="receiptBox"`, "简体中文", "繁體中文", "English", "日本語", "한국어", "Español", "Français", "Deutsch"} {
		if !strings.Contains(body, wantOpt) {
			t.Errorf("mobile HTML missing expected element/option %q", wantOpt)
		}
	}

	// Verify explicit ?lang= query overrides Accept-Language
	qReq := httptest.NewRequest(http.MethodGet, prefix+"?lang=ko", nil)
	qReq.Header.Set("Accept-Language", "en-US,en;q=0.9")
	qRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(qRec, qReq)
	if qRec.Code != http.StatusOK || !strings.Contains(qRec.Body.String(), `<option value="ko" selected>한국어</option>`) || !strings.Contains(qRec.Body.String(), "Lumio 휴대폰 앨범 가져오기") {
		t.Fatalf("expected ?lang=ko override to render Korean page")
	}

	// Verify upload error respects ?lang= parameter
	badReq := httptest.NewRequest(http.MethodPost, prefix+"/upload?name=notes.txt&lang=ja", bytes.NewReader([]byte("x")))
	badRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnsupportedMediaType || !strings.Contains(badRec.Body.String(), "未対応のファイル形式: notes.txt") {
		t.Fatalf("expected Japanese unsupported-format error, got code=%d body=%s", badRec.Code, badRec.Body.String())
	}

	for _, tc := range []struct {
		acceptLang string
		wantText   string
	}{
		{"zh-CN,zh;q=0.9", "Lumio 手机相册导入"},
		{"ja-JP,ja;q=0.9", "Lumio スマホ写真インポート"},
		{"ko-KR,ko;q=0.9", "Lumio 휴대폰 앨범 가져오기"},
		{"es-ES,es;q=0.9", "Lumio Importación desde móvil"},
	} {
		req := httptest.NewRequest(http.MethodGet, prefix, nil)
		req.Header.Set("Accept-Language", tc.acceptLang)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.wantText) {
			t.Errorf("Accept-Language=%q: expected %q in HTML (code=%d)", tc.acceptLang, tc.wantText, rec.Code)
		}
	}

	// 2. Upload a photo with lastModified timestamp
	wantTime := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)
	uploadPath := prefix + "/upload?name=IMG_1024.JPG&batch=test1&lastModified=" + strconv.FormatInt(wantTime.UnixMilli(), 10)
	postReq := httptest.NewRequest(http.MethodPost, uploadPath, bytes.NewReader([]byte("fake-jpeg-stream-bytes")))
	postRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("upload failed with status %d: %s", postRec.Code, postRec.Body.String())
	}

	got := <-receivedCh
	if got.OrigName != "IMG_1024.JPG" || !strings.Contains(got.DisplaySource, "IMG_1024.JPG") {
		t.Fatalf("unexpected uploaded item: %+v", got)
	}
	if !got.CaptureTime.Equal(wantTime) {
		t.Fatalf("got captureTime %v, want %v", got.CaptureTime, wantTime)
	}

	// 3. Record desktop archival receipt and verify /status endpoint reports it
	srv.RecordOrganized(3, 1, "2026-01-05", "2026-11-26")
	statusReq := httptest.NewRequest(http.MethodGet, prefix+"/status", nil)
	statusRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(statusRec, statusReq)
	statusBody := statusRec.Body.String()
	if statusRec.Code != http.StatusOK ||
		!strings.Contains(statusBody, `"archivedCount":3`) ||
		!strings.Contains(statusBody, `"minDate":"2026-01-05"`) ||
		!strings.Contains(statusBody, `"maxDate":"2026-11-26"`) {
		t.Fatalf("unexpected /status response: code=%d body=%s", statusRec.Code, statusBody)
	}
}

func TestLANPreflightAndChunkedUpload(t *testing.T) {
	stageBase := t.TempDir()
	receivedCh := make(chan organizer.SourceItem, 4)

	srv, err := NewServer(stageBase, func(item organizer.SourceItem) {
		receivedCh <- item
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Seed a simulated already-archived duplicate via SetDuplicateChecker.
	dupHash := "deadbeef0123456789abcdef0123456789abcdef0123456789abcdef01234567"
	srv.SetDuplicateChecker(func(_ string, size int64, quickHash string) bool {
		return size == 1024 && quickHash == dupHash
	})

	prefix := "/s/" + srv.Token()

	// 1. Preflight hit on already-archived file
	pfHitReq := httptest.NewRequest(http.MethodPost, prefix+"/preflight",
		strings.NewReader(`{"name":"IMG_DUP.jpg","size":1024,"headHash":"`+dupHash+`"}`))
	pfHitRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(pfHitRec, pfHitReq)
	if pfHitRec.Code != http.StatusOK || !strings.Contains(pfHitRec.Body.String(), `"exists":true`) {
		t.Fatalf("expected preflight exists=true, got code=%d body=%s", pfHitRec.Code, pfHitRec.Body.String())
	}

	// 2. Preflight miss on new file
	pfMissReq := httptest.NewRequest(http.MethodPost, prefix+"/preflight",
		strings.NewReader(`{"name":"NEW_4K.mp4","size":30,"headHash":"11111111"}`))
	pfMissRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(pfMissRec, pfMissReq)
	if pfMissRec.Code != http.StatusOK || !strings.Contains(pfMissRec.Body.String(), `"exists":false`) {
		t.Fatalf("expected preflight exists=false, got code=%d body=%s", pfMissRec.Code, pfMissRec.Body.String())
	}

	// 3. Chunked upload: send chunk 2 out-of-order first, verify premature final=1 fails,
	//    then send chunk 1 (retried twice) and finalize cleanly!
	payload := []byte("0123456789ABCDEFGHIJabcdefghij") // 30 bytes (3 chunks of 10 bytes)
	uid := "chunk_test_001"
	chunkURL := func(offset int, final string) string {
		return prefix + "/upload-chunk?uploadId=" + uid + "&name=BIG_VIDEO.mp4&size=30&offset=" + strconv.Itoa(offset) + "&batch=b1&final=" + final
	}

	// Send chunk 2 (offset 20..30) first with final=1 -> must be rejected as incomplete!
	rBadFinal := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rBadFinal, httptest.NewRequest(http.MethodPost, chunkURL(20, "1"), bytes.NewReader(payload[20:30])))
	if rBadFinal.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on incomplete final chunk, got %d", rBadFinal.Code)
	}

	// Send chunk 0 (offset 0..10) twice to simulate retry
	for attempt := 0; attempt < 2; attempt++ {
		r0 := httptest.NewRecorder()
		srv.Handler().ServeHTTP(r0, httptest.NewRequest(http.MethodPost, chunkURL(0, "0"), bytes.NewReader(payload[0:10])))
		if r0.Code != http.StatusOK {
			t.Fatalf("chunk 0 attempt %d failed: %d %s", attempt, r0.Code, r0.Body.String())
		}
	}

	// Send missing middle chunk 1 (offset 10..20) with final=1 -> now [0..30) is complete!
	rFinal := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rFinal, httptest.NewRequest(http.MethodPost, chunkURL(10, "1"), bytes.NewReader(payload[10:20])))
	if rFinal.Code != http.StatusOK || !strings.Contains(rFinal.Body.String(), `"ok":true`) {
		t.Fatalf("final chunk assembly failed: code=%d body=%s", rFinal.Code, rFinal.Body.String())
	}

	got := <-receivedCh
	if got.OrigName != "BIG_VIDEO.mp4" || got.Size != 30 {
		t.Fatalf("unexpected assembled chunk item: %+v", got)
	}
	qh, err := QuickFileHash(got.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	// Session seenHashes should now also flag the uploaded video as exists=true on subsequent preflight!
	pfAgain := httptest.NewRecorder()
	srv.Handler().ServeHTTP(pfAgain, httptest.NewRequest(http.MethodPost, prefix+"/preflight",
		strings.NewReader(`{"name":"BIG_VIDEO.mp4","size":30,"headHash":"`+qh+`"}`)))
	if pfAgain.Code != http.StatusOK || !strings.Contains(pfAgain.Body.String(), `"exists":true`) {
		t.Fatalf("expected session seenHash preflight hit, got %d %s", pfAgain.Code, pfAgain.Body.String())
	}
}
