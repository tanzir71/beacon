package main

import (
	"github.com/tanzir71/beacon/internal/sites/runtimes"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// Keep runtime facts and owned language bindings together until UI rendering.
func runtimeAddonStatuses(manager *runtimes.Manager) []dashboard.AddonStatus {
	if manager == nil {
		return nil
	}
	statuses := manager.Statuses()
	result := make([]dashboard.AddonStatus, 0, len(statuses))
	for _, status := range statuses {
		result = append(result, dashboard.AddonStatus{
			Name: status.Name, Title: status.Title, Version: status.Version, Description: status.Description,
			DescriptionKey: status.DescriptionKey, Diagnostic: status.Diagnostic,
			Available: status.Available, Installed: status.Installed, Running: status.Running,
			Busy: status.Busy, Progress: status.Progress, Connection: status.Connection, Message: status.Message,
		})
	}
	return result
}
