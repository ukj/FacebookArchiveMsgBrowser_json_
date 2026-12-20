package controller

import (
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"fbMessages/internal/model"
	"fbMessages/internal/view"
)

const (
	defaultContext = 2
	minContext     = 0
	maxContext     = 20
	preferredType  = "e2ee_cutover"
)

type Controller struct {
	store      *model.Store
	renderer   *view.Renderer
	onActivity func()
}

func New(store *model.Store, renderer *view.Renderer, onActivity func()) *Controller {
	return &Controller{
		store:      store,
		renderer:   renderer,
		onActivity: onActivity,
	}
}

func (c *Controller) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", c.handleIndex)
	mux.HandleFunc("/allikas", c.handleSource)
	mux.HandleFunc("/abi", c.handleHelp)
	mux.HandleFunc("/poll", c.handlePoll)
	mux.Handle("/static/", http.StripPrefix("/static/", c.renderer.StaticHandler()))
	mux.HandleFunc("/media/", c.handleMedia)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.onActivity != nil {
			c.onActivity()
		}
		mux.ServeHTTP(w, r)
	})
}

func (c *Controller) handlePoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Meetod pole lubatud", http.StatusMethodNotAllowed)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *Controller) handleHelp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Meetod pole lubatud", http.StatusMethodNotAllowed)
		return
	}
	data := view.HelpPageData{
		Source: c.store.SourceInfo(),
		AppDir: c.store.AppDir(),
	}
	if err := c.renderer.RenderHelp(w, data); err != nil {
		log.Println("Abi vaate renderdamise viga:", err)
		http.Error(w, "Sisemine serveri viga", http.StatusInternalServerError)
	}
}

func (c *Controller) handleSource(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		picker := c.buildPickerView("/allikas", r.URL.Query().Get("dir"), "")
		data := view.SourcePageData{
			Source: c.store.SourceInfo(),
			Picker: picker,
		}
		if err := c.renderer.RenderSource(w, data); err != nil {
			log.Println("Allika vaate renderdamise viga:", err)
			http.Error(w, "Sisemine serveri viga", http.StatusInternalServerError)
		}
	case http.MethodPost:
		targetPath := strings.TrimSpace(r.FormValue("path"))
		if err := c.store.SetSource(targetPath); err != nil {
			picker := c.buildPickerView(
				"/allikas",
				targetPath,
				"Valitud asukohast ei leitud Facebooki sõnumite arhiivi (kausta 'your_facebook_activity/messages' ega sobivat .zip faili).",
			)
			data := view.SourcePageData{
				Source: c.store.SourceInfo(),
				Picker: picker,
			}
			w.WriteHeader(http.StatusBadRequest)
			if renderErr := c.renderer.RenderSource(w, data); renderErr != nil {
				log.Println("Allika vaate renderdamise viga:", renderErr)
			}
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		http.Error(w, "Meetod pole lubatud", http.StatusMethodNotAllowed)
	}
}

func (c *Controller) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Meetod pole lubatud", http.StatusMethodNotAllowed)
		return
	}
	relURI := strings.TrimPrefix(r.URL.Path, "/media/")
	asset, err := c.store.OpenMedia(relURI)
	if err != nil {
		if errors.Is(err, model.ErrInvalidMedia) || errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "Meediafaili lugemine ebaõnnestus", http.StatusInternalServerError)
		return
	}
	defer asset.Close()

	if asset.Seeker != nil {
		http.ServeContent(w, r, asset.Name, asset.ModTime, asset.Seeker)
		return
	}

	if contentType := mime.TypeByExtension(filepath.Ext(asset.Name)); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, asset.Reader)
}

func (c *Controller) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Meetod pole lubatud", http.StatusMethodNotAllowed)
		return
	}

	if !c.store.HasSource() {
		picker := c.buildPickerView("/", r.URL.Query().Get("dir"), "")
		page := view.PageData{
			MissingSource: true,
			Picker:        &picker,
		}
		if err := c.renderer.RenderIndex(w, page); err != nil {
			log.Println("Vaate renderdamise viga:", err)
			http.Error(w, "Sisemine serveri viga", http.StatusInternalServerError)
		}
		return
	}

	page, err := c.buildPageData(r.URL.Query())
	if err != nil {
		log.Println("Andmete laadimise viga:", err)
		page.Error = "Andmete lugemisel tekkis viga."
	}

	if err := c.renderer.RenderIndex(w, page); err != nil {
		log.Println("Vaate renderdamise viga:", err)
		http.Error(w, "Sisemine serveri viga", http.StatusInternalServerError)
	}
}

