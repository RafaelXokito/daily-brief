package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// DefaultPaperTitle names the paper, and its file, when paper.title is unset.
	DefaultPaperTitle = "The Daily Brief"
	// DefaultPaperFolder is the Dropbox folder Kobo syncs, when
	// paper.dropbox.folder is unset.
	DefaultPaperFolder = "/Apps/Rakuten Kobo"
	// DefaultPaperArchiveFolder is where old editions are moved, when
	// paper.dropbox.archive_folder is unset.
	DefaultPaperArchiveFolder = "/Daily Brief Archive"
	// MaxPaperTitleChars is the longest paper.title, in characters.
	MaxPaperTitleChars = 80
)

// Paper configures the Kobo edition: a daily EPUB delivered to Dropbox.
type Paper struct {
	// TokenBudget is the total tokens one paper aims to spend. Unlike the
	// journal's, it must be positive for `daily-brief paper`: 0 is refused
	// there, not treated as auto.
	TokenBudget int64 `yaml:"token_budget"`
	// Title names the paper and its file; empty means DefaultPaperTitle.
	Title   string       `yaml:"title,omitempty"`
	Dropbox PaperDropbox `yaml:"dropbox,omitempty"`
	// ExtraChapters are ready-made XHTML pages from other local tools
	// (for example a portfolio report), added before the colophon.
	ExtraChapters []ExtraChapter `yaml:"extra_chapters,omitempty"`
}

// DefaultExtraChapterMaxAgeDays is how old an extra chapter's file may be,
// when max_age_days is unset, before the paper leaves it out.
const DefaultExtraChapterMaxAgeDays = 3

// ExtraChapter is one local XHTML file printed as its own chapter. The
// paper skips it, with a log line, when the file is missing, unreadable,
// not well-formed or older than MaxAgeDays.
type ExtraChapter struct {
	// Title is the chapter's entry in the table of contents.
	Title string `yaml:"title"`
	// File is the path of an XHTML document (or a body fragment); a
	// leading ~/ is the home directory.
	File string `yaml:"file"`
	// MaxAgeDays is the oldest file, by modification time, still printed;
	// 0 means DefaultExtraChapterMaxAgeDays.
	MaxAgeDays int `yaml:"max_age_days,omitempty"`
}

// MaxAge is how old the chapter's file may be.
func (e ExtraChapter) MaxAge() time.Duration {
	days := e.MaxAgeDays
	if days <= 0 {
		days = DefaultExtraChapterMaxAgeDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// PaperDropbox is where the paper is delivered. No secret lives here: the
// app key identifies the app, and the refresh token is a systemd credential
// or a file only its owner can read.
type PaperDropbox struct {
	AppKey string `yaml:"app_key,omitempty"`
	// Folder is an absolute Dropbox path; empty means DefaultPaperFolder.
	Folder string `yaml:"folder,omitempty"`
	// ArchiveFolder is an absolute Dropbox path outside Folder that old
	// editions are moved to; empty means DefaultPaperArchiveFolder.
	ArchiveFolder string `yaml:"archive_folder,omitempty"`
	// ArchiveDays deletes archived editions older than this many days; 0
	// keeps them all.
	ArchiveDays int `yaml:"archive_days,omitempty"`
}

// TitleOrDefault is the paper title without surrounding spaces, or
// DefaultPaperTitle when it is unset or blank.
func (p Paper) TitleOrDefault() string {
	if t := strings.TrimSpace(p.Title); t != "" {
		return t
	}
	return DefaultPaperTitle
}

// FolderOrDefault is the Dropbox folder, or DefaultPaperFolder when unset.
func (p Paper) FolderOrDefault() string {
	if p.Dropbox.Folder == "" {
		return DefaultPaperFolder
	}
	return p.Dropbox.Folder
}

// ArchiveFolderOrDefault is the archive folder, or DefaultPaperArchiveFolder
// when unset.
func (p Paper) ArchiveFolderOrDefault() string {
	if p.Dropbox.ArchiveFolder == "" {
		return DefaultPaperArchiveFolder
	}
	return p.Dropbox.ArchiveFolder
}

// insideOrSame reports whether path is dir or below it. Dropbox paths are
// case-insensitive.
func insideOrSame(path, dir string) bool {
	path = strings.ToLower(strings.TrimRight(path, "/")) + "/"
	dir = strings.ToLower(strings.TrimRight(dir, "/")) + "/"
	return strings.HasPrefix(path, dir)
}

// Validate checks the paper section. The title becomes a file name, so it
// may not hold path separators, control or invisible characters.
func (p Paper) Validate() error {
	if p.TokenBudget < 0 {
		return errors.New("config: paper.token_budget must not be negative")
	}
	if n := utf8.RuneCountInString(p.Title); n > MaxPaperTitleChars {
		return fmt.Errorf("config: paper.title is %d characters; keep it to %d", n, MaxPaperTitleChars)
	}
	if strings.ContainsAny(p.Title, `/\`) {
		return errors.New("config: paper.title must not contain / or \\")
	}
	if strings.ContainsFunc(p.Title, func(r rune) bool { return unicode.IsControl(r) || IsInvisible(r) }) {
		return errors.New("config: paper.title must not contain control or invisible characters")
	}
	if f := p.Dropbox.Folder; f != "" && !strings.HasPrefix(f, "/") {
		return fmt.Errorf("config: paper.dropbox.folder must start with /, not %q", f)
	}
	if a := p.Dropbox.ArchiveFolder; a != "" && !strings.HasPrefix(a, "/") {
		return fmt.Errorf("config: paper.dropbox.archive_folder must start with /, not %q", a)
	}
	if insideOrSame(p.ArchiveFolderOrDefault(), p.FolderOrDefault()) {
		return fmt.Errorf("config: paper.dropbox.archive_folder %q must not be the Kobo folder %q or inside it", p.ArchiveFolderOrDefault(), p.FolderOrDefault())
	}
	if p.Dropbox.ArchiveDays < 0 {
		return errors.New("config: paper.dropbox.archive_days must not be negative")
	}
	for i, e := range p.ExtraChapters {
		switch {
		case strings.TrimSpace(e.Title) == "":
			return fmt.Errorf("config: paper.extra_chapters[%d] needs a title", i)
		case strings.ContainsFunc(e.Title, func(r rune) bool { return unicode.IsControl(r) || IsInvisible(r) }):
			return fmt.Errorf("config: paper.extra_chapters[%d].title must not contain control or invisible characters", i)
		case strings.TrimSpace(e.File) == "":
			return fmt.Errorf("config: paper.extra_chapters[%d] needs a file", i)
		case e.MaxAgeDays < 0:
			return fmt.Errorf("config: paper.extra_chapters[%d].max_age_days must not be negative", i)
		}
	}
	return nil
}
