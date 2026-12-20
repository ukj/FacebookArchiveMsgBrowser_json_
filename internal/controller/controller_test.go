package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fbMessages/internal/model"
	"fbMessages/internal/view"
)

func TestControllerEndpoints(t *testing.T) {
	tmp := t.TempDir()
	chatDir := filepath.Join(tmp, "your_facebook_activity", "messages", "e2ee_cutover", "alice_42")
	photoDir := filepath.Join(chatDir, "photos")
	if err := os.MkdirAll(photoDir, 0o755); err != nil {
		t.Fatal(err)
	}

	jsonBody := `{
		"messages": [
			{
				"sender_name": "Alice",
				"timestamp_ms": 1700000001000,
				"content": "Tere <b>maailm</b>",
				"photos": [{"uri": "your_facebook_activity/messages/e2ee_cutover/alice_42/photos/img.jpg"}]
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(chatDir, "message_1.json"), []byte(jsonBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(photoDir, "img.jpg"), []byte("imgbytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	store := model.NewStore(tmp)
	renderer, err := view.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}

	touches := 0
	ctrl := New(store, renderer, func() { touches++ })
	handler := ctrl.Handler()

	// 1. Search triggers plaintext export and returns escaped HTML result.
	req := httptest.NewRequest(http.MethodGet, "/?type=e2ee_cutover&chat=alice_42&q=maailm&context=2", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Vestlus salvestati faili: plaintext/e2ee_cutover_alice_42.txt") {
		t.Fatalf("expected saved notice in HTML")
	}
	if !strings.Contains(body, "Tere &lt;b&gt;maailm&lt;/b&gt;") {
		t.Fatalf("expected escaped message content in HTML")
	}
	if !strings.Contains(body, "/media/your_facebook_activity/messages/e2ee_cutover/alice_42/photos/img.jpg") {
		t.Fatalf("expected media URL in HTML")
	}

	// 2. Poll endpoint requires POST.
	pollGet := httptest.NewRecorder()
	handler.ServeHTTP(pollGet, httptest.NewRequest(http.MethodGet, "/poll", nil))
	if pollGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /poll status = %d, want 405", pollGet.Code)
	}

	pollPost := httptest.NewRecorder()
	handler.ServeHTTP(pollPost, httptest.NewRequest(http.MethodPost, "/poll", nil))
	if pollPost.Code != http.StatusNoContent {
		t.Fatalf("POST /poll status = %d, want 204", pollPost.Code)
	}

	// 3. Static CSS and JS are served.
	cssRec := httptest.NewRecorder()
	handler.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/static/style.css", nil))
	if cssRec.Code != http.StatusOK || !strings.Contains(cssRec.Body.String(), "--accent") {
		t.Fatalf("GET /static/style.css status = %d", cssRec.Code)
	}

	// 4. Media endpoint serves valid photo and blocks JSON.
	mediaRec := httptest.NewRecorder()
	handler.ServeHTTP(mediaRec, httptest.NewRequest(http.MethodGet, "/media/your_facebook_activity/messages/e2ee_cutover/alice_42/photos/img.jpg", nil))
	if mediaRec.Code != http.StatusOK || mediaRec.Body.String() != "imgbytes" {
		t.Fatalf("GET /media valid = %d %q", mediaRec.Code, mediaRec.Body.String())
	}

	jsonRec := httptest.NewRecorder()
	handler.ServeHTTP(jsonRec, httptest.NewRequest(http.MethodGet, "/media/your_facebook_activity/messages/e2ee_cutover/alice_42/message_1.json", nil))
	if jsonRec.Code != http.StatusNotFound {
		t.Fatalf("GET /media JSON status = %d, want 404", jsonRec.Code)
	}

	if touches != 6 {
		t.Fatalf("touches = %d, want 6", touches)
	}
}

func TestControllerMonthBrowsing(t *testing.T) {
	tmp := t.TempDir()
	chatDir := filepath.Join(tmp, "your_facebook_activity", "messages", "e2ee_cutover", "bob_99")
	if err := os.MkdirAll(chatDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 2023-07-15 and 2023-08-15 (UTC mid-month avoids timezone boundary drift).
	jsonBody := `{
		"messages": [
			{"sender_name": "Bob", "timestamp_ms": 1692100800000, "content": "Augusti s\u00c3\u00b5num"},
			{"sender_name": "Bob", "timestamp_ms": 1689422400000, "content": "Juuli s\u00c3\u00b5num"}
		]
	}`
	if err := os.WriteFile(filepath.Join(chatDir, "message_1.json"), []byte(jsonBody), 0o644); err != nil {
		t.Fatal(err)
	}

	store := model.NewStore(tmp)
	renderer, err := view.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	handler := New(store, renderer, nil).Handler()

	// Default (no q, no month) shows oldest month (2023-07) and NextMonth link.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?type=e2ee_cutover&chat=bob_99", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Juuli sõnum") || strings.Contains(body, "Augusti sõnum") {
		t.Fatalf("expected only July message on first page")
	}
	if !strings.Contains(body, "month=2023-08") {
		t.Fatalf("expected NextMonth link to 2023-08")
	}

	// Explicit month=2023-08 shows August message and PrevMonth link.
	recAug := httptest.NewRecorder()
	handler.ServeHTTP(recAug, httptest.NewRequest(http.MethodGet, "/?type=e2ee_cutover&chat=bob_99&month=2023-08", nil))
	augBody := recAug.Body.String()
	if !strings.Contains(augBody, "Augusti sõnum") || strings.Contains(augBody, "Juuli sõnum") {
		t.Fatalf("expected only August message when month=2023-08")
	}
	if !strings.Contains(augBody, "month=2023-07") {
		t.Fatalf("expected PrevMonth link to 2023-07")
	}

	// Invalid month falls back to oldest month (2023-07).
	recInvalid := httptest.NewRecorder()
	handler.ServeHTTP(recInvalid, httptest.NewRequest(http.MethodGet, "/?type=e2ee_cutover&chat=bob_99&month=9999-99", nil))
	if !strings.Contains(recInvalid.Body.String(), "Juuli sõnum") {
		t.Fatalf("expected fallback to oldest month for invalid month param")
	}
}

func TestControllerMissingSourceSelectionAndHelp(t *testing.T) {
	emptyDir := t.TempDir()
	dataDir := t.TempDir()
	chatDir := filepath.Join(dataDir, "your_facebook_activity", "messages", "inbox", "kati_1")
	if err := os.MkdirAll(chatDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chatDir, "message_1.json"), []byte(`{"messages":[{"sender_name":"Kati","timestamp_ms":1700000001000,"content":"Hei"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	store := model.NewAutoStore(emptyDir, emptyDir)
	defer store.Close()
	renderer, err := view.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	handler := New(store, renderer, nil).Handler()

	// 1. Missing archive shows warning + picker on /.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Arhiivi ei leitud programmi kõrvalt") {
		t.Fatalf("expected missing archive warning on /")
	}

	// 2. Help page renders move instructions.
	helpRec := httptest.NewRecorder()
	handler.ServeHTTP(helpRec, httptest.NewRequest(http.MethodGet, "/abi", nil))
	if helpRec.Code != http.StatusOK || !strings.Contains(helpRec.Body.String(), "liigutamine mujale") {
		t.Fatalf("GET /abi failed: status=%d", helpRec.Code)
	}

	// 3. Invalid POST /allikas returns 400.
	badForm := url.Values{"path": {emptyDir}}
	badReq := httptest.NewRequest(http.MethodPost, "/allikas", strings.NewReader(badForm.Encode()))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid POST /allikas status = %d, want 400", badRec.Code)
	}

	// 4. Valid POST /allikas switches source and redirects to /.
	goodForm := url.Values{"path": {dataDir}}
	goodReq := httptest.NewRequest(http.MethodPost, "/allikas", strings.NewReader(goodForm.Encode()))
	goodReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	goodRec := httptest.NewRecorder()
	handler.ServeHTTP(goodRec, goodReq)
	if goodRec.Code != http.StatusSeeOther || goodRec.Header().Get("Location") != "/" {
		t.Fatalf("valid POST /allikas = %d %q, want 303 /", goodRec.Code, goodRec.Header().Get("Location"))
	}

	// 5. After selecting source, / renders the search form with Kati's chat.
	afterRec := httptest.NewRecorder()
	handler.ServeHTTP(afterRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(afterRec.Body.String(), "kati_1") {
		t.Fatalf("expected kati_1 chat after source selection")
	}
}
