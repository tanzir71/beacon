package main

import (
	"testing"

	"github.com/tanzir71/beacon/internal/events"
)

func TestDashboardMapsPrivateReceiptEvidenceWithoutSharingSlices(t *testing.T) {
	message := events.Message{ID: "original", Status: "delivered", Path: "internet", FirstPath: events.PathInternet, ConfirmedAt: 1234,
		Receipts: []events.DeviceReceipt{{Kind: events.PathInternet, ID: "receipt", ReceivedAt: 1234}}}
	got := dashboardMessage(message)
	if got.ConfirmedAt != 1234 || got.FirstPath != "internet" || len(got.Receipts) != 1 || got.Receipts[0].Kind != "internet" || got.Receipts[0].ID != "receipt" || got.Receipts[0].ReceivedAt != 1234 {
		t.Fatal("receipt evidence was omitted or changed", got)
	}
	got.Receipts[0].ID = "changed"
	if message.Receipts[0].ID != "receipt" {
		t.Fatal("DTO shares mutable receipt evidence with Events")
	}
}
