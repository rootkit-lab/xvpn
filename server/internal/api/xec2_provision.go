package api

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// xec2Driver returns the libvirt driver (production or test FakeRunner).
func (a *App) xec2Driver() *provision.XEC2Driver {
	if a != nil && a.XEC2 != nil {
		return a.XEC2
	}
	return provision.NewXEC2Driver(nil)
}

func defaultXEC2ImageID(osType string) string {
	if strings.EqualFold(strings.TrimSpace(osType), store.XEC2OSWindows) {
		return store.XEC2ImageWin2022
	}
	return store.XEC2ImageUbuntu2204
}

func resolveXEC2Image(inst store.XEC2Instance) (*store.XEC2Image, error) {
	imageID := strings.TrimSpace(inst.ImageID)
	if imageID == "" {
		imageID = defaultXEC2ImageID(inst.OSType)
	}
	return store.GetXEC2Image(imageID)
}

func (a *App) buildXEC2Spec(inst store.XEC2Instance, action string) (provision.XEC2Spec, error) {
	img, err := resolveXEC2Image(inst)
	if err != nil {
		return provision.XEC2Spec{}, err
	}
	keyPub := ""
	if inst.SSHKeyID != nil && a != nil && a.Store != nil {
		if kp, err := a.Store.GetXEC2KeyPair(*inst.SSHKeyID); err == nil && kp != nil {
			keyPub = kp.PublicKey
		}
	}
	osType := inst.OSType
	if osType == "" {
		osType = img.OSType
	}
	imageID := strings.TrimSpace(inst.ImageID)
	if imageID == "" {
		imageID = img.ImageID
	}
	diskPath := img.Path
	// Prefer dedicated per-instance overlay when already cloned.
	instDisk := provision.InstanceDiskPath(inst.Name)
	drv := a.xec2Driver()
	if drv.Runner.FileExists(instDisk) {
		diskPath = instDisk
	}
	return provision.XEC2Spec{
		Action:        action,
		InstanceName:  inst.Name,
		VCPU:          inst.VCPU,
		MemoryMB:      inst.MemoryMB,
		DiskPath:      diskPath,
		ImageID:       imageID,
		OSType:        osType,
		KeyPairPublic: keyPub,
		UserData:      inst.UserData,
		Network:       provision.XEC2NetworkDefault,
		VNCEnabled:    true, // loopback only — never 0.0.0.0 (RenderDomainXML)
		// XVDI depends on cloud-init reaching the guest (first-boot enroll);
		// other images keep the legacy metadata-only behaviour (#174/#175).
		CloudInitSeed: provision.IsXVDIImage(osType, imageID),
	}, nil
}

// applyXEC2Provision runs preflight + clone overlay + define/start (or start if domain exists).
func (a *App) applyXEC2Provision(inst *store.XEC2Instance) error {
	if inst == nil {
		return fmt.Errorf("xec2 instance nil")
	}
	drv := a.xec2Driver()
	spec, err := a.buildXEC2Spec(*inst, provision.XEC2ActionCreate)
	if err != nil {
		return err
	}
	if strings.TrimSpace(inst.ImageID) == "" && a.Store != nil {
		_ = a.Store.DB.Model(&store.XEC2Instance{}).Where("id = ?", inst.ID).
			Update("image_id", defaultXEC2ImageID(inst.OSType)).Error
		inst.ImageID = defaultXEC2ImageID(inst.OSType)
	}
	img, err := resolveXEC2Image(*inst)
	if err != nil {
		return err
	}
	// Clone catalog AMI → dedicated overlay before define (never mutate shared AMI).
	if !provision.IsInstanceDiskPath(spec.DiskPath) {
		cloned, err := drv.CloneInstanceDisk(inst.Name, img.Path)
		if err != nil {
			return err
		}
		spec.DiskPath = cloned
	}
	if err := drv.PreflightCreate(spec); err != nil {
		return err
	}
	if drv.DomainDefined(inst.Name) {
		// Linux desktop + Windows: ensure loopback VNC before start (requires shut off).
		if !drv.DomainHasVNCLoopback(inst.Name) {
			if _, err := drv.EnsureVNCLoopback(spec); err != nil {
				return err
			}
		}
		if err := drv.Start(inst.Name); err != nil {
			return err
		}
		return nil
	}
	return drv.DefineAndStart(spec)
}

func (a *App) markXEC2Running(id uint) error {
	return a.Store.UpdateXEC2InstanceStatusMsg(id, store.XEC2StatusRunning, "")
}

func (a *App) markXEC2ProvisionError(id uint, provErr error) {
	if a == nil || a.Store == nil || provErr == nil {
		return
	}
	msg := strings.TrimSpace(provErr.Error())
	if msg == "" {
		msg = "provision failed"
	}
	if err := a.Store.UpdateXEC2InstanceStatusMsg(id, store.XEC2StatusError, msg); err != nil {
		slog.Warn("xec2: failed to persist provision error status",
			"instance_id", id, "status_err", err.Error(), "provision_err", msg)
	}
}

// provisionXEC2ToRunning moves pending→running via libvirt, or pending→error.
func (a *App) provisionXEC2ToRunning(inst *store.XEC2Instance) (*store.XEC2Instance, error) {
	if err := a.applyXEC2Provision(inst); err != nil {
		a.markXEC2ProvisionError(inst.ID, err)
		updated, getErr := a.Store.GetXEC2Instance(inst.ID)
		if getErr != nil {
			return nil, err
		}
		return updated, err
	}
	if err := a.markXEC2Running(inst.ID); err != nil {
		return nil, err
	}
	a.applyXEC2SecurityGroupsBestEffort(context.Background(), "instance-start")
	return a.Store.GetXEC2Instance(inst.ID)
}

// ReconcileXEC2Pending marks orphan pending rows as error when preflight fails
// (e.g. virsh/images missing). Does not auto-start guests on boot.
func (a *App) ReconcileXEC2Pending(ctx context.Context) error {
	if a == nil || a.Store == nil {
		return nil
	}
	_ = ctx
	rows, err := a.Store.ListXEC2InstancesByStatus(store.XEC2StatusPending)
	if err != nil {
		return err
	}
	drv := a.xec2Driver()
	for i := range rows {
		inst := rows[i]
		spec, err := a.buildXEC2Spec(inst, provision.XEC2ActionCreate)
		if err != nil {
			a.markXEC2ProvisionError(inst.ID, err)
			continue
		}
		if err := drv.PreflightCreate(spec); err != nil {
			a.markXEC2ProvisionError(inst.ID, err)
			slog.Info("xec2: reconciled orphan pending → error",
				"instance_id", inst.ID, "name", inst.Name, "reason", err.Error())
		}
	}
	return nil
}
