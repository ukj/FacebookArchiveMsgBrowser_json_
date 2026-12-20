package view

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/http"

	"fbMessages/internal/model"
)

//go:embed templates/*.html static/*
var assets embed.FS

type PickerView struct {
	BrowseAction     string
	CurrentDir       string
	ParentURL        string
	CanSelectCurrent bool
	QuickLinks       []QuickLinkView
	Entries          []BrowseEntryView
	Error            string
}

type QuickLinkView struct {
	Label string
	URL   string
}

type BrowseEntryView struct {
	Name          string
	Path          string
	OpenURL       string
	IsDir         bool
	IsZip         bool
	IsFacebookDir bool
}

type PageData struct {
	Source        model.SourceInfo
	MissingSource bool
	Picker        *PickerView
	Types         []string
	SelectedType  string
	Chats         []model.ChatOption
	SelectedChat  string
	Query         string
	Context       int
	SavedNotice   string
	Error         string
	MatchCount    int
	TotalMessages int
	ShownCount    int
	Months        []model.MonthOption
	SelectedMonth string
	PrevMonthURL  string
	NextMonthURL  string
	Groups        []MessageGroupView
}

type SourcePageData struct {
	Source model.SourceInfo
	Picker PickerView
}

type HelpPageData struct {
	Source model.SourceInfo
	AppDir string
}

type MessageGroupView struct {
	Messages []MessageRowView
}

type MessageRowView struct {
	Sender        string
	FormattedDate string
	IsMatch       bool
	Content       string
	Photos        []string
	Videos        []string
	ShareLink     string
}

type Renderer struct {
	indexTmpl  *template.Template
	sourceTmpl *template.Template
	helpTmpl   *template.Template
	staticFS   fs.FS
}

func NewRenderer() (*Renderer, error) {
	indexTmpl, err := template.ParseFS(assets, "templates/index.html", "templates/picker.html")
	if err != nil {
		return nil, err
	}
	sourceTmpl, err := template.ParseFS(assets, "templates/source.html", "templates/picker.html")
	if err != nil {
		return nil, err
	}
	helpTmpl, err := template.ParseFS(assets, "templates/help.html")
	if err != nil {
		return nil, err
	}
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	return &Renderer{
		indexTmpl:  indexTmpl,
		sourceTmpl: sourceTmpl,
		helpTmpl:   helpTmpl,
		staticFS:   staticFS,
	}, nil
}

func (r *Renderer) StaticHandler() http.Handler {
	return http.FileServerFS(r.staticFS)
}

func (r *Renderer) RenderIndex(w http.ResponseWriter, data PageData) error {
	return renderTemplate(w, r.indexTmpl, data)
}

func (r *Renderer) RenderSource(w http.ResponseWriter, data SourcePageData) error {
	return renderTemplate(w, r.sourceTmpl, data)
}

func (r *Renderer) RenderHelp(w http.ResponseWriter, data HelpPageData) error {
	return renderTemplate(w, r.helpTmpl, data)
}

func renderTemplate(w http.ResponseWriter, tmpl *template.Template, data any) error {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err := buf.WriteTo(w)
	return err
}
