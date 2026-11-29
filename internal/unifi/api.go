package unifi

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrSiteSelection means the site to use could not be decided.
var ErrSiteSelection = errors.New("cannot select site")

// ListSites returns all sites.
func (c *Client) ListSites(ctx context.Context) ([]Site, error) {
	return ListAll[Site](ctx, c, "sites", ListOptions{})
}

// ListDevices returns all adopted devices of a site.
func (c *Client) ListDevices(ctx context.Context, siteID string, opts ListOptions) ([]Device, error) {
	return ListAll[Device](ctx, c, SitePath(siteID, "devices"), opts)
}

// ListClients returns all connected clients of a site.
func (c *Client) ListClients(ctx context.Context, siteID string, opts ListOptions) ([]NetClient, error) {
	return ListAll[NetClient](ctx, c, SitePath(siteID, "clients"), opts)
}

// SitePath joins "sites/{siteID}/" and rest, escaping siteID.
func SitePath(siteID, rest string) string {
	return "sites/" + url.PathEscape(siteID) + "/" + strings.TrimPrefix(rest, "/")
}

// ResolveSite picks a site. With want empty it returns the only site, or an
// error listing the choices. Otherwise want is matched against the site's
// id, internalReference or name (case-insensitive).
func (c *Client) ResolveSite(ctx context.Context, want string) (Site, error) {
	sites, err := c.ListSites(ctx)
	if err != nil {
		return Site{}, err
	}
	return PickSite(sites, want)
}

// PickSite is the selection logic of ResolveSite.
func PickSite(sites []Site, want string) (Site, error) {
	want = strings.TrimSpace(want)
	if want == "" {
		switch len(sites) {
		case 0:
			return Site{}, fmt.Errorf("%w: the console has no sites", ErrSiteSelection)
		case 1:
			return sites[0], nil
		default:
			return Site{}, fmt.Errorf("%w: %d sites found, pass --site with one of: %s", ErrSiteSelection, len(sites), describeSites(sites))
		}
	}
	var matches []Site
	for _, s := range sites {
		if strings.EqualFold(s.ID, want) || strings.EqualFold(s.InternalReference, want) || strings.EqualFold(s.Name, want) {
			matches = append(matches, s)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return Site{}, fmt.Errorf("%w: no site matches %q; sites: %s", ErrSiteSelection, want, describeSites(sites))
	default:
		return Site{}, fmt.Errorf("%w: %q matches %d sites, use the id: %s", ErrSiteSelection, want, len(matches), describeSites(matches))
	}
}

func describeSites(sites []Site) string {
	parts := make([]string, 0, len(sites))
	for _, s := range sites {
		parts = append(parts, fmt.Sprintf("%s (%s, ref %s)", s.Name, s.ID, s.InternalReference))
	}
	return strings.Join(parts, "; ")
}
