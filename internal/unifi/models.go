package unifi

import (
	"encoding/json"
	"time"
)

// Typed models cover only the fields ufi displays. Each keeps the original
// JSON in Raw and marshals back to it, so no field is ever dropped.

// Site is an entry from GET /v1/sites.
type Site struct {
	ID                string `json:"id"`
	InternalReference string `json:"internalReference"`
	Name              string `json:"name"`

	Raw json.RawMessage `json:"-"`
}

// Device is an adopted device from GET /v1/sites/{siteId}/devices.
type Device struct {
	ID                string   `json:"id"`
	MACAddress        string   `json:"macAddress"`
	IPAddress         string   `json:"ipAddress"`
	Name              string   `json:"name"`
	Model             string   `json:"model"`
	State             string   `json:"state"`
	Supported         bool     `json:"supported"`
	FirmwareVersion   string   `json:"firmwareVersion"`
	FirmwareUpdatable bool     `json:"firmwareUpdatable"`
	Features          []string `json:"features"`
	Interfaces        []string `json:"interfaces"`

	Raw json.RawMessage `json:"-"`
}

// NetClient is a connected client from GET /v1/sites/{siteId}/clients.
// (Named NetClient to avoid confusion with the API Client.)
type NetClient struct {
	Type           string    `json:"type"`
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ConnectedAt    time.Time `json:"connectedAt"`
	IPAddress      string    `json:"ipAddress"`
	MACAddress     string    `json:"macAddress"`
	UplinkDeviceID string    `json:"uplinkDeviceId"`
	Access         struct {
		Type string `json:"type"`
	} `json:"access"`

	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON keeps the raw object.
func (s *Site) UnmarshalJSON(b []byte) error {
	type plain Site
	return unmarshalKeep(b, (*plain)(s), &s.Raw)
}

// MarshalJSON returns the original object.
func (s Site) MarshalJSON() ([]byte, error) {
	type plain Site
	return marshalRaw(s.Raw, plain(s))
}

// UnmarshalJSON keeps the raw object.
func (d *Device) UnmarshalJSON(b []byte) error {
	type plain Device
	return unmarshalKeep(b, (*plain)(d), &d.Raw)
}

// MarshalJSON returns the original object.
func (d Device) MarshalJSON() ([]byte, error) {
	type plain Device
	return marshalRaw(d.Raw, plain(d))
}

// UnmarshalJSON keeps the raw object.
func (c *NetClient) UnmarshalJSON(b []byte) error {
	type plain NetClient
	return unmarshalKeep(b, (*plain)(c), &c.Raw)
}

// MarshalJSON returns the original object.
func (c NetClient) MarshalJSON() ([]byte, error) {
	type plain NetClient
	return marshalRaw(c.Raw, plain(c))
}

func unmarshalKeep(b []byte, v any, raw *json.RawMessage) error {
	if err := json.Unmarshal(b, v); err != nil {
		return err
	}
	*raw = append(json.RawMessage(nil), b...)
	return nil
}

func marshalRaw(raw json.RawMessage, fallback any) ([]byte, error) {
	if len(raw) > 0 {
		return raw, nil
	}
	return json.Marshal(fallback)
}
