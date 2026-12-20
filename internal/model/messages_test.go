package model

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFixFacebookText(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "ascii", input: "Tere maailm", want: "Tere maailm"},
		{name: "estonian_utf8_mojibake", input: "J\u00c3\u00b5esaar \u00c3\u00a4\u00c3\u00b6\u00c3\u00bc", want: "Jõesaar äöü"},
		{name: "emoji_mojibake", input: "\u00f0\u009f\u0091\u008d", want: "👍"},
		{name: "preserves_unicode_above_ff", input: "Hind 10€", want: "Hind 10€"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FixFacebookText(tc.input); got != tc.want {
				t.Fatalf("FixFacebookText(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestFormatChatLabel(t *testing.T) {
	if got := FormatChatLabel("jaanuslattik_10207748888792102"); got != "jaanuslattik" {
		t.Fatalf("got %q, want %q", got, "jaanuslattik")
	}
	if got := FormatChatLabel("123456"); got != "123456" {
		t.Fatalf("got %q, want %q", got, "123456")
	}
}

func TestSearchMessagesMergesOverlappingRanges(t *testing.T) {
	msgs := []Message{
		{Content: "rida 0"},
		{Content: "Põllu ääres"},
		{Content: "rida 2"},
		{Content: "rida 3", Share: &Share{Link: "https://example.com/põld"}},
		{Content: "rida 4"},
		{Content: "rida 5"},
		{Content: "rida 6"},
		{Content: "teine põld"},
	}

	res := SearchMessages(msgs, "PÕLD", 1)
	if res.MatchCount != 2 {
		t.Fatalf("MatchCount = %d, want 2", res.MatchCount)
	}
	if len(res.Ranges) != 2 {
		t.Fatalf("len(Ranges) = %d, want 2", len(res.Ranges))
	}
	if res.Ranges[0] != (MessageRange{Start: 2, End: 4}) {
		t.Fatalf("Ranges[0] = %+v, want {2 4}", res.Ranges[0])
	}
	if res.Ranges[1] != (MessageRange{Start: 6, End: 7}) {
		t.Fatalf("Ranges[1] = %+v, want {6 7}", res.Ranges[1])
	}

	merged := SearchMessages(msgs, "põl", 1)
	if merged.MatchCount != 3 {
		t.Fatalf("merged MatchCount = %d, want 3", merged.MatchCount)
	}
	if len(merged.Ranges) != 2 {
		t.Fatalf("len(merged.Ranges) = %d, want 2", len(merged.Ranges))
	}
	if merged.Ranges[0] != (MessageRange{Start: 0, End: 4}) {
		t.Fatalf("merged.Ranges[0] = %+v, want {0 4}", merged.Ranges[0])
	}
}

func TestListMonthsAndFilterByMonth(t *testing.T) {
	ts := func(year int, month time.Month, day int) int64 {
		return time.Date(year, month, day, 12, 0, 0, 0, time.Local).UnixMilli()
	}

	msgs := []Message{
		{TimestampMS: ts(2023, time.July, 10), Content: "juuli 1"},
		{TimestampMS: ts(2023, time.July, 20), Content: "juuli 2"},
		{TimestampMS: ts(2023, time.September, 5), Content: "september 1"},
	}

	months := ListMonths(msgs)
	if len(months) != 2 {
		t.Fatalf("len(months) = %d, want 2", len(months))
	}
	if months[0] != (MonthOption{Key: "2023-07", Count: 2}) {
		t.Fatalf("months[0] = %+v, want {2023-07 2}", months[0])
	}
	if months[1] != (MonthOption{Key: "2023-09", Count: 1}) {
		t.Fatalf("months[1] = %+v, want {2023-09 1}", months[1])
	}

	july := FilterByMonth(msgs, "2023-07")
	if len(july) != 2 || july[0].Content != "juuli 1" || july[1].Content != "juuli 2" {
		t.Fatalf("unexpected FilterByMonth result: %+v", july)
	}
}

func TestStoreWorkflowAndMediaSecurity(t *testing.T) {
	tmp := t.TempDir()
	chatDir := filepath.Join(tmp, "your_facebook_activity", "messages", "e2ee_cutover", "testchat_123")
	photoDir := filepath.Join(chatDir, "photos")
	if err := os.MkdirAll(photoDir, 0o755); err != nil {
		t.Fatal(err)
	}

	jsonBody := `{
		"messages": [
			{
				"sender_name": "J\u00c3\u00b5esaar",
				"timestamp_ms": 1700000002000,
				"content": "Teine\nrida",
				"photos": [{"uri": "your_facebook_activity/messages/e2ee_cutover/testchat_123/photos/pic.jpg"}]
			},
			{
				"sender_name": "",
				"timestamp_ms": 1700000001000,
				"content": "Esimene \u00c3\u00a4\u00c3\u00b6",
				"share": {"link": "https://example.com"}
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(chatDir, "message_1.json"), []byte(jsonBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(photoDir, "pic.jpg"), []byte("jpgdata"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "secret.txt"), []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}

	store := NewStore(tmp)
	types, err := store.ListTypes()
	if err != nil || len(types) != 1 || types[0] != "e2ee_cutover" {
		t.Fatalf("ListTypes = %v, %v", types, err)
	}

	chats, err := store.ListChats("e2ee_cutover")
	if err != nil || len(chats) != 1 || chats[0].Label != "testchat" {
		t.Fatalf("ListChats = %v, %v", chats, err)
	}

	msgs, err := store.LoadMessages("e2ee_cutover", "testchat_123")
	if err != nil || len(msgs) != 2 {
		t.Fatalf("LoadMessages = %d, %v", len(msgs), err)
	}
	if msgs[0].SenderName != "Tundmatu" || msgs[0].Content != "Esimene äö" {
		t.Fatalf("msgs[0] = %+v", msgs[0])
	}
	if msgs[1].SenderName != "Jõesaar" {
		t.Fatalf("msgs[1] = %+v", msgs[1])
	}

	relPath, err := store.WritePlaintext("e2ee_cutover", "testchat_123", msgs)
	if err != nil || relPath != "plaintext/e2ee_cutover_testchat_123.txt" {
		t.Fatalf("WritePlaintext = %q, %v", relPath, err)
	}
	plainRaw, err := os.ReadFile(filepath.Join(tmp, relPath))
	if err != nil {
		t.Fatal(err)
	}
	plainStr := string(plainRaw)
	if !strings.Contains(plainStr, "Tundmatu(") || !strings.Contains(plainStr, "Teine rida [Foto: your_facebook_activity/messages/e2ee_cutover/testchat_123/photos/pic.jpg]") {
		t.Fatalf("unexpected plaintext output:\n%s", plainStr)
	}

	asset, err := store.OpenMedia("your_facebook_activity/messages/e2ee_cutover/testchat_123/photos/pic.jpg")
	if err != nil {
		t.Fatalf("OpenMedia valid failed: %v", err)
	}
	data, _ := io.ReadAll(asset.Reader)
	asset.Close()
	if string(data) != "jpgdata" {
		t.Fatalf("media content = %q, want %q", string(data), "jpgdata")
	}

	blocked := []string{
		"../secret.txt",
		"your_facebook_activity/../../secret.txt",
		"your_facebook_activity/messages/e2ee_cutover/testchat_123/message_1.json",
		"plaintext/e2ee_cutover_testchat_123.txt",
	}
	for _, uri := range blocked {
		a, openErr := store.OpenMedia(uri)
		if openErr == nil {
			a.Close()
			t.Fatalf("expected OpenMedia(%q) to fail", uri)
		}
	}
}

func TestStoreZipSourceAndBrowseDirectory(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "facebook-test.zip")

	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	wMsg, err := zw.Create("your_facebook_activity/messages/inbox/mari_77/message_1.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = wMsg.Write([]byte(`{"messages":[{"sender_name":"Mari","timestamp_ms":1700000001000,"content":"Tere zipist","photos":[{"uri":"your_facebook_activity/messages/inbox/mari_77/photos/p1.jpg"}]}]}`))
	wPhoto, err := zw.Create("your_facebook_activity/messages/inbox/mari_77/photos/p1.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = wPhoto.Write([]byte("zipjpg"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}

	listing, err := BrowseDirectory(tmp, tmp)
	if err != nil {
		t.Fatalf("BrowseDirectory failed: %v", err)
	}
	if len(listing.Entries) != 1 || !listing.Entries[0].IsZip || listing.Entries[0].Name != "facebook-test.zip" {
		t.Fatalf("unexpected listing entries: %+v", listing.Entries)
	}

	store := NewStore(t.TempDir())
	defer store.Close()
	if store.HasSource() {
		t.Fatalf("expected empty temp dir to have no source")
	}

	if err := store.SetSource(zipPath); err != nil {
		t.Fatalf("SetSource(zip) failed: %v", err)
	}
	if !store.HasSource() || !store.SourceInfo().IsZip {
		t.Fatalf("expected active ZIP source, got %+v", store.SourceInfo())
	}

	types, err := store.ListTypes()
	if err != nil || len(types) != 1 || types[0] != "inbox" {
		t.Fatalf("ListTypes = %v, %v", types, err)
	}
	msgs, err := store.LoadMessages("inbox", "mari_77")
	if err != nil || len(msgs) != 1 || msgs[0].Content != "Tere zipist" {
		t.Fatalf("LoadMessages = %+v, %v", msgs, err)
	}

	asset, err := store.OpenMedia("your_facebook_activity/messages/inbox/mari_77/photos/p1.jpg")
	if err != nil {
		t.Fatalf("OpenMedia from zip failed: %v", err)
	}
	gotBytes, _ := io.ReadAll(asset.Reader)
	asset.Close()
	if string(gotBytes) != "zipjpg" {
		t.Fatalf("zip media = %q, want zipjpg", string(gotBytes))
	}

	if a, err := store.OpenMedia("your_facebook_activity/messages/inbox/mari_77/message_1.json"); err == nil {
		a.Close()
		t.Fatalf("expected JSON access in zip to be blocked")
	}
}
