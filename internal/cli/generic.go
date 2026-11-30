package cli

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

func resourceNames() []string {
	names := make([]string, 0, len(unifi.Resources))
	for i := range unifi.Resources {
		names = append(names, unifi.Resources[i].Name)
	}
	return names
}

func resourcesCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "resources",
		Aliases: []string{"catalog"},
		Short:   "List everything ufi can read",
		Long: `List every read-only resource of the UniFi Network Integration API
(application version ` + unifi.APIVersion + `) that 'ufi list' and 'ufi show' understand.
'ufi list' without a resource prints the same catalog.

SCOPE is "site" for resources under a site, "global" otherwise. DETAIL means
'ufi show <resource> <id>' works; SUBS are extra reads under an item, as in
'ufi show <resource> <id> <sub>'. PARAMS must be passed with --param.

Not available through this API: routes, port forwards, DHCP leases, port
profiles, events and historical statistics.`,
		Example: `  ufi resources
  ufi resources --json`,
		Args: noArgs,
		RunE: func(*cobra.Command, []string) error {
			return printCatalog(g)
		},
	}
}

type catalogEntry struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
	Scope   string   `json:"scope"`
	Path    string   `json:"path"`
	Paged   bool     `json:"paged"`
	Detail  bool     `json:"detail"`
	Subs    []string `json:"subs,omitempty"`
	Params  []string `json:"params,omitempty"`
	Summary string   `json:"summary"`
}

func printCatalog(g *globals) error {
	entries := make([]catalogEntry, 0, len(unifi.Resources))
	for i := range unifi.Resources {
		r := &unifi.Resources[i]
		scope := "global"
		if r.SiteScoped() {
			scope = "site"
		}
		entries = append(entries, catalogEntry{
			Name: r.Name, Aliases: r.Aliases, Scope: scope, Path: r.Path, Paged: r.Paged,
			Detail: r.Detail, Subs: r.SubNames(), Params: r.Params, Summary: r.Summary,
		})
	}
	if g.json {
		return printJSON(g.app.Out, entries)
	}
	rows := make([][]string, 0, len(entries))
	for _, e := range entries {
		detail := ""
		if e.Detail {
			detail = "yes"
		}
		rows = append(rows, []string{e.Name, e.Scope, detail, strings.Join(e.Subs, ","), strings.Join(e.Params, ","), e.Summary})
	}
	return printTable(g.app.Out, []string{"NAME", "SCOPE", "DETAIL", "SUBS", "PARAMS", "SUMMARY"}, rows)
}

// resolveFor returns the site id when r is site-scoped, else "".
func resolveFor(ctx context.Context, g *globals, c *unifi.Client, r *unifi.Resource) (string, error) {
	if !r.SiteScoped() {
		return "", nil
	}
	return g.siteID(ctx, c)
}

func listCmd(g *globals) *cobra.Command {
	var filter string
	var params []string
	cmd := &cobra.Command{
		Use:   "list [resource]",
		Short: "List any resource (networks, firewall policies, WANs, ...)",
		Long: `List all items of a resource, following pagination. Without a resource,
'ufi list' shows the same catalog as 'ufi resources': every resource ufi can
list or show.

Tables show a few useful columns; --json prints the API objects unchanged
(without a resource: the catalog, as in 'ufi resources --json').
Resources that are a single object rather than a list (info, *-ordering)
are always printed as JSON.`,
		Example: `  ufi list
  ufi list firewall-zones
  ufi list firewall-policies --filter "enabled.eq(true)"
  ufi list firewall-policy-ordering --param sourceFirewallZoneId=<id> --param destinationFirewallZoneId=<id>
  ufi list dns-policies --json
  ufi list info`,
		Args:              argsBetween(0, 1),
		ValidArgsFunction: cobra.FixedCompletions(resourceNames(), cobra.ShellCompDirectiveNoFileComp),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return printCatalog(g)
			}
			r, err := unifi.LookupResource(args[0])
			if err != nil {
				return usageError{err}
			}
			query, err := parseParams(params, r)
			if err != nil {
				return err
			}
			if filter != "" && !r.Paged {
				return usagef("--filter only applies to list resources; %s is a single object", r.Name)
			}
			ctx := cmd.Context()
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			siteID, err := resolveFor(ctx, g, c, r)
			if err != nil {
				return err
			}
			if !r.Paged {
				body, err := c.GetRaw(ctx, r.ListPath(siteID), query)
				if err != nil {
					return err
				}
				return printRawJSON(g.app.Out, body)
			}
			items, err := unifi.ListAll[json.RawMessage](ctx, c, r.ListPath(siteID), unifi.ListOptions{Filter: filter, Query: query})
			if err != nil {
				return err
			}
			if g.json {
				return printJSON(g.app.Out, items)
			}
			objs, err := decodeObjects(items)
			if err != nil {
				return err
			}
			if len(objs) == 0 {
				_, err := g.app.Err.Write([]byte("(no " + r.Name + ")\n"))
				return err
			}
			return objectTable(g.app.Out, objs, r.Columns)
		},
	}
	cmd.Flags().StringVar(&filter, "filter", "", filterHelp)
	cmd.Flags().StringArrayVar(&params, "param", nil, "query parameter as key=value (repeatable)")
	return cmd
}

