package model

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	defaultMessagesDir = "your_facebook_activity/messages"
	activityRootDir    = "your_facebook_activity"
	plaintextDirName   = "plaintext"
)

var (
	ErrNoMessageFiles = errors.New("message files not found")
	ErrInvalidMedia   = errors.New("invalid media path")
	ErrInvalidSource  = errors.New("facebook messages archive not found at path")
)

var newlineReplacer = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

type SourceInfo struct {
	Path  string
	Label string
	IsZip bool
	Ready bool
}

type MediaAsset struct {
	Reader  io.ReadCloser
	Seeker  io.ReadSeeker
	Name    string
	ModTime time.Time
}

func (m *MediaAsset) Close() error {
	if m == nil || m.Reader == nil {
		return nil
	}
	return m.Reader.Close()
}

type activeSource struct {
	info         SourceInfo
	plaintextDir string

	// Directory-backed fields
	messagesDir string
	mediaRoot   string
	mediaPrefix string
	dirTypes    []string

	// ZIP-backed fields
	zipCloser   *zip.ReadCloser
	zipMsgFiles map[string]map[string][]*zip.File
	zipMedia    map[string]*zip.File
	zipPrefix   string
}

func (a *activeSource) close() {
	if a != nil && a.zipCloser != nil {
		_ = a.zipCloser.Close()
		a.zipCloser = nil
	}
}

type Store struct {
	mu      sync.RWMutex
	appDir  string
	current *activeSource
}

func NewStore(workDir string) *Store {
	s := &Store{appDir: workDir}
	if src, err := openDirectorySource(workDir); err == nil {
		s.current = src
	}
	return s
}

func NewAutoStore(appDir string, candidates ...string) *Store {
	s := &Store{appDir: appDir}
	seen := make(map[string]bool)

	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true

		if src, err := openSourcePath(abs); err == nil {
			s.current = src
			return s
		}
	}

	// Check for a Facebook ZIP archive sitting directly next to the program.
	for dir := range seen {
		if src, err := findZipInDir(dir); err == nil {
			s.current = src
			return s
		}
	}

	return s
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		s.current.close()
		s.current = nil
	}
	return nil
}

func (s *Store) AppDir() string {
	return s.appDir
}

func (s *Store) SourceInfo() SourceInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil {
		return SourceInfo{}
	}
	return s.current.info
}

func (s *Store) HasSource() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current != nil && s.current.info.Ready
}

func (s *Store) SetSource(targetPath string) error {
	trimmed := strings.TrimSpace(targetPath)
	if trimmed == "" {
		return ErrInvalidSource
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return ErrInvalidSource
	}

	next, err := openSourcePath(abs)
	if err != nil {
		return err
	}

	s.mu.Lock()
	prev := s.current
	s.current = next
	s.mu.Unlock()

	if prev != nil {
		prev.close()
	}
	return nil
}

func (s *Store) ListTypes() ([]string, error) {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil {
		return nil, nil
	}

	if src.info.IsZip {
		types := make([]string, 0, len(src.zipMsgFiles))
		for t := range src.zipMsgFiles {
			types = append(types, t)
		}
		slices.Sort(types)
		return types, nil
	}

	return listDirSubfolders(src.messagesDir)
}

func (s *Store) ListChats(msgType string) ([]ChatOption, error) {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil || msgType == "" {
		return nil, nil
	}

	if src.info.IsZip {
		chatMap := src.zipMsgFiles[msgType]
		chats := make([]ChatOption, 0, len(chatMap))
		for folder := range chatMap {
			chats = append(chats, ChatOption{
				Folder: folder,
				Label:  FormatChatLabel(folder),
			})
		}
		slices.SortFunc(chats, func(a, b ChatOption) int {
			return cmp.Compare(a.Folder, b.Folder)
		})
		return chats, nil
	}

	folders, err := listDirSubfolders(filepath.Join(src.messagesDir, msgType))
	if err != nil {
		return nil, err
	}
	chats := make([]ChatOption, 0, len(folders))
	for _, folder := range folders {
		chats = append(chats, ChatOption{
			Folder: folder,
			Label:  FormatChatLabel(folder),
		})
	}
	return chats, nil
}

func (s *Store) ChatTargetDir(msgType, chat string) string {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil {
		return ""
	}
	if src.info.IsZip {
		return path.Join(src.zipPrefix, msgType, chat)
	}
	return filepath.ToSlash(filepath.Join(src.messagesDir, msgType, chat))
}

