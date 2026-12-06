package paper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RafaelXokito/daily-brief/internal/config"
	"github.com/RafaelXokito/daily-brief/internal/epub"
)

const extraDoc = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" lang="en"><head><meta charset="UTF-8"/><title>t</title>
<style type="text/css">.mp h1{font-size:1.6em}</style></head>
<body><section class="mp"><h1>My Portfolio</h1><p>Up 1.2%&nbsp;today.</p>
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 0L10 10"/></svg></section></body></html>`

func writeExtra(t *testing.T, content string, mtime time.Time) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "section.xhtml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExtraChapterFresh(t *testing.T) {
	now := time.Now()
	p := writeExtra(t, extraDoc, now.Add(-10*time.Hour))
	var log strings.Builder
	got := extraChapters([]config.ExtraChapter{{Title: "My Portfolio", File: p}}, now, func(f string, a ...any) {})
	if len(got) != 1 {
		t.Fatalf("got %d chapters, want 1 (%s)", len(got), log.String())
	}
	c := got[0]
	if c.File != "extra1.xhtml" || c.TOCTitle != "My Portfolio" {
		t.Errorf("file/title = %q/%q", c.File, c.TOCTitle)
	}
	if !strings.Contains(c.Body, `<section class="mp">`) || strings.Contains(c.Body, "<body") {
		t.Errorf("body not extracted: %q", c.Body)
	}
	if !strings.Contains(c.Head, ".mp h1") || strings.Contains(c.Head, "<title>") {
		t.Errorf("head should hold only the style: %q", c.Head)
	}
}

func TestExtraChapterSkipped(t *testing.T) {
	now := time.Now()
	cases := map[string]config.ExtraChapter{
		"missing":   {Title: "X", File: filepath.Join(t.TempDir(), "none.xhtml")},
		"stale":     {Title: "X", File: writeExtra(t, extraDoc, now.Add(-73*time.Hour))},
		"malformed": {Title: "X", File: writeExtra(t, "<html><body><p>open</body></html>", now)},
		"empty":     {Title: "X", File: writeExtra(t, "<html><body> </body></html>", now)},
	}
	for name, e := range cases {
		var logged []string
		got := extraChapters([]config.ExtraChapter{e}, now, func(f string, a ...any) { logged = append(logged, f) })
		if len(got) != 0 {
			t.Errorf("%s: got %d chapters, want 0", name, len(got))
		}
		if len(logged) != 1 || !strings.HasPrefix(logged[0], "skipping") {
			t.Errorf("%s: log = %v", name, logged)
		}
	}
}

func TestExtraChapterMaxAge(t *testing.T) {
	now := time.Now()
	p := writeExtra(t, extraDoc, now.Add(-5*24*time.Hour))
	got := extraChapters([]config.ExtraChapter{{Title: "X", File: p, MaxAgeDays: 7}}, now, func(string, ...any) {})
	if len(got) != 1 {
		t.Fatalf("max_age_days 7 should keep a 5-day-old file")
	}
}

func TestWithExtrasBeforeColophon(t *testing.T) {
	pages := []epub.Chapter{{File: "front.xhtml"}, {File: "ch1.xhtml"}, {File: "colophon.xhtml"}}
	got := withExtras(pages, []epub.Chapter{{File: "extra1.xhtml"}})
	var names []string
	for _, c := range got {
		names = append(names, c.File)
	}
	if strings.Join(names, ",") != "front.xhtml,ch1.xhtml,extra1.xhtml,colophon.xhtml" {
		t.Errorf("order = %v", names)
	}
	if len(withExtras(pages, nil)) != 3 {
		t.Errorf("no extras must leave pages alone")
	}
}