func parseParams(raw []string, r *unifi.Resource) (url.Values, error) {
	q := url.Values{}
	for _, p := range raw {
		k, v, ok := strings.Cut(p, "=")
		if !ok || k == "" {
			return nil, usagef("--param %q: want key=value", p)
		}
		q.Add(k, v)
	}
	var missing []string
	for _, need := range r.Params {
		if q.Get(need) == "" {
			missing = append(missing, need)
		}
	}
	if len(missing) > 0 {
		return nil, usagef("%s needs --param %s=<value>", r.Name, strings.Join(missing, "=<value> --param "))
	}
	return q, nil
}

func showCmd(g *globals) *cobra.Command {
	return alwaysJSON(&cobra.Command{
		Use:   "show <resource> <id> [sub]",
		Short: "Show one item in full (device ports and radios, network subnets, ...)",
		Long: `Show one item of a resource as JSON. Detail objects are nested (ports,
radios, IP configuration), so the output is always JSON (--json has no
effect).

Some resources have sub-reads, e.g. 'stats' for devices; 'ufi resources'
lists them. (The networks 'references' sub-read returns HTTP 500 on UniFi
Network 11.0.104; use 'ufi network-usage' instead.)`,
		Example: `  ufi show devices <device-id>
  ufi show devices <device-id> stats
  ufi show networks <network-id>
  ufi show wifi <broadcast-id>
  ufi show firewall-policies <policy-id>`,
		Args: argsBetween(2, 3),
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return resourceNames(), cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := unifi.LookupResource(args[0])
			if err != nil {
				return usageError{err}
			}
			sub := ""
			if len(args) == 3 {
				sub = args[2]
			}
			// Validate the shape before any network call.
			if _, err := r.ItemPath("x", args[1], sub); err != nil {
				return usageError{err}
			}
			ctx := cmd.Context()
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			siteID, err := resolveFor(ctx, g, c, r)
			if err != nil {
				return err
			}
			p, err := r.ItemPath(siteID, args[1], sub)
			if err != nil {
				return usageError{err}
			}
			body, err := c.GetRaw(ctx, p, nil)
			if err != nil {
				return err
			}
			return printRawJSON(g.app.Out, body)
		},
	}, g)
}

func apiCmd(g *globals) *cobra.Command {
	return alwaysJSON(&cobra.Command{
		Use:   "api <path>",
		Short: "GET any Integration API path (raw) and print the JSON",
		Long: `Raw escape hatch: GET a path relative to /proxy/network/integration/v1
and pretty-print the response, which is always JSON (--json has no effect).
A leading "/" or "v1/" is optional, and a query string is allowed. "{siteId}"
in the path is replaced with the selected site's id (see --site).

Only GET is possible; the client refuses every other method.`,
		Example: `  ufi api info
  ufi api sites
  ufi api 'sites/{siteId}/devices?limit=5'
  ufi api sites/{siteId}/wans`,
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			if _, _, err := unifi.CleanPath(strings.ReplaceAll(path, "{siteId}", "x")); err != nil {
				return usageError{err}
			}
			ctx := cmd.Context()
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if strings.Contains(path, "{siteId}") {
				siteID, err := g.siteID(ctx, c)
				if err != nil {
					return err
				}
				path = strings.ReplaceAll(path, "{siteId}", url.PathEscape(siteID))
			}
			body, err := c.GetRaw(ctx, path, nil)
			if err != nil {
				return err
			}
			return printRawJSON(g.app.Out, body)
		},
	}, g)
}