func (s *Store) PlaintextPath(msgType, chat string) string {
	return filepath.ToSlash(filepath.Join(plaintextDirName, msgType+"_"+chat+".txt"))
}

func (s *Store) PlaintextExists(msgType, chat string) bool {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil {
		return false
	}
	_, err := os.Stat(filepath.Join(src.plaintextDir, msgType+"_"+chat+".txt"))
	return err == nil
}

func (s *Store) HasMessageFiles(msgType, chat string) (bool, error) {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil {
		return false, nil
	}

	if src.info.IsZip {
		return len(src.zipMsgFiles[msgType][chat]) > 0, nil
	}
	files, err := globMessageFiles(filepath.Join(src.messagesDir, msgType, chat))
	if err != nil {
		return false, err
	}
	return len(files) > 0, nil
}

func (s *Store) LoadMessages(msgType, chat string) ([]Message, error) {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil {
		return nil, ErrNoMessageFiles
	}

	var messages []Message
	if src.info.IsZip {
		zfiles := src.zipMsgFiles[msgType][chat]
		if len(zfiles) == 0 {
			return nil, ErrNoMessageFiles
		}
		for _, zf := range zfiles {
			rc, err := zf.Open()
			if err != nil {
				return nil, err
			}
			raw, readErr := io.ReadAll(rc)
			_ = rc.Close()
			if readErr != nil {
				return nil, readErr
			}
			parsed, err := decodeMessageFile(raw)
			if err != nil {
				return nil, err
			}
			messages = append(messages, parsed...)
		}
	} else {
		files, err := globMessageFiles(filepath.Join(src.messagesDir, msgType, chat))
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, ErrNoMessageFiles
		}
		for _, file := range files {
			raw, readErr := os.ReadFile(file)
			if readErr != nil {
				return nil, readErr
			}
			parsed, err := decodeMessageFile(raw)
			if err != nil {
				return nil, err
			}
			messages = append(messages, parsed...)
		}
	}

	slices.SortStableFunc(messages, func(a, b Message) int {
		return cmp.Compare(a.TimestampMS, b.TimestampMS)
	})
	return messages, nil
}

func (s *Store) WritePlaintext(msgType, chat string, messages []Message) (string, error) {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil || len(messages) == 0 {
		return "", nil
	}

	if err := os.MkdirAll(src.plaintextDir, 0o755); err != nil {
		return "", err
	}

	var b strings.Builder
	for _, m := range messages {
		date := time.UnixMilli(m.TimestampMS).Format("2006-01-02 15:04:05")
		parts := make([]string, 0, 1+len(m.Photos)+len(m.Videos)+len(m.Files)+1)
		if m.Content != "" {
			parts = append(parts, m.Content)
		}
		for _, p := range m.Photos {
			parts = append(parts, "[Foto: "+p.URI+"]")
		}
		for _, v := range m.Videos {
			parts = append(parts, "[Video: "+v.URI+"]")
		}
		for _, f := range m.Files {
			parts = append(parts, "[Fail: "+f.URI+"]")
		}
		if m.Share != nil && m.Share.Link != "" {
			parts = append(parts, "[Link: "+m.Share.Link+"]")
		}

		text := newlineReplacer.Replace(strings.Join(parts, " "))
		fmt.Fprintf(&b, "%s(%s): %s\n", m.SenderName, date, text)
	}

	relPath := s.PlaintextPath(msgType, chat)
	fullPath := filepath.Join(src.plaintextDir, msgType+"_"+chat+".txt")
	if err := os.WriteFile(fullPath, []byte(b.String()), 0o644); err != nil {
		return "", err
	}
	return relPath, nil
}