func (c *Controller) buildPickerView(baseRoute, requestedDir, errMsg string) view.PickerView {
	dir := strings.TrimSpace(requestedDir)
	if dir == "" {
		if info := c.store.SourceInfo(); info.Ready {
			if info.IsZip {
				dir = filepath.Dir(info.Path)
			} else {
				dir = info.Path
			}
		}
	}

	listing, err := model.BrowseDirectory(dir, c.store.AppDir())
	if err != nil {
		// Fall back to default browse directory if requested path is unreadable.
		fallbackErr := errMsg
		if fallbackErr == "" && dir != "" {
			fallbackErr = "Kausta ei õnnestunud avada: " + dir
		}
		listing, err = model.BrowseDirectory("", c.store.AppDir())
		if err != nil {
			return view.PickerView{
				BrowseAction: baseRoute,
				CurrentDir:   dir,
				Error:        "Kaustade lugemine ebaõnnestus.",
			}
		}
		errMsg = fallbackErr
	}

	quickLinks := make([]view.QuickLinkView, 0, len(listing.QuickLinks))
	for _, ql := range listing.QuickLinks {
		quickLinks = append(quickLinks, view.QuickLinkView{
			Label: ql.Label,
			URL:   buildBrowseURL(baseRoute, ql.Path),
		})
	}

	entries := make([]view.BrowseEntryView, 0, len(listing.Entries))
	for _, entry := range listing.Entries {
		item := view.BrowseEntryView{
			Name:          entry.Name,
			Path:          entry.Path,
			IsDir:         entry.IsDir,
			IsZip:         entry.IsZip,
			IsFacebookDir: entry.IsFacebookDir,
		}
		if entry.IsDir {
			item.OpenURL = buildBrowseURL(baseRoute, entry.Path)
		}
		entries = append(entries, item)
	}

	parentURL := ""
	if listing.ParentDir != "" {
		parentURL = buildBrowseURL(baseRoute, listing.ParentDir)
	}

	return view.PickerView{
		BrowseAction:     baseRoute,
		CurrentDir:       listing.CurrentDir,
		ParentURL:        parentURL,
		CanSelectCurrent: listing.CanSelectCurrent,
		QuickLinks:       quickLinks,
		Entries:          entries,
		Error:            errMsg,
	}
}

func (c *Controller) buildPageData(params url.Values) (view.PageData, error) {
	types, err := c.store.ListTypes()
	if err != nil {
		return view.PageData{}, err
	}

	selectedType := selectType(params.Get("type"), types)
	chats, err := c.store.ListChats(selectedType)
	if err != nil {
		return view.PageData{}, err
	}

	selectedChat := selectChat(params.Get("chat"), chats)
	query := strings.TrimSpace(params.Get("q"))
	contextSize := parseContext(params.Get("context"))

	page := view.PageData{
		Source:       c.store.SourceInfo(),
		Types:        types,
		SelectedType: selectedType,
		Chats:        chats,
		SelectedChat: selectedChat,
		Query:        query,
		Context:      contextSize,
	}

	if selectedChat == "" {
		if query != "" {
			page.Error = "Vali vestlus, millest otsida."
		}
		return page, nil
	}

	hasFiles, err := c.store.HasMessageFiles(selectedType, selectedChat)
	if err != nil {
		return page, err
	}
	if !hasFiles {
		page.Error = "Faili 'message_*.json' ei leitud kaustast: " + c.store.ChatTargetDir(selectedType, selectedChat)
		return page, nil
	}

	needsPlain := !c.store.PlaintextExists(selectedType, selectedChat)
	messages, err := c.store.LoadMessages(selectedType, selectedChat)
	if err != nil {
		return page, err
	}

	if needsPlain && len(messages) > 0 {
		savedPath, saveErr := c.store.WritePlaintext(selectedType, selectedChat, messages)
		if saveErr != nil {
			log.Println("Plaintext salvestamise viga:", saveErr)
		} else if savedPath != "" {
			page.SavedNotice = "Vestlus salvestati faili: " + savedPath
		}
	}

	if query == "" {
		return populateMonthView(page, messages, params.Get("month")), nil
	}

	result := model.SearchMessages(messages, query, contextSize)
	if result.MatchCount == 0 {
		page.Error = "Vasteid ei leitud päringule: " + query
		return page, nil
	}

	page.MatchCount = result.MatchCount
	page.Groups = buildGroups(messages, result)
	return page, nil
}

