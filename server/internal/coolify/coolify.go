package coolify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Application is the bounded read-only Coolify application/deployment status.
type Application struct {
	UUID             string `json:"uuid"`
	Name             string `json:"name"`
	Status           string `json:"status"`
	BuildPack        string `json:"build_pack,omitempty"`
	FQDN             string `json:"fqdn,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
	LastOnlineAt     string `json:"last_online_at,omitempty"`
	ContainerPresent bool   `json:"container_present"`
}

// Client reads application status from a Coolify instance using a bearer API token.
type Client struct {
	baseURL string
	token   string
	client  *http.Client
}

// NewClient creates a read-only Coolify API client.
func NewClient(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   strings.TrimSpace(token),
		client:  &http.Client{Timeout: 5 * time.Second},
	}
}

// ListApplications returns sanitized application statuses from GET /api/v1/applications.
func (c *Client) ListApplications(ctx context.Context) ([]Application, error) {
	if c == nil || c.baseURL == "" || c.token == "" {
		return nil, errors.New("coolify client not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/applications", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("coolify api returned HTTP %d", resp.StatusCode)
	}
	var raw []struct {
		UUID             string          `json:"uuid"`
		Name             string          `json:"name"`
		Status           string          `json:"status"`
		BuildPack        string          `json:"build_pack"`
		FQDN             string          `json:"fqdn"`
		UpdatedAt        string          `json:"updated_at"`
		LastOnlineAt     string          `json:"last_online_at"`
		ContainerPresent bool            `json:"container_present"`
		DeletedAt        json.RawMessage `json:"deleted_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode coolify applications: %w", err)
	}
	out := make([]Application, 0, len(raw))
	for _, item := range raw {
		if len(item.DeletedAt) > 0 && string(item.DeletedAt) != "null" && string(item.DeletedAt) != `""` {
			continue
		}
		uuid := clean(item.UUID, 64)
		name := clean(item.Name, 120)
		if uuid == "" || name == "" {
			continue
		}
		out = append(out, Application{
			UUID:             uuid,
			Name:             name,
			Status:           clean(strings.ToLower(item.Status), 48),
			BuildPack:        clean(item.BuildPack, 32),
			FQDN:             clean(item.FQDN, 255),
			UpdatedAt:        clean(item.UpdatedAt, 40),
			LastOnlineAt:     clean(item.LastOnlineAt, 40),
			ContainerPresent: item.ContainerPresent,
		})
		if len(out) >= 200 {
			break
		}
	}
	return out, nil
}

func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = strings.TrimSpace(s[:max])
	}
	return s
}