// OpenMedia safely opens a media file within the active directory or ZIP export, blocking traversal and JSON leaks.
func (s *Store) OpenMedia(reqURI string) (*MediaAsset, error) {
	s.mu.RLock()
	src := s.current
	s.mu.RUnlock()
	if src == nil || reqURI == "" || strings.ContainsRune(reqURI, '\x00') {
		return nil, ErrInvalidMedia
	}

	cleaned := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(reqURI, "\\", "/")), "/")
	if cleaned == "" || cleaned == "." || strings.HasSuffix(strings.ToLower(cleaned), ".json") {
		return nil, ErrInvalidMedia
	}

	if src.info.IsZip {
		zf := lookupZipMedia(src, cleaned)
		if zf == nil {
			return nil, ErrInvalidMedia
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		return &MediaAsset{
			Reader:  rc,
			Name:    path.Base(zf.Name),
			ModTime: zf.Modified,
		}, nil
	}

	rel := resolveRelativeMedia(src, cleaned)
	if rel == "" {
		return nil, ErrInvalidMedia
	}
	file, info, err := openInRoot(src.mediaRoot, rel)
	if err != nil {
		return nil, err
	}
	return &MediaAsset{
		Reader:  file,
		Seeker:  file,
		Name:    info.Name(),
		ModTime: info.ModTime(),
	}, nil
}

func openSourcePath(absPath string) (*activeSource, error) {
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, ErrInvalidSource
	}
	if !info.IsDir() {
		if strings.EqualFold(filepath.Ext(absPath), ".zip") {
			return openZipSource(absPath)
		}
		return nil, ErrInvalidSource
	}
	return openDirectorySource(absPath)
}

func openDirectorySource(absDir string) (*activeSource, error) {
	messagesDir, mediaRoot, mediaPrefix, plaintextDir, ok := resolveDirectoryLayout(absDir)
	if !ok {
		return nil, ErrInvalidSource
	}
	types, err := listDirSubfolders(messagesDir)
	if err != nil || len(types) == 0 {
		return nil, ErrInvalidSource
	}

	return &activeSource{
		info: SourceInfo{
			Path:  absDir,
			Label: filepath.Base(absDir),
			IsZip: false,
			Ready: true,
		},
		plaintextDir: plaintextDir,
		messagesDir:  messagesDir,
		mediaRoot:    mediaRoot,
		mediaPrefix:  mediaPrefix,
		dirTypes:     types,
	}, nil
}

func resolveDirectoryLayout(absDir string) (messagesDir, mediaRoot, mediaPrefix, plaintextDir string, ok bool) {
	// 1. Standard export root containing your_facebook_activity/messages
	if cand := filepath.Join(absDir, defaultMessagesDir); hasMessageTypes(cand) {
		return cand, filepath.Join(absDir, activityRootDir), activityRootDir + "/", filepath.Join(absDir, plaintextDirName), true
	}
	// 2. Selected your_facebook_activity directly (contains messages/)
	if cand := filepath.Join(absDir, "messages"); hasMessageTypes(cand) {
		parent := filepath.Dir(absDir)
		if filepath.Base(absDir) == activityRootDir {
			return cand, absDir, activityRootDir + "/", filepath.Join(parent, plaintextDirName), true
		}
		// Older export root containing messages/
		return cand, cand, "messages/", filepath.Join(absDir, plaintextDirName), true
	}
	// 3. Selected messages/ directly (contains inbox or e2ee_cutover)
	if isDir(filepath.Join(absDir, "e2ee_cutover")) || isDir(filepath.Join(absDir, "inbox")) {
		parent := absDir
		if filepath.Base(absDir) == "messages" {
			grandparent := filepath.Dir(absDir)
			if filepath.Base(grandparent) == activityRootDir {
				return absDir, grandparent, activityRootDir + "/", filepath.Join(filepath.Dir(grandparent), plaintextDirName), true
			}
			parent = grandparent
		}
		return absDir, absDir, "", filepath.Join(parent, plaintextDirName), true
	}
	return "", "", "", "", false
}

func hasMessageTypes(messagesDir string) bool {
	if !isDir(messagesDir) {
		return false
	}
	entries, err := os.ReadDir(messagesDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == "inbox" || name == "e2ee_cutover" || name == "archived_threads" || name == "filtered_threads" {
			return true
		}
		// Also accept any type directory containing a chat folder with message_*.json.
		matches, _ := filepath.Glob(filepath.Join(messagesDir, name, "*", "message_*.json"))
		if len(matches) > 0 {
			return true
		}
	}
	return false
}

