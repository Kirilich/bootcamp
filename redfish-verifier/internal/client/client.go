package client

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	AuthHeader string // "Authorization" or "X-Auth-Token"
	token      string

	basicUser string
	basicPass string
	useBasic  bool
}

func New(baseURL string, insecureSkipVerify bool, authHeader string) *Client {
	tr := &http.Transport{}
	if insecureSkipVerify {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: 30 * time.Second, Transport: tr},
		AuthHeader: authHeader,
	}
}

func (c *Client) SetToken(token string) { c.token = token }

// Login performs the standard Redfish session-auth POST and stores the
// returned token for use on subsequent requests. It looks for the token in
// the X-Auth-Token response header first (per the Redfish spec), then falls
// back to a "token" field in the JSON body (seen on some emulators).
func (c *Client) Login(username, password string) error {
	body, _ := json.Marshal(map[string]string{"UserName": username, "Password": password})
	req, err := http.NewRequest(http.MethodPost, c.BaseURL+"/redfish/v1/SessionService/Sessions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("login failed: HTTP %d: %s", resp.StatusCode, string(data))
	}

	if tok := resp.Header.Get("X-Auth-Token"); tok != "" {
		c.token = tok
		return nil
	}

	var parsed struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &parsed); err == nil && parsed.Token != "" {
		c.token = parsed.Token
		return nil
	}

	return fmt.Errorf("login succeeded but no token found in response header or body")
}

// Get performs an authenticated GET against a Redfish-relative path (e.g.
// "/redfish/v1/Storage") and returns the status code and raw body.
func (c *Client) Get(path string) (int, []byte, error) {
	req, err := http.NewRequest(http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return 0, nil, err
	}
	if c.token != "" {
		switch c.AuthHeader {
		case "X-Auth-Token":
			req.Header.Set("X-Auth-Token", c.token)
		default:
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return resp.StatusCode, data, err
}
