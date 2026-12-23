package telemetry

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

type pveClient struct {
	apiURL string
	token  string
	client *http.Client
}

func collectPVEStatus(ctx context.Context, tokenFile, apiURL, caFile string) *PVEStatus {
	rawToken, err := os.ReadFile(tokenFile)
	if err != nil {
		return nil
	}
	token := strings.TrimSpace(string(rawToken))
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return nil
	}
	if apiURL == "" {
		apiURL = "https://127.0.0.1:8006"
	}
	client, err := newPVEHTTPClient(caFile)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	p := &pveClient{apiURL: strings.TrimRight(apiURL, "/"), token: token, client: client}
	return p.collect(ctx)
}

func newPVEHTTPClient(caFile string) (*http.Client, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if strings.TrimSpace(caFile) != "" {
		pemBytes, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("invalid PVE CA file")
		}
		tlsCfg.RootCAs = pool
	}
	return &http.Client{
		Timeout: 4 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: tlsCfg,
		},
	}, nil
}

func (p *pveClient) get(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.apiURL+"/api2/json"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "PVEAPIToken="+p.token)
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("pve api status %d", resp.StatusCode)
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&envelope); err != nil {
		return err
	}
	if len(envelope.Data) == 0 {
		return fmt.Errorf("empty pve data")
	}
	return json.Unmarshal(envelope.Data, out)
}

func (p *pveClient) collect(ctx context.Context) *PVEStatus {
	var versionInfo struct {
		Version string `json:"version"`
		Release string `json:"release"`
	}
	if err := p.get(ctx, "/version", &versionInfo); err != nil {
		return nil
	}
	status := &PVEStatus{Version: sanitizeText(versionInfo.Version, 32)}
	if status.Version == "" {
		status.Version = sanitizeText(versionInfo.Release, 32)
	}

	node := ""
	var nodes []struct {
		Node   string `json:"node"`
		Status string `json:"status"`
	}
	if err := p.get(ctx, "/nodes", &nodes); err != nil || len(nodes) == 0 {
		return nil
	}
	host, _ := os.Hostname()
	for _, n := range nodes {
		if n.Node == host {
			node = n.Node
			break
		}
	}
	if node == "" {
		node = nodes[0].Node
	}
	status.Node = sanitizeText(node, 64)
	if status.Node == "" {
		return nil
	}

	type apiGuest struct {
		VMID    int    `json:"vmid"`
		Name    string `json:"name"`
		Status  string `json:"status"`
		CPUs    int    `json:"cpus"`
		MaxMem  uint64 `json:"maxmem"`
		MaxDisk uint64 `json:"maxdisk"`
	}
	appendGuests := func(kind string) {
		var list []apiGuest
		if err := p.get(ctx, "/nodes/"+status.Node+"/"+kind, &list); err != nil {
			return
		}
		for _, g := range list {
			if len(status.Guests) >= 64 || g.VMID <= 0 || g.VMID > 999999 {
				continue
			}
			guestStatus := sanitizeText(g.Status, 16)
			if guestStatus != "running" && guestStatus != "stopped" && guestStatus != "paused" && guestStatus != "suspended" {
				guestStatus = "unknown"
			}
			status.Guests = append(status.Guests, PVEGuest{
				ID:             g.VMID,
				Name:           sanitizeText(g.Name, 64),
				Type:           kind,
				Status:         guestStatus,
				CPUs:           clampInt(g.CPUs, 0, 1024),
				MaxMemoryBytes: g.MaxMem,
				MaxDiskBytes:   g.MaxDisk,
			})
		}
	}
	appendGuests("qemu")
	appendGuests("lxc")
	sort.Slice(status.Guests, func(i, j int) bool { return status.Guests[i].ID < status.Guests[j].ID })

	var storages []struct {
		Storage string `json:"storage"`
		Type    string `json:"type"`
		Active  int    `json:"active"`
		Enabled int    `json:"enabled"`
		Total   uint64 `json:"total"`
		Used    uint64 `json:"used"`
		Avail   uint64 `json:"avail"`
	}
	if err := p.get(ctx, "/nodes/"+status.Node+"/storage", &storages); err == nil {
		for _, st := range storages {
			if len(status.Storage) >= 32 {
				break
			}
			name := sanitizeText(st.Storage, 64)
			if name == "" {
				continue
			}
			state := "inactive"
			if st.Enabled == 0 {
				state = "disabled"
			} else if st.Active == 1 {
				state = "active"
			}
			used := st.Used
			if st.Total > 0 && used > st.Total {
				used = st.Total
			}
			pct := 0.0
			if st.Total > 0 {
				pct = round1(float64(used) / float64(st.Total) * 100)
			}
			status.Storage = append(status.Storage, PVEStorage{
				Name:           name,
				Type:           sanitizeText(st.Type, 32),
				Status:         state,
				TotalBytes:     st.Total,
				UsedBytes:      used,
				AvailableBytes: st.Avail,
				UsedPercent:    pct,
			})
		}
	}
	return status
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
