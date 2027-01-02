package traffic

import (
	"net/netip"
	"time"
)

// Counting says how to count the visitors of an entrypoint.
type Counting struct {
	// Key makes the fingerprints of the visitors. Each entrypoint has its own: nobody
	// can be followed from one to another.
	Key []byte `json:"key"`
	// Except lists who is not counted.
	Except []netip.Prefix `json:"except,omitempty"`
}

// Visits is what the visitors did since the last reading. Their addresses stay on the
// node, and only in memory.
type Visits struct {
	Views []View `json:"views,omitempty"`
	Flows []Flow `json:"flows,omitempty"`
	// Apart is what is no page seen by somebody, by ID of the entrypoint.
	Apart map[string]Apart `json:"apart,omitempty"`
	// Lost counts what there was no room for: the visitors come first.
	Lost uint64 `json:"lost,omitempty"`
}

// Guest is a visitor, without what says who they are.
type Guest struct {
	Entrypoint string `json:"entrypoint"` // its ID
	// Mark is a fingerprint of the address, in hexadecimal.
	Mark  string `json:"mark"`
	Place Place  `json:"place"`
}

// View is a page that a visitor saw.
type View struct {
	Guest
	Time time.Time `json:"time"`
	Path string    `json:"path"` // without what follows "?"
}

// Flow is what a visitor exchanged in TCP or in UDP.
type Flow struct {
	Guest
	Time     time.Time `json:"time"`
	Sessions int       `json:"sessions"` // that began
	In       uint64    `json:"in"`       // bytes received from the visitor
	Out      uint64    `json:"out"`
}

// Apart counts the requests that are no page seen by somebody.
type Apart struct {
	Robots uint64 `json:"robots"`
	Errors uint64 `json:"errors"`
	Files  uint64 `json:"files"` // what the pages load, and what programs ask for
}

// LocalNetwork stands for the country of a private address.
const LocalNetwork = "local"

// Place is where a visitor probably is. What is not known is empty.
type Place struct {
	Country  string `json:"country,omitempty"` // two letters (ISO 3166), or LocalNetwork
	City     string `json:"city,omitempty"`
	Provider string `json:"provider,omitempty"` // who gives them access to the Internet
}

// PlacesState tells about the base that gives the places.
type PlacesState struct {
	Month     string    `json:"month,omitempty"` // of the base in use, such as 2027-01
	Loading   bool      `json:"loading,omitempty"`
	Failure   string    `json:"failure,omitempty"` // why there is none, or no newer one
	CheckedAt time.Time `json:"checked_at,omitzero"`
}
