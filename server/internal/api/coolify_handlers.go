package api

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/ozyshield/ozyshield-server/internal/engine"
)

func (api *ServerAPI) attachCoolifyContext(ctx context.Context, snap engine.InfrastructureSnapshot) (engine.InfrastructureSnapshot, string) {
	if api.Coolify == nil {
		return snap, ""
	}
	apps, err := api.Coolify.ListApplications(ctx)
	if err != nil {
		slog.Warn("coolify read-only status unavailable", "error", err)
		return snap, ""
	}
	out := make([]engine.SnapCoolifyApp, 0, len(apps))
	for _, app := range apps {
		out = append(out, engine.SnapCoolifyApp{
			UUID:             app.UUID,
			Name:             app.Name,
			Status:           app.Status,
			BuildPack:        app.BuildPack,
			FQDN:             app.FQDN,
			UpdatedAt:        app.UpdatedAt,
			LastOnlineAt:     app.LastOnlineAt,
			ContainerPresent: app.ContainerPresent,
		})
	}
	snap.CoolifyApps = out
	raw, err := json.Marshal(out)
	if err != nil {
		return snap, ""
	}
	return snap, "<COOLIFY_APPS>\n" + string(raw) + "\n</COOLIFY_APPS>"
}
