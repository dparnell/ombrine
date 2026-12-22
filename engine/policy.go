package engine

import (
	"errors"
	"net/url"
	"strings"

	"browser/netload"
)

// Scheme policy for navigations and subresource loads (see SECURITY.md).
//
// A request is "browser-initiated" when it has no initiator document: the
// address bar, bookmarks, history traversal and reload. Everything a page
// starts (links, forms, location, meta refresh, frames, target=_blank and
// subresources) carries the initiating document's URL and is checked here.

var (
	errBlockedScheme   = errors.New("not allowed to load this URL from a web page")
	errBlockedInternal = errors.New("internal pages can only be opened from the address bar")
	errBlockedFile     = errors.New("not allowed to load local resource")
	errBlockedDataTop  = errors.New("not allowed to navigate the top frame to a data: URL")
)

// aboutName returns the name of an about: URL ("blank", "srcdoc",
// "search", ...), lower-cased, without query or fragment.
func aboutName(u *url.URL) string {
	if u == nil || !strings.EqualFold(u.Scheme, "about") {
		return ""
	}
	s := u.Opaque
	if s == "" {
		s = u.Path
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(s)
}

// isInternalPage reports whether u is a browser-internal page (any about:
// URL other than about:blank and about:srcdoc). Internal pages run without
// scripts in an opaque origin.
func isInternalPage(u *url.URL) bool {
	if u == nil || !strings.EqualFold(u.Scheme, "about") {
		return false
	}
	switch aboutName(u) {
	case "blank", "srcdoc":
		return false
	}
	return true
}

// navigationAllowed checks a navigation of a top-level (topLevel) or frame
// browsing context to u started by the document at initiator. A nil
// initiator is a browser-initiated navigation and is always allowed.
func navigationAllowed(initiator, u *url.URL, topLevel bool) error {
	if initiator == nil || u == nil {
		return nil
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "blob", "javascript":
		return nil
	case "data":
		if topLevel {
			// Chrome: renderer-initiated top-level navigations to data:
			// URLs are blocked (phishing); frames may load them.
			return errBlockedDataTop
		}
		return nil
	case "file":
		if strings.EqualFold(initiator.Scheme, "file") {
			return nil
		}
		return errBlockedFile
	case "about":
		switch aboutName(u) {
		case "blank":
			return nil
		case "srcdoc":
			if topLevel {
				return errBlockedScheme
			}
			return nil
		case "search":
			// an internal page may link to further result pages
			if topLevel && isInternalPage(initiator) {
				return nil
			}
		}
		return errBlockedInternal
	}
	// view-source:, chrome-ish internal schemes and unknown schemes
	return errBlockedScheme
}

// subresourceAllowed checks a subresource load (script, style, image,
// font, fetch, iframe document) of u by the document at initiator.
// data: and blob: are allowed (as in Chrome, including data: scripts);
// file: only from file: documents; about: only about:blank.
func subresourceAllowed(initiator, u *url.URL) error {
	if initiator == nil || u == nil {
		return nil
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "data", "blob":
		return nil
	case "file":
		if strings.EqualFold(initiator.Scheme, "file") {
			return nil
		}
		return errBlockedFile
	case "about":
		if aboutName(u) == "blank" {
			return nil
		}
		return errBlockedInternal
	}
	return errBlockedScheme
}

// policyURL is the URL the policy checks use as initiator for loads by ds:
// about:blank / about:srcdoc frames act for the document that created them.
func (ds *docState) policyURL() *url.URL {
	d := ds
	for i := 0; d != nil && i < 64; i++ {
		if d.parent == nil || !strings.EqualFold(d.url.Scheme, "about") || isInternalPage(d.url) {
			return d.url
		}
		d = d.parent
	}
	return ds.url
}

// redactURL shortens a URL for console messages.
func redactURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	s := u.Redacted()
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

// openTab hands a page-initiated new-tab navigation (target=_blank,
// middle click) to Config.OnOpenTab as an absolute URL, after the
// top-level navigation policy check: the UI treats the URL like typed
// input, so it must never see a URL the page could not navigate to.
func (ds *docState) openTab(href string) {
	p := ds.p
	if p.cfg.OnOpenTab == nil {
		return
	}
	u, err := netload.Resolve(ds.baseURL(), href)
	if err != nil || u == nil {
		return
	}
	if strings.EqualFold(u.Scheme, "javascript") {
		return
	}
	if err := navigationAllowed(ds.url, u, true); err != nil {
		p.console("error", err.Error()+": "+redactURL(u))
		return
	}
	p.cfg.OnOpenTab(u.String())
}
