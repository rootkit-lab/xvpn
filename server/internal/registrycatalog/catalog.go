package registrycatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const defaultBaseURL = "http://127.0.0.1:5000"

// Client reads Docker Distribution v2 catalog/tags (registry:2 on the mesh).
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient() *Client {
	base := strings.TrimSpace(os.Getenv("XVPN_REGISTRY_INTERNAL_URL"))
	if base == "" {
		base = defaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(base, "/"),
		HTTPClient: &http.Client{
			Timeout: 4 * time.Second,
		},
	}
}

type catalogResponse struct {
	Repositories []string `json:"repositories"`
}

type tagsResponse struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

// ListRepositories returns org/slug names from GET /v2/_catalog.
func (c *Client) ListRepositories(ctx context.Context) ([]string, error) {
	if c == nil {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v2/_catalog", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.do(req)
	if err != nil {
		return nil, err
	}
	var body catalogResponse
	if err := json.Unmarshal(res, &body); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(body.Repositories))
	for _, name := range body.Repositories {
		name = strings.TrimSpace(name)
		if name != "" && strings.Count(name, "/") == 1 {
			out = append(out, name)
		}
	}
	return out, nil
}

// ListTags returns tag names for a repository (org/slug).
func (c *Client) ListTags(ctx context.Context, repo string) ([]string, error) {
	repo = strings.TrimSpace(repo)
	if c == nil || repo == "" || strings.Count(repo, "/") != 1 {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v2/"+repo+"/tags/list", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.do(req)
	if err != nil {
		return nil, err
	}
	var body tagsResponse
	if err := json.Unmarshal(res, &body); err != nil {
		return nil, err
	}
	return body.Tags, nil
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("repository not found")
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry HTTP %d", res.StatusCode)
	}
	return io.ReadAll(res.Body)
}
