package unifi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// InternalBasePath is the network app's classic, undocumented API
// (/proxy/network/api/s/<site>/...). Unlike the Integration API it has no
// published spec and changes between Network versions, so it is kept out of
// the Resources registry. Requests use the same GET/HEAD-only transport and
// pinned TLS as everything else; ufi never logs in with a password, so
// endpoints that need POST (such as stat/report) are out of reach.
const InternalBasePath = "/proxy/network/api"

// ErrInternalAPI means the classic API answered 2xx but reported an error
// in its envelope.
var ErrInternalAPI = errors.New("internal API error")

// GetInternalRaw performs a GET of path relative to InternalBasePath, such
// as "s/default/stat/sta". Site names here are the site's internal
// reference (e.g. "default"), not its UUID. Only s/<site>/stat/... paths
// are allowed (see CleanInternalPath), and secrets in the response are
// replaced with Redacted before it is returned.
func (c *Client) GetInternalRaw(ctx context.Context, path string, query url.Values) ([]byte, error) {
	body, err := c.get(ctx, c.internal, path, query)
	if err != nil {
		return nil, err
	}
	return redactSecrets(body), nil
}

// Redacted replaces secret values in internal API responses.
const Redacted = "REDACTED"

// secretKey matches the internal API's secret fields: the x_ prefix it uses
// for them (x_authkey, x_vwirekey, x_passphrase, x_ssh_password, ...) and
// common names for keys, tokens and passwords.
var secretKey = regexp.MustCompile(`(?i)^x_|token|passw|passphrase|secret|psk|authkey|credential|key$`)

// notSecret lists names that match secretKey but hold no secret. Anything
// else ending in "key" (apikey, sshkey, privateKey, wg_key) is redacted:
// over-redacting is safe, under-redacting is not.
var notSecret = map[string]bool{"monkey": true, "hotkey": true}

// redactSecrets replaces the value of every secret-named field, at any
// depth, with Redacted. Numbers keep their exact text. A body that is not
// JSON is returned unchanged.
func redactSecrets(body []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return body
	}
	out, err := json.Marshal(redact(v))
	if err != nil {
		return body
	}
	return out
}

func redact(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if secretKey.MatchString(k) && !notSecret[strings.ToLower(k)] && val != nil && val != "" {
				t[k] = Redacted
			} else {
				t[k] = redact(val)
			}
		}
	case []any:
		for i, val := range t {
			t[i] = redact(val)
		}
	}
	return v
}

// InternalSitePath joins "s/{ref}/" and rest, escaping the site reference.
func InternalSitePath(siteRef, rest string) string {
	return "s/" + url.PathEscape(siteRef) + "/" + strings.TrimPrefix(rest, "/")
}

// internalEnvelope is the classic API's response wrapper.
type internalEnvelope[T any] struct {
	Meta struct {
		RC  string `json:"rc"`
		Msg string `json:"msg"`
	} `json:"meta"`
	Data []T `json:"data"`
}

// GetInternal GETs a classic API path and returns its data array.
func GetInternal[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	body, err := c.GetInternalRaw(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	var env internalEnvelope[T]
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("GET %s: decoding response: %w", path, err)
	}
	if env.Meta.RC != "ok" {
		return nil, fmt.Errorf("GET %s: %w: rc %q %s", path, ErrInternalAPI, env.Meta.RC, env.Meta.Msg)
	}
	if env.Data == nil {
		env.Data = []T{}
	}
	return env.Data, nil
}

// StatClients returns stat/sta: connected clients with traffic counters
// and, for wired clients, the switch and port they are on.
func (c *Client) StatClients(ctx context.Context, siteRef string) ([]StatClient, error) {
	return GetInternal[StatClient](ctx, c, InternalSitePath(siteRef, "stat/sta"))
}

// StatDevices returns stat/device: devices with their port tables.
func (c *Client) StatDevices(ctx context.Context, siteRef string) ([]StatDevice, error) {
	return GetInternal[StatDevice](ctx, c, InternalSitePath(siteRef, "stat/device"))
}

// Health returns stat/health: status and throughput per subsystem.
func (c *Client) Health(ctx context.Context, siteRef string) ([]Health, error) {
	return GetInternal[Health](ctx, c, InternalSitePath(siteRef, "stat/health"))
}

// Num is a JSON number that the classic API sometimes sends as a string
// (e.g. "poe_power": "2.34"). Anything that is not a number, such as "",
// null, "N/A" or an object, decodes as 0: the API is undocumented, and one
// odd value must not hide every other row.
type Num float64

// UnmarshalJSON accepts a number or a numeric string; anything else is 0.
func (n *Num) UnmarshalJSON(b []byte) error {
	f, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		f = 0
	}
	*n = Num(f)
	return nil
}

