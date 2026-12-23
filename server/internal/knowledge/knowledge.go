package knowledge

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Doc is a versioned operational runbook available to the assistant and the API.
type Doc struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	SourceURL string `json:"source_url,omitempty"`
	Content   string `json:"content"`
	Bytes     int    `json:"bytes"`
}

// Summary is a bounded runbook listing entry.
type Summary struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	SourceURL string `json:"source_url,omitempty"`
	Bytes     int    `json:"bytes"`
}

// Store indexes read-only runbooks loaded from markdown files.
type Store struct {
	docs   []Doc
	bySlug map[string]Doc
}

var urlRe = regexp.MustCompile(`https://[^\s)>\]]+`)

// Load reads markdown runbooks from dir. Missing directories return an empty store.
func Load(dir string) *Store {
	if strings.TrimSpace(dir) == "" {
		return NewStore(nil)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return NewStore(nil)
	}
	var docs []Doc
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		content := strings.TrimSpace(string(raw))
		if content == "" {
			continue
		}
		slug := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		title := slug
		for _, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "# ") {
				title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
				break
			}
		}
		if len(content) > 12000 {
			content = content[:12000]
		}
		docs = append(docs, Doc{
			Slug:      slug,
			Title:     title,
			SourceURL: extractURL(content),
			Content:   content,
			Bytes:     len(content),
		})
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Slug < docs[j].Slug })
	return NewStore(docs)
}

func extractURL(content string) string {
	if m := urlRe.FindString(content); m != "" {
		return m
	}
	return ""
}

// NewStore builds an indexed store from explicit documents.
func NewStore(docs []Doc) *Store {
	s := &Store{bySlug: make(map[string]Doc, len(docs))}
	for _, d := range docs {
		if d.Slug == "" || strings.TrimSpace(d.Content) == "" {
			continue
		}
		d.Bytes = len(d.Content)
		if d.Title == "" {
			d.Title = d.Slug
		}
		if d.SourceURL == "" {
			d.SourceURL = extractURL(d.Content)
		}
		s.docs = append(s.docs, d)
		s.bySlug[d.Slug] = d
	}
	return s
}

// List returns all runbook summaries.
func (s *Store) List() []Summary {
	if s == nil {
		return []Summary{}
	}
	out := make([]Summary, 0, len(s.docs))
	for _, d := range s.docs {
		out = append(out, Summary{Slug: d.Slug, Title: d.Title, SourceURL: d.SourceURL, Bytes: d.Bytes})
	}
	return out
}

// Get returns a runbook by slug.
func (s *Store) Get(slug string) (Doc, bool) {
	if s == nil {
		return Doc{}, false
	}
	d, ok := s.bySlug[strings.TrimSpace(slug)]
	return d, ok
}

// Search returns the most relevant runbooks for a query using deterministic keyword scoring.
func (s *Store) Search(query string, limit int) []Doc {
	if s == nil || len(s.docs) == 0 || limit <= 0 {
		return nil
	}
	tokens := tokenize(query)
	if len(tokens) == 0 {
		return nil
	}
	type scored struct {
		doc   Doc
		score int
	}
	var matches []scored
	for _, d := range s.docs {
		title := normalize(d.Title + " " + d.Slug)
		body := normalize(d.Content)
		score := 0
		for _, tok := range tokens {
			if strings.Contains(title, tok) {
				score += 6
			}
			if count := strings.Count(body, tok); count > 0 {
				score += 1 + count
				if score > 40 {
					score = 40
				}
			}
		}
		if score > 0 {
			matches = append(matches, scored{doc: d, score: score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]Doc, 0, len(matches))
	for _, m := range matches {
		out = append(out, m.doc)
	}
	return out
}

// ReferenceSnippet formats a bounded citation snippet for AI context.
func ReferenceSnippet(d Doc, maxBytes int) string {
	content := strings.TrimSpace(d.Content)
	if maxBytes > 0 && len(content) > maxBytes {
		content = content[:maxBytes]
	}
	lines := []string{"Title: " + d.Title, "Slug: " + d.Slug}
	if d.SourceURL != "" {
		lines = append(lines, "Official source: "+d.SourceURL)
	}
	lines = append(lines, content)
	return strings.Join(lines, "\n")
}

func tokenize(s string) []string {
	raw := strings.FieldsFunc(normalize(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_'
	})
	seen := make(map[string]struct{})
	var out []string
	for _, tok := range raw {
		for _, part := range strings.Fields(tok) {
			if len(part) < 3 {
				continue
			}
			if _, ok := seen[part]; ok {
				continue
			}
			seen[part] = struct{}{}
			out = append(out, part)
		}
	}
	return out
}

func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
	)
	return replacer.Replace(s)
}