func openZipSource(absZip string) (*activeSource, error) {
	zr, err := zip.OpenReader(absZip)
	if err != nil {
		return nil, ErrInvalidSource
	}

	msgFiles := make(map[string]map[string][]*zip.File)
	mediaMap := make(map[string]*zip.File)
	detectedPrefix := ""

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Name, "\\", "/")), "/")
		if name == "" || name == "." {
			continue
		}

		if !strings.HasSuffix(strings.ToLower(name), ".json") {
			mediaMap[name] = f
		}

		prefix, msgType, chat, isMsg := parseZipMessagePath(name)
		if !isMsg {
			continue
		}
		if detectedPrefix == "" {
			detectedPrefix = prefix
		}
		if msgFiles[msgType] == nil {
			msgFiles[msgType] = make(map[string][]*zip.File)
		}
		msgFiles[msgType][chat] = append(msgFiles[msgType][chat], f)
	}

	if len(msgFiles) == 0 {
		_ = zr.Close()
		return nil, ErrInvalidSource
	}

	for _, chats := range msgFiles {
		for chat, list := range chats {
			slices.SortFunc(list, func(a, b *zip.File) int {
				return cmp.Compare(a.Name, b.Name)
			})
			chats[chat] = list
		}
	}

	return &activeSource{
		info: SourceInfo{
			Path:  absZip,
			Label: filepath.Base(absZip),
			IsZip: true,
			Ready: true,
		},
		plaintextDir: filepath.Join(filepath.Dir(absZip), plaintextDirName),
		zipCloser:    zr,
		zipMsgFiles:  msgFiles,
		zipMedia:     mediaMap,
		zipPrefix:    detectedPrefix,
	}, nil
}

func parseZipMessagePath(cleanedName string) (prefix, msgType, chat string, ok bool) {
	base := path.Base(cleanedName)
	if !strings.HasPrefix(base, "message_") || !strings.HasSuffix(base, ".json") {
		return "", "", "", false
	}

	for _, candidate := range []string{defaultMessagesDir + "/", "messages/"} {
		if rest, found := strings.CutPrefix(cleanedName, candidate); found {
			parts := strings.Split(rest, "/")
			if len(parts) == 3 {
				return strings.TrimSuffix(candidate, "/"), parts[0], parts[1], true
			}
		}
	}

	parts := strings.Split(cleanedName, "/")
	if len(parts) == 3 {
		return "", parts[0], parts[1], true
	}
	return "", "", "", false
}

func findZipInDir(dir string) (*activeSource, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".zip") {
			continue
		}
		if src, openErr := openZipSource(filepath.Join(dir, entry.Name())); openErr == nil {
			return src, nil
		}
	}
	return nil, ErrInvalidSource
}

func lookupZipMedia(src *activeSource, cleaned string) *zip.File {
	if zf, ok := src.zipMedia[cleaned]; ok {
		return zf
	}
	if rest, ok := strings.CutPrefix(cleaned, defaultMessagesDir+"/"); ok {
		if zf, found := src.zipMedia[path.Join(src.zipPrefix, rest)]; found {
			return zf
		}
	}
	if rest, ok := strings.CutPrefix(cleaned, "messages/"); ok {
		if zf, found := src.zipMedia[path.Join(src.zipPrefix, rest)]; found {
			return zf
		}
	}
	return nil
}

func resolveRelativeMedia(src *activeSource, cleaned string) string {
	if src.mediaPrefix != "" {
		if rel, ok := strings.CutPrefix(cleaned, src.mediaPrefix); ok && rel != "" {
			return rel
		}
		if src.mediaPrefix == "messages/" {
			if rel, ok := strings.CutPrefix(cleaned, defaultMessagesDir+"/"); ok && rel != "" {
				return rel
			}
		}
		return ""
	}

	rel := strings.TrimPrefix(cleaned, defaultMessagesDir+"/")
	rel = strings.TrimPrefix(rel, "messages/")
	firstSeg, _, _ := strings.Cut(rel, "/")
	if !slices.Contains(src.dirTypes, firstSeg) {
		return ""
	}
	return rel
}

func decodeMessageFile(raw []byte) ([]Message, error) {
	var parsed MessageFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	result := make([]Message, 0, len(parsed.Messages))
	for _, m := range parsed.Messages {
		result = append(result, NormalizeMessage(m))
	}
	return result, nil
}

func listDirSubfolders(dirPath string) ([]string, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

func openInRoot(rootDir, relPath string) (*os.File, os.FileInfo, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()

	file, err := root.Open(relPath)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		file.Close()
		return nil, nil, ErrInvalidMedia
	}
	return file, info, nil
}

func globMessageFiles(chatDir string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(chatDir, "message_*.json"))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	return files, nil
}

func isDir(dirPath string) bool {
	info, err := os.Stat(dirPath)
	return err == nil && info.IsDir()
}
