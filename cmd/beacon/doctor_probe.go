package main

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/platform/doctor"
)

// Use the same persisted loopback authority, operator credential and response
// limits as other local commands. A report never scans for or starts a server.
func localDoctorServices(statePath, language string) (map[string]doctor.ServiceStatus, error) {
	api, err := newLocalAPI(statePath, language)
	if err != nil {
		return nil, err
	}
	defer api.client.CloseIdleConnections()
	api.client.Timeout = 3 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var statuses map[string]doctor.ServiceStatus
	if err := api.get(ctx, "/_beacon/api/services", &statuses); err != nil {
		return nil, err
	}
	return statuses, nil
}
