// Package catalog describes read-only inventories, independent of acquisition.
package catalog

import "context"

// A Provider is bound to one authorized server. Identifiers are opaque and
// scoped to that server. No transfer or management methods belong here.
type Provider interface {
	Libraries(context.Context) ([]Library, error)
	Browse(context.Context, Library, int) (Page, error)
}

type Library struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // movie, episode or audiobook
}

type Page struct {
	Items []Item `json:"items"`
	Next  *int   `json:"next,omitempty"`
}

type Item struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author,omitempty"`
	Narrator string `json:"narrator,omitempty"`
	Language string `json:"language,omitempty"`
	Abridged *bool  `json:"abridged,omitempty"`
	Series   string `json:"series,omitempty"`
	Season   *int   `json:"season,omitempty"`
	Episode  *int   `json:"episode,omitempty"`
	Year     int    `json:"year,omitempty"`
	// Namespaced references, e.g. tmdb://42, asin://..., isbn://...
	IDs      []string  `json:"ids,omitempty"`
	Versions []Version `json:"versions,omitempty"`
}

type Version struct {
	Resolution string `json:"resolution,omitempty"`
	Codec      string `json:"codec,omitempty"`
	Container  string `json:"container,omitempty"`
}