// StatClient is a client from stat/sta. Wireless clients carry tx_bytes and
// friends; wired clients carry the same counters prefixed with "wired-".
type StatClient struct {
	MAC           string `json:"mac"`
	Name          string `json:"name"`
	Hostname      string `json:"hostname"`
	IP            string `json:"ip"`
	IsWired       bool   `json:"is_wired"`
	Network       string `json:"network"`
	ESSID         string `json:"essid"`
	APMAC         string `json:"ap_mac"`
	SwitchMAC     string `json:"sw_mac"`
	SwitchPort    Num    `json:"sw_port"`
	TxBytes       Num    `json:"tx_bytes"`
	RxBytes       Num    `json:"rx_bytes"`
	TxRate        Num    `json:"tx_bytes-r"`
	RxRate        Num    `json:"rx_bytes-r"`
	WiredTxBytes  Num    `json:"wired-tx_bytes"`
	WiredRxBytes  Num    `json:"wired-rx_bytes"`
	WiredTxRate   Num    `json:"wired-tx_bytes-r"`
	WiredRxRate   Num    `json:"wired-rx_bytes-r"`
	LastUplinkMAC string `json:"last_uplink_mac"`

	Raw json.RawMessage `json:"-"`
}

// Traffic returns the client's byte counters and rates (bytes per second),
// from the wired or wireless fields as appropriate.
func (s StatClient) Traffic() (tx, rx, txRate, rxRate float64) {
	if s.IsWired {
		return float64(s.WiredTxBytes), float64(s.WiredRxBytes), float64(s.WiredTxRate), float64(s.WiredRxRate)
	}
	return float64(s.TxBytes), float64(s.RxBytes), float64(s.TxRate), float64(s.RxRate)
}

// StatDevice is a device from stat/device.
type StatDevice struct {
	MAC       string `json:"mac"`
	Name      string `json:"name"`
	Model     string `json:"model"`
	Type      string `json:"type"`
	PortTable []Port `json:"port_table"`

	Raw json.RawMessage `json:"-"`
}

// Port is an entry of a device's port_table.
type Port struct {
	Index     Num    `json:"port_idx"`
	Name      string `json:"name"`
	Up        bool   `json:"up"`
	Enabled   bool   `json:"enable"`
	Speed     Num    `json:"speed"` // Mbit/s
	IsUplink  bool   `json:"is_uplink"`
	TxBytes   Num    `json:"tx_bytes"`
	RxBytes   Num    `json:"rx_bytes"`
	TxRate    Num    `json:"tx_bytes-r"`
	RxRate    Num    `json:"rx_bytes-r"`
	TxPackets Num    `json:"tx_packets"`
	RxPackets Num    `json:"rx_packets"`
	TxErrors  Num    `json:"tx_errors"`
	RxErrors  Num    `json:"rx_errors"`
	TxDropped Num    `json:"tx_dropped"`
	RxDropped Num    `json:"rx_dropped"`
	PoEPower  Num    `json:"poe_power"` // watts

	Raw json.RawMessage `json:"-"`
}

// Health is a subsystem from stat/health (wan, www, lan, wlan, vpn).
type Health struct {
	Subsystem string `json:"subsystem"`
	Status    string `json:"status"`
	NumUser   Num    `json:"num_user"`
	TxRate    Num    `json:"tx_bytes-r"`
	RxRate    Num    `json:"rx_bytes-r"`
	Latency   Num    `json:"latency"`   // ms, www only
	XputDown  Num    `json:"xput_down"` // Mbit/s, www only
	XputUp    Num    `json:"xput_up"`   // Mbit/s, www only
	WANIP     string `json:"wan_ip"`

	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON keeps the raw object.
func (s *StatClient) UnmarshalJSON(b []byte) error {
	type plain StatClient
	return unmarshalKeep(b, (*plain)(s), &s.Raw)
}

// MarshalJSON returns the original object.
func (s StatClient) MarshalJSON() ([]byte, error) {
	type plain StatClient
	return marshalRaw(s.Raw, plain(s))
}

// UnmarshalJSON keeps the raw object.
func (d *StatDevice) UnmarshalJSON(b []byte) error {
	type plain StatDevice
	return unmarshalKeep(b, (*plain)(d), &d.Raw)
}

// MarshalJSON returns the original object.
func (d StatDevice) MarshalJSON() ([]byte, error) {
	type plain StatDevice
	return marshalRaw(d.Raw, plain(d))
}

// UnmarshalJSON keeps the raw object.
func (p *Port) UnmarshalJSON(b []byte) error {
	type plain Port
	return unmarshalKeep(b, (*plain)(p), &p.Raw)
}

// MarshalJSON returns the original object.
func (p Port) MarshalJSON() ([]byte, error) {
	type plain Port
	return marshalRaw(p.Raw, plain(p))
}

// UnmarshalJSON keeps the raw object.
func (h *Health) UnmarshalJSON(b []byte) error {
	type plain Health
	return unmarshalKeep(b, (*plain)(h), &h.Raw)
}

// MarshalJSON returns the original object.
func (h Health) MarshalJSON() ([]byte, error) {
	type plain Health
	return marshalRaw(h.Raw, plain(h))
}
