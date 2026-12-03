package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
)

func TestAttachmentCLISmoke(t *testing.T) {
	author, recipient := startPathApplication(t), startPathApplication(t)
	peer := acceptPeerSiteContacts(t, author, recipient)
	call := func(app pathApplication, args ...string) []byte {
		t.Helper()
		var out, diagnostic bytes.Buffer
		arguments := append([]string{"files"}, args...)
		arguments = append(arguments, "--state", app.State)
		if code := areaCommand("messages", arguments, &out, &diagnostic); code != 0 {
			t.Fatal("file CLI", args, code, diagnostic.String())
		}
		return out.Bytes()
	}
	data := bytes.Repeat([]byte("CLI attachment\x00\xff"), 2300)
	path := filepath.Join(t.TempDir(), "private source π.bin")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	var sent events.Message
	if err := json.Unmarshal(call(author, "send", path, "--to", peer), &sent); err != nil || len(sent.Attachments) != 1 {
		t.Fatal("CLI send", err)
	}
	api, err := newLocalAPI(recipient.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var messages struct {
			Messages []events.Message `json:"messages"`
		}
		err := api.get(t.Context(), "/_beacon/api/messages?peer="+sent.From, &messages)
		if err == nil && len(messages.Messages) == 1 && messages.Messages[0].ID == sent.ID {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("CLI attachment reference did not arrive", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	call(recipient, "receive", sent.ID, sent.Attachments[0].ID)
	for {
		var status events.AttachmentStorage
		if err := json.Unmarshal(call(recipient, "status"), &status); err != nil {
			t.Fatal(err)
		}
		if status.Job != nil && status.Job.State == "complete" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("CLI receive did not complete", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	var file struct {
		Name string `json:"name"`
		Data []byte `json:"data"`
	}
	if err := json.Unmarshal(call(recipient, "read", sent.ID, sent.Attachments[0].ID), &file); err != nil || file.Name != filepath.Base(path) || !bytes.Equal(file.Data, data) {
		t.Fatal("CLI base64 file content", err)
	}
	var out, diagnostic bytes.Buffer
	if code := areaCommand("messages", []string{"files", "clear", "--state", recipient.State}, &out, &diagnostic); code != 2 {
		t.Fatal("clear lacked explicit confirmation", code)
	}
	call(recipient, "clear", "--confirm", "remove-files")
	var status events.AttachmentStorage
	if err := json.Unmarshal(call(recipient, "status"), &status); err != nil || status.Files != 0 || status.Bytes != 0 || status.Job != nil {
		t.Fatal("CLI clear", status, err)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(unchanged, data) {
		t.Fatal("CLI changed the source file", err)
	}
}
