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
)

// CoverFinder looks up a cover on Open Library, then Apple Books, and returns
// a URL Discord can show directly. Results are cached for the session.
type CoverFinder struct {
	Client *http.Client
	// Base URLs, swappable in tests.
	OpenLibrary, OpenLibraryCovers, ITunes, Proxy string

	mu    sync.Mutex
	cache map[string]string
}

func NewCoverFinder() *CoverFinder {
	return &CoverFinder{
		Client:            &http.Client{Timeout: 5 * time.Second},
		OpenLibrary:       "https://openlibrary.org",
		OpenLibraryCovers: "https://covers.openlibrary.org",
		ITunes:            "https://itunes.apple.com",
		Proxy:             "https://wsrv.nl/",
		cache:             map[string]string{},
	}
}

var isbnPattern = regexp.MustCompile(`^(97[89]\d{10}|\d{9}[\dX])$`)

func (c *CoverFinder) Find(title, author, isbn string) string {
	key := strings.ToLower(title + "|" + author + "|" + isbn)
	c.mu.Lock()
	if cover, ok := c.cache[key]; ok {
		c.mu.Unlock()
		return cover
	}
	c.mu.Unlock()

	cover := c.lookup(title, author, strings.ToUpper(isbn))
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

func shortTitle(title string) string {
	for _, sep := range []string{":", "(", "["} {
		if i := strings.Index(title, sep); i > 0 {
			title = title[:i]
		}
	}
	return strings.TrimSpace(title)
}

func (c *CoverFinder) lookup(title, author, isbn string) string {
	if isbnPattern.MatchString(isbn) {
		exact := fmt.Sprintf("%s/b/isbn/%s-L.jpg?default=false", c.OpenLibraryCovers, isbn)
		if c.get(exact, nil) == nil {
			return exact
		}
	}
	short := shortTitle(title)
	if short == "" {
		return ""
	}

	var ol struct {
		Docs []struct {
			CoverI int `json:"cover_i"`
		} `json:"docs"`
	}
	q := url.Values{"title": {short}, "limit": {"3"}, "fields": {"cover_i"}}
	if author != "" {
		q.Set("author", author)
	}
	if c.get(c.OpenLibrary+"/search.json?"+q.Encode(), &ol) == nil {
		for _, doc := range ol.Docs {
			if doc.CoverI > 0 {
				return fmt.Sprintf("%s/b/id/%d-L.jpg", c.OpenLibraryCovers, doc.CoverI)
			}
		}
	}

	var it struct {
		Results []struct {
			Artwork string `json:"artworkUrl100"`
		} `json:"results"`
	}
	q = url.Values{"term": {strings.TrimSpace(short + " " + author)}, "media": {"ebook"}, "limit": {"3"}}
	if c.get(c.ITunes+"/search?"+q.Encode(), &it) == nil {
		for _, r := range it.Results {
			if r.Artwork != "" {
				return strings.Replace(r.Artwork, "100x100bb", "600x600bb", 1)
			}
		}
	}
	return ""
}
