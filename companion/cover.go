package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// CoverFinder looks up a cover online and returns a URL Discord can show
// directly. Sources, in order: Open Library by ISBN, Open Library and Google
// Books by title and author, then by title alone (checked against the
// author), then Apple Books. Results are cached for the session.
type CoverFinder struct {
	Client *http.Client
	// Base URLs, swappable in tests.
	OpenLibrary, OpenLibraryCovers, GoogleBooks, ITunes, Proxy string

	mu    sync.Mutex
	cache map[string]string
}

func NewCoverFinder() *CoverFinder {
	return &CoverFinder{
		Client:            &http.Client{Timeout: 5 * time.Second},
		OpenLibrary:       "https://openlibrary.org",
		OpenLibraryCovers: "https://covers.openlibrary.org",
		GoogleBooks:       "https://www.googleapis.com",
		ITunes:            "https://itunes.apple.com",
		Proxy:             "https://wsrv.nl/",
		cache:             map[string]string{},
	}
}

var isbnPattern = regexp.MustCompile(`^(97[89]\d{10}|\d{9}[\dX])$`)

// ── Matching ────────────────────────────────────────────────────────────────

var accentFold = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a", "ă", "a", "ą", "a",
	"ç", "c", "ć", "c", "č", "c", "ď", "d", "đ", "d",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ē", "e", "ę", "e", "ě", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ī", "i", "ı", "i",
	"ł", "l", "ñ", "n", "ń", "n", "ň", "n",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ø", "o", "ō", "o", "ő", "o",
	"ř", "r", "ś", "s", "š", "s", "ş", "s", "ß", "ss", "ť", "t", "ţ", "t",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ū", "u", "ů", "u", "ű", "u",
	"ý", "y", "ÿ", "y", "ź", "z", "ż", "z", "ž", "z", "æ", "ae", "œ", "oe", "þ", "th",
)

