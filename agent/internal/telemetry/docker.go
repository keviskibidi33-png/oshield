package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

type dockerAPIContainer struct {
	Names  []string          `json:"Names"`
	Image  string            `json:"Image"`
	State  string            `json:"State"`
	Status string            `json:"Status"`
	Labels map[string]string `json:"Labels"`
}

func collectDockerStatus(ctx context.Context, proxyURL string) *DockerStatus {
	if proxyURL == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, proxyURL+"/containers/json?all=1", nil)
	if err != nil {
		return nil
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var list []dockerAPIContainer
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&list); err != nil {
		return nil
	}
	status := &DockerStatus{}
	projectSeen := make(map[string]struct{})
	addProject := func(p string) {
		p = sanitizeText(p, 96)
		if p == "" || len(status.Projects) >= 64 {
			return
		}
		if _, ok := projectSeen[p]; ok {
			return
		}
		projectSeen[p] = struct{}{}
		status.Projects = append(status.Projects, p)
	}
	for _, item := range list {
		if len(status.Containers) >= 120 {
			break
		}
		name := ""
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		name = sanitizeText(name, 128)
		if name == "" {
			continue
		}
		state := strings.ToLower(sanitizeText(item.State, 24))
		switch state {
		case "running", "exited", "created", "paused", "restarting", "removing", "dead":
		default:
			state = "unknown"
		}
		health := ""
		lowerStatus := strings.ToLower(item.Status)
		switch {
		case strings.Contains(lowerStatus, "(healthy)"):
			health = "healthy"
		case strings.Contains(lowerStatus, "(unhealthy)"):
			health = "unhealthy"
		case strings.Contains(lowerStatus, "(health: starting)"):
			health = "starting"
		}
		project := sanitizeText(item.Labels["com.docker.compose.project"], 96)
		service := sanitizeText(item.Labels["com.docker.compose.service"], 96)
		if project != "" {
			addProject(project)
		}
		status.Containers = append(status.Containers, DockerContainer{
			Name:    name,
			Image:   sanitizeText(item.Image, 160),
			State:   state,
			Status:  sanitizeText(item.Status, 96),
			Project: project,
			Service: service,
			Health:  health,
		})
	}
	sort.Slice(status.Containers, func(i, j int) bool {
		if status.Containers[i].Project != status.Containers[j].Project {
			return status.Containers[i].Project < status.Containers[j].Project
		}
		return status.Containers[i].Name < status.Containers[j].Name
	})
	sort.Strings(status.Projects)
	return status
}
