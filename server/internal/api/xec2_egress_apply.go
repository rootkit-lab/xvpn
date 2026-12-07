package api

import (
	"context"
	"log/slog"
)

// ApplyXEC2EgressNAT ensures MASQUERADE for 10.66.96.0/24 → wan0 (issue #160).
func (a *App) ApplyXEC2EgressNAT(ctx context.Context) error {
	if a == nil || a.UserProvisioner == nil {
		slog.Debug("xec2-egress: UserProvisioner nil — skip")
		return nil
	}
	return a.UserProvisioner.ApplyXEC2Egress(ctx)
}
