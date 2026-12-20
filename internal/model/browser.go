package model

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type QuickLink struct {
	Label string
	Path  string
}

type BrowseEntry struct {
	Name          string
	Path          string
	IsDir         bool
	IsZip         bool
	IsFacebookDir bool
}

type BrowseListing struct {
	CurrentDir       string
	ParentDir        string
	CanSelectCurrent bool
	QuickLinks       []QuickLink
	Entries          []BrowseEntry
}

func DefaultBrowseDir(appDir string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, sub := range []string{"Downloads", "Allalaadimised"} {
			cand := filepath.Join(home, sub)
			if isDir(cand) {
				return cand
			}
		}
		if isDir(home) {
			return home
		}
	}
	if appDir != "" && isDir(appDir) {
		return appDir
	}
	return "."
}

func BrowseDirectory(dirPath, appDir string) (BrowseListing, error) {
	target := strings.TrimSpace(dirPath)
	if target == "" {
		target = DefaultBrowseDir(appDir)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return BrowseListing{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return BrowseListing{}, err
	}
	if !info.IsDir() {
		abs = filepath.Dir(abs)
	}

	rawEntries, err := os.ReadDir(abs)
	if err != nil {
		return BrowseListing{}, err
	}

	var dirs []BrowseEntry
	var zips []BrowseEntry

	for _, entry := range rawEntries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(abs, name)
		if entry.IsDir() {
			_, _, _, _, isFB := resolveDirectoryLayout(fullPath)
			dirs = append(dirs, BrowseEntry{
				Name:          name,
				Path:          fullPath,
				IsDir:         true,
				IsFacebookDir: isFB,
			})
			continue
		}
		if strings.EqualFold(filepath.Ext(name), ".zip") {
			zips = append(zips, BrowseEntry{
				Name:  name,
				Path:  fullPath,
				IsZip: true,
			})
		}
	}

	slices.SortFunc(dirs, func(a, b BrowseEntry) int {
		if a.IsFacebookDir != b.IsFacebookDir {
			if a.IsFacebookDir {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	slices.SortFunc(zips, func(a, b BrowseEntry) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	parent := filepath.Dir(abs)
	if parent == abs {
		parent = ""
	}
	_, _, _, _, canSelect := resolveDirectoryLayout(abs)

	return BrowseListing{
		CurrentDir:       abs,
		ParentDir:        parent,
		CanSelectCurrent: canSelect,
		QuickLinks:       buildQuickLinks(appDir),
		Entries:          append(dirs, zips...),
	}, nil
}

func buildQuickLinks(appDir string) []QuickLink {
	var links []QuickLink
	seen := make(map[string]bool)
	add := func(label, p string) {
		if p == "" {
			return
		}
		abs, err := filepath.Abs(p)
		if err != nil || seen[abs] || !isDir(abs) {
			return
		}
		seen[abs] = true
		links = append(links, QuickLink{Label: label, Path: abs})
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, sub := range []string{"Downloads", "Allalaadimised"} {
			if isDir(filepath.Join(home, sub)) {
				add("Allalaadimised", filepath.Join(home, sub))
				break
			}
		}
		add("Kodu", home)
		for _, sub := range []string{"Desktop", "Töölaud"} {
			if isDir(filepath.Join(home, sub)) {
				add("Töölaud", filepath.Join(home, sub))
				break
			}
		}
	}
	add("Programmi kaust", appDir)

	if runtime.GOOS == "windows" {
		for letter := 'C'; letter <= 'Z'; letter++ {
			drive := string(letter) + `:\`
			if isDir(drive) {
				add(drive, drive)
			}
		}
	}

	return links
}
