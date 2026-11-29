package unifi

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// MaxPageLimit is the largest page size the API accepts.
const MaxPageLimit = 200

// maxPages stops a misbehaving server from paging forever.
var maxPages = 10_000

// ErrTooManyPages means pagination did not terminate.
var ErrTooManyPages = errors.New("pagination did not terminate")

// Page is the envelope of every list response.
type Page[T any] struct {
	Offset     int `json:"offset"`
	Limit      int `json:"limit"`
	Count      int `json:"count"`
	TotalCount int `json:"totalCount"`
	Data       []T `json:"data"`
}

// ListOptions controls a list walk.
type ListOptions struct {
	// Filter is passed through as the API's filter query parameter.
	Filter string
	// PageSize defaults to MaxPageLimit.
	PageSize int
	// Query holds extra query parameters.
	Query url.Values
}

// ListAll fetches every page of path and returns all items.
func ListAll[T any](ctx context.Context, c *Client, path string, opts ListOptions) ([]T, error) {
	size := opts.PageSize
	if size <= 0 || size > MaxPageLimit {
		size = MaxPageLimit
	}
	var out []T
	offset := 0
	for range maxPages {
		q := url.Values{}
		for k, vs := range opts.Query {
			q[k] = vs
		}
		q.Set("offset", strconv.Itoa(offset))
		q.Set("limit", strconv.Itoa(size))
		if opts.Filter != "" {
			q.Set("filter", opts.Filter)
		}
		var p Page[T]
		if err := c.Get(ctx, path, q, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Data...)
		offset += len(p.Data)
		if len(p.Data) == 0 || offset >= p.TotalCount {
			if out == nil {
				out = []T{}
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("%w after %d pages of %s", ErrTooManyPages, maxPages, path)
}