func populateMonthView(page view.PageData, messages []model.Message, requestedMonth string) view.PageData {
	months := model.ListMonths(messages)
	if len(months) == 0 {
		return page
	}

	selectedIdx := selectMonthIndex(requestedMonth, months)
	selectedMonth := months[selectedIdx].Key
	monthMessages := model.FilterByMonth(messages, selectedMonth)

	page.TotalMessages = len(messages)
	page.ShownCount = len(monthMessages)
	page.Months = months
	page.SelectedMonth = selectedMonth
	if selectedIdx > 0 {
		page.PrevMonthURL = buildMonthURL(page.SelectedType, page.SelectedChat, page.Context, months[selectedIdx-1].Key)
	}
	if selectedIdx < len(months)-1 {
		page.NextMonthURL = buildMonthURL(page.SelectedType, page.SelectedChat, page.Context, months[selectedIdx+1].Key)
	}

	rows := make([]view.MessageRowView, 0, len(monthMessages))
	for _, msg := range monthMessages {
		rows = append(rows, buildMessageRow(msg, false))
	}
	page.Groups = []view.MessageGroupView{{Messages: rows}}
	return page
}

func selectMonthIndex(requested string, months []model.MonthOption) int {
	for i, m := range months {
		if m.Key == requested {
			return i
		}
	}
	return 0
}

func buildMonthURL(msgType, chat string, contextSize int, month string) string {
	q := url.Values{}
	q.Set("type", msgType)
	q.Set("chat", chat)
	q.Set("context", strconv.Itoa(contextSize))
	q.Set("month", month)
	return "/?" + q.Encode()
}

func buildBrowseURL(baseRoute, dirPath string) string {
	q := url.Values{}
	q.Set("dir", dirPath)
	return baseRoute + "?" + q.Encode()
}

func selectType(requested string, available []string) string {
	if requested != "" && slices.Contains(available, requested) {
		return requested
	}
	if slices.Contains(available, preferredType) {
		return preferredType
	}
	if len(available) > 0 {
		return available[0]
	}
	return ""
}

func selectChat(requested string, available []model.ChatOption) string {
	for _, c := range available {
		if c.Folder == requested {
			return requested
		}
	}
	return ""
}

func parseContext(raw string) int {
	if raw == "" {
		return defaultContext
	}
	val, err := strconv.Atoi(raw)
	if err != nil {
		return defaultContext
	}
	return max(minContext, min(maxContext, val))
}

func buildGroups(messages []model.Message, result model.SearchResult) []view.MessageGroupView {
	groups := make([]view.MessageGroupView, 0, len(result.Ranges))
	for _, r := range result.Ranges {
		rows := make([]view.MessageRowView, 0, r.End-r.Start+1)
		for i := r.Start; i <= r.End; i++ {
			rows = append(rows, buildMessageRow(messages[i], result.Matches[i]))
		}
		groups = append(groups, view.MessageGroupView{Messages: rows})
	}
	return groups
}

func buildMessageRow(msg model.Message, isMatch bool) view.MessageRowView {
	row := view.MessageRowView{
		Sender:        msg.SenderName,
		FormattedDate: time.UnixMilli(msg.TimestampMS).Format("02.01.2006 15:04:05"),
		IsMatch:       isMatch,
		Content:       msg.Content,
		Photos:        buildMediaURLs(msg.Photos),
		Videos:        buildMediaURLs(msg.Videos),
	}
	if msg.Share != nil {
		row.ShareLink = msg.Share.Link
	}
	return row
}

func buildMediaURLs(items []model.MediaItem) []string {
	if len(items) == 0 {
		return nil
	}
	urls := make([]string, 0, len(items))
	for _, item := range items {
		if item.URI == "" {
			continue
		}
		urls = append(urls, "/media/"+escapePathSegments(item.URI))
	}
	return urls
}

func escapePathSegments(rawPath string) string {
	segments := strings.Split(strings.TrimPrefix(rawPath, "/"), "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return strings.Join(segments, "/")
}
