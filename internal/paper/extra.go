package paper

// Extra chapters: ready-made XHTML pages from other local tools, such as
// the "My Portfolio" page of market-analyst, printed as their own chapters
// before the colophon (config: paper.extra_chapters). They cost no tokens
// and never fail a run: a missing, stale or malformed file is skipped with
// a log line.

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/RafaelXokito/daily-brief/internal/config"
	"github.com/RafaelXokito/daily-brief/internal/epub"
)

// maxExtraChapterBytes caps one extra chapter's file.
const maxExtraChapterBytes = 2 << 20

var (
	bodyRE  = regexp.MustCompile(`(?is)<body[^>]*>(.*)</body\s*>`)
	styleRE = regexp.MustCompile(`(?is)<style[^>]*>.*?</style\s*>`)
	headRE  = regexp.MustCompile(`(?is)<head[^>]*>(.*?)</head\s*>`)
)

// extraChapters loads the configured extra chapters that are fresh at now,
// named extra1.xhtml, extra2.xhtml, ... in config order.
func extraChapters(cfg []config.ExtraChapter, now time.Time, logf func(string, ...any)) []epub.Chapter {
	var out []epub.Chapter
	for _, e := range cfg {
		ch, err := loadExtraChapter(e, now)
		if err != nil {
			logf("skipping extra chapter %q: %v", e.Title, err)
			continue
		}
		ch.File = fmt.Sprintf("extra%d.xhtml", len(out)+1)
		out = append(out, ch)
		logf("adding extra chapter %q", e.Title)
	}
	return out
}

func loadExtraChapter(e config.ExtraChapter, now time.Time) (epub.Chapter, error) {
	path := expandHome(strings.TrimSpace(e.File))
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return epub.Chapter{}, fmt.Errorf("%s does not exist", path)
	} else if err != nil {
		return epub.Chapter{}, err
	}
	if !fi.Mode().IsRegular() {
		return epub.Chapter{}, fmt.Errorf("%s is not a regular file", path)
	}
	if fi.Size() > maxExtraChapterBytes {
		return epub.Chapter{}, fmt.Errorf("%s is larger than %d bytes", path, maxExtraChapterBytes)
	}
	if age := now.Sub(fi.ModTime()); age > e.MaxAge() {
		return epub.Chapter{}, fmt.Errorf("%s is %s old, over the %s limit", path, age.Round(time.Hour), e.MaxAge())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return epub.Chapter{}, err
	}
	body, head := splitXHTML(string(data))
	if strings.TrimSpace(body) == "" {
		return epub.Chapter{}, fmt.Errorf("%s has no body", path)
	}
	if err := wellFormed(head + body); err != nil {
		return epub.Chapter{}, fmt.Errorf("%s is not well-formed XHTML: %v", path, err)
	}
	return epub.Chapter{TOCTitle: clean(e.Title), Body: body, Head: head}, nil
}

// splitXHTML returns what a document's <body> holds and the <style>
// elements of its <head>. A fragment with no <body> is the body itself.
func splitXHTML(doc string) (body, head string) {
	m := bodyRE.FindStringSubmatch(doc)
	if m == nil {
		return doc, ""
	}
	if h := headRE.FindStringSubmatch(doc); h != nil {
		head = strings.Join(styleRE.FindAllString(h[1], -1), "\n")
	}
	return m[1], head
}

// wellFormed checks that s parses as XML content, so one bad file cannot
// break the whole book on the reader.
func wellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader("<x>" + s + "</x>"))
	d.Strict = true
	d.Entity = xml.HTMLEntity
	for {
		if _, err := d.Token(); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// withExtras puts extras just before the colophon, the last page.
func withExtras(pages, extras []epub.Chapter) []epub.Chapter {
	if len(extras) == 0 || len(pages) == 0 {
		return pages
	}
	out := append([]epub.Chapter{}, pages[:len(pages)-1]...)
	out = append(out, extras...)
	return append(out, pages[len(pages)-1])
}