// fold lowercases, removes accents and punctuation, and collapses spaces, so
// "HIS BLACK TONGUE." and "His Black Tongue" compare equal.
func fold(s string) string {
	s = accentFold.Replace(strings.ToLower(s))
	var b strings.Builder
	space := true
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// cleanTitle drops subtitles and stray punctuation: "Xenos: A Novel." → "Xenos".
func cleanTitle(title string) string {
	for _, sep := range []string{":", "(", "[", " - ", " — "} {
		if i := strings.Index(title, sep); i > 0 {
			title = title[:i]
		}
	}
	return strings.TrimRight(strings.TrimSpace(title), ".,;!?·•-—– ")
}

// surname is the last word of the first author, folded: "Mitchell Lüthi" → "luthi".
func surname(author string) string {
	words := strings.Fields(fold(author))
	if len(words) == 0 {
		return ""
	}
	return words[len(words)-1]
}

func titleMatches(found, wanted string) bool {
	f, w := fold(cleanTitle(found)), fold(wanted)
	if f == "" || w == "" {
		return false
	}
	trim := func(s string) string { return strings.TrimPrefix(strings.TrimPrefix(s, "the "), "a ") }
	f, w = trim(f), trim(w)
	return f == w || strings.HasPrefix(f, w+" ") || strings.HasPrefix(w, f+" ")
}

func authorMatches(names []string, wanted string) bool {
	last := surname(wanted)
	if last == "" {
		return true // nothing to check against
	}
	for _, n := range names {
		for _, word := range strings.Fields(fold(n)) {
			if word == last {
				return true
			}
		}
	}
	return false
}

// ── Lookup ──────────────────────────────────────────────────────────────────

// Find returns a cover URL for the book, or "".
func (c *CoverFinder) Find(title string, authors []string, isbn string) string {
	author := ""
	if len(authors) > 0 {
		author = authors[0] // a joined list of names matches nobody
	}
	key := fold(title) + "|" + fold(author) + "|" + isbn
	c.mu.Lock()
	if cover, ok := c.cache[key]; ok {
		c.mu.Unlock()
		return cover
	}
	c.mu.Unlock()

	cover := c.lookup(cleanTitle(title), author, strings.ToUpper(isbn))
	if cover != "" {
		// Discord crops images to a square: pad the portrait cover instead.
		cover = c.Proxy + "?" + url.Values{
			"url": {cover}, "w": {"600"}, "h": {"600"}, "fit": {"contain"},
			"cbg": {"transparent"}, "output": {"png"},
		}.Encode()
	}
	c.mu.Lock()
	c.cache[key] = cover
	c.mu.Unlock()
	return cover
}

func (c *CoverFinder) get(u string, v any) error {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", "DiscoRead/"+Version+" (KOReader Discord status)")
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	if v == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func (c *CoverFinder) lookup(title, author, isbn string) string {
	if isbnPattern.MatchString(isbn) {
		exact := fmt.Sprintf("%s/b/isbn/%s-L.jpg?default=false", c.OpenLibraryCovers, isbn)
		if c.get(exact, nil) == nil {
			return exact
		}
	}
	if title == "" {
		return ""
	}
	if author != "" {
		if cover := c.openLibrary(title, author, true); cover != "" {
			return cover
		}
		if cover := c.googleBooks(title, author, true); cover != "" {
			return cover
		}
	}
	// Title alone finds books listed under another spelling of the author;
	// each result is checked against the title and author before it is used.
	if cover := c.openLibrary(title, author, false); cover != "" {
		return cover
	}
	if cover := c.googleBooks(title, author, false); cover != "" {
		return cover
	}
	return c.appleBooks(title, author)
}

func (c *CoverFinder) openLibrary(title, author string, withAuthor bool) string {
	var res struct {
		Docs []struct {
			Title   string   `json:"title"`
			Authors []string `json:"author_name"`
			CoverI  int      `json:"cover_i"`
		} `json:"docs"`
	}
	q := url.Values{"title": {title}, "limit": {"10"}, "fields": {"title,author_name,cover_i"}}
	if withAuthor {
		q.Set("author", accentFold.Replace(strings.ToLower(author)))
	}
	if c.get(c.OpenLibrary+"/search.json?"+q.Encode(), &res) != nil {
		return ""
	}
	for _, d := range res.Docs {
		if d.CoverI > 0 && titleMatches(d.Title, title) && authorMatches(d.Authors, author) {
			return fmt.Sprintf("%s/b/id/%d-L.jpg", c.OpenLibraryCovers, d.CoverI)
		}
	}
	return ""
}

func (c *CoverFinder) googleBooks(title, author string, withAuthor bool) string {
	var res struct {
		Items []struct {
			Info struct {
				Title   string   `json:"title"`
				Authors []string `json:"authors"`
				Images  struct {
					Thumbnail string `json:"thumbnail"`
				} `json:"imageLinks"`
			} `json:"volumeInfo"`
		} `json:"items"`
	}
	query := `intitle:"` + title + `"`
	if withAuthor {
		query += ` inauthor:"` + surname(author) + `"`
	}
	q := url.Values{"q": {query}, "maxResults": {"10"}, "printType": {"books"}}
	if c.get(c.GoogleBooks+"/books/v1/volumes?"+q.Encode(), &res) != nil {
		return ""
	}
	for _, item := range res.Items {
		thumb := item.Info.Images.Thumbnail
		if thumb != "" && titleMatches(item.Info.Title, title) && authorMatches(item.Info.Authors, author) {
			thumb = strings.Replace(thumb, "http://", "https://", 1)
			return strings.Replace(thumb, "&edge=curl", "", 1)
		}
	}
	return ""
}

func (c *CoverFinder) appleBooks(title, author string) string {
	var res struct {
		Results []struct {
			Title   string `json:"trackName"`
			Artist  string `json:"artistName"`
			Artwork string `json:"artworkUrl100"`
		} `json:"results"`
	}
	q := url.Values{"term": {strings.TrimSpace(title + " " + accentFold.Replace(strings.ToLower(author)))}, "media": {"ebook"}, "limit": {"10"}}
	if c.get(c.ITunes+"/search?"+q.Encode(), &res) != nil {
		return ""
	}
	for _, r := range res.Results {
		if r.Artwork != "" && titleMatches(r.Title, title) && authorMatches([]string{r.Artist}, author) {
			return strings.Replace(r.Artwork, "100x100bb", "600x600bb", 1)
		}
	}
	return ""
}
