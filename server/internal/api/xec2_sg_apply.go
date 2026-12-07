package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// ApplyXEC2SecurityGroups rebuilds nft FORWARD filters for all running
// XEC2 guests from their attached security groups (issue #154).
// Empty guests still apply an empty table (pool stays default-deny).
func (a *App) ApplyXEC2SecurityGroups(ctx context.Context) error {
	if a == nil || a.Store == nil {
		return nil
	}
	if a.UserProvisioner == nil {
		slog.Debug("xec2-sg: UserProvisioner nil — skip nft apply")
		return nil
	}
	rows, err := a.Store.ListXEC2InstancesByStatus(store.XEC2StatusRunning)
	if err != nil {
		return err
	}
	spec := provision.XEC2SGSpec{
		GuestCIDR: store.XEC2PrivateSubnetCIDR,
		Guests:    make([]provision.XEC2SGGuestSpec, 0, len(rows)),
	}
	for i := range rows {
		inst := rows[i]
		ip := strings.TrimSpace(inst.PrivateIP)
		if ip == "" {
			continue
		}
		guest := provision.XEC2SGGuestSpec{
			InstanceID: inst.ID,
			PrivateIP:  ip,
		}
		if inst.SecurityGroupID != nil && *inst.SecurityGroupID > 0 {
			sg, err := a.Store.GetXEC2SecurityGroup(*inst.SecurityGroupID)
			if err == nil && sg != nil {
				for _, r := range sg.Rules {
					guest.Rules = append(guest.Rules, provision.XEC2SGRuleSpec{
						Direction: r.Direction,
						Protocol:  r.Protocol,
						PortMin:   r.PortRangeMin,
						PortMax:   r.PortRangeMax,
						CIDR:      r.CIDR,
					})
				}
			} else if err != nil {
				slog.Warn("xec2-sg: security group missing for instance",
					"instance_id", inst.ID, "sg_id", *inst.SecurityGroupID, "err", err.Error())
			}
		}
		spec.Guests = append(spec.Guests, guest)
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return a.UserProvisioner.ApplyXEC2SG(ctx, string(raw))
}

// applyXEC2SecurityGroupsBestEffort logs failures without failing the caller.
func (a *App) applyXEC2SecurityGroupsBestEffort(ctx context.Context, reason string) {
	if err := a.ApplyXEC2SecurityGroups(ctx); err != nil {
		slog.Warn("xec2-sg: apply failed", "reason", reason, "err", err.Error())
	}
	if err := a.ApplyXEC2EgressNAT(ctx); err != nil {
		slog.Warn("xec2-egress: apply failed", "reason", reason, "err", err.Error())
	}
}
