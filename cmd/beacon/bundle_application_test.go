package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func bundleAPIRequest(t *testing.T, api *localAPI, method, path string, payload any, csrf bool) (int, []byte) {
	return bundleOperatorRequest(t, api, method, "/_beacon/api/bundle"+path, payload, csrf)
}

func TestBundleStartupRefusesSourceStateBeforeCreatingAnyOwnedFile(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "site")
	if err := os.Mkdir(site, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("unchanged source"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Server.AppsRoots = []string{root}
	cfg.Discovery.MDNS, cfg.Discovery.Tailscale = false, false
	configPath := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var out, diagnostic bytes.Buffer
	code := serveCommandContextWithReady(ctx, []string{"--config", configPath, "--state", filepath.Join(site, "state.json"), "--listen", "127.0.0.1:0"}, &out, &diagnostic, "", nil, nil, nil)
	if code != 1 {
		t.Fatal("unsafe source state accepted", code, diagnostic.String())
	}
	entries, err := os.ReadDir(site)
	if err != nil || len(entries) != 1 || entries[0].Name() != "index.html" {
		t.Fatal("refused startup wrote owned files in a source", entries, err)
	}
}

func bundleAPIJob(t *testing.T, api *localAPI, action string, payload any) application.BundleJobStatus {
	t.Helper()
	code, wire := bundleAPIRequest(t, api, "POST", "/"+action, payload, true)
	var accepted struct {
		ID string `json:"id"`
	}
	if code != 202 || json.Unmarshal(wire, &accepted) != nil || len(accepted.ID) != 32 {
		t.Fatal("job admission", code, string(wire))
	}
	deadline := time.Now().Add(time.Minute)
	for {
		code, wire = bundleAPIRequest(t, api, "GET", "/jobs/"+accepted.ID, nil, false)
		var job application.BundleJobStatus
		if code != 200 || json.Unmarshal(wire, &job) != nil || job.ID != accepted.ID {
			t.Fatal("job status", code, string(wire))
		}
		if job.State == "completed" {
			return job
		}
		if job.State == "failed" || job.State == "canceled" || time.Now().After(deadline) {
			t.Fatal("job did not complete", string(wire))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTwoProductionBundleAPIsConsumeFilesAndConfirmOnlyRealRecipientArrival(t *testing.T) {
	a, b := startPathApplication(t), startPathApplication(t)
	apiA, err := newLocalAPI(a.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiA.client.CloseIdleConnections()
	apiB, err := newLocalAPI(b.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiB.client.CloseIdleConnections()
	for _, api := range []*localAPI{apiA, apiB} {
		waitSeedApplication(t, api)
		if err := api.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": "internet"}); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			var paths dashboard.DeliveryPaths
			if err := api.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
				t.Fatal(err)
			}
			if paths.Policy.Mode == "internet" && !paths.LAN.Running {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("LAN transport did not stop")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	var peopleA, peopleB dashboard.PeopleSnapshot
	if err := apiA.get(t.Context(), "/_beacon/api/people", &peopleA); err != nil {
		t.Fatal(err)
	}
	if err := apiB.get(t.Context(), "/_beacon/api/people", &peopleB); err != nil {
		t.Fatal(err)
	}
	const body = "a real offline message carried by the production operator API"
	code, wire := bundleOperatorRequest(t, apiA, "POST", "/_beacon/api/messages", map[string]string{"recipient": peopleB.Identity.PublicKey, "body": body}, true)
	var sent dashboard.Message
	if code != 202 || json.Unmarshal(wire, &sent) != nil || sent.ID == "" {
		t.Fatal("queued message", code, string(wire))
	}
	readMessages := func(api *localAPI, peer string) []dashboard.Message {
		t.Helper()
		var result struct {
			Messages []dashboard.Message `json:"messages"`
		}
		if err := api.get(t.Context(), "/_beacon/api/messages?peer="+peer, &result); err != nil {
			t.Fatal(err)
		}
		return result.Messages
	}
	const passphrase = "public two API offline transfer fixture" // #nosec G101 -- Public deterministic fixture, never installation key material.
	usb := t.TempDir()
	usbRoot, err := os.OpenRoot(usb)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = usbRoot.Close() }()
	sequence := 0
	export := func(api *localAPI) (string, application.BundleJobStatus) {
		t.Helper()
		job := bundleAPIJob(t, api, "export", map[string]any{"messages": true, "address_book": true, "passphrase": passphrase})
		var encrypted []byte
		for offset := int64(0); offset < job.Result.Bytes; {
			code, wire := bundleAPIRequest(t, api, "GET", "/jobs/"+job.ID+"/chunk?offset="+strconv.FormatInt(offset, 10)+"&size=1048576", nil, false)
			var chunk struct {
				Data  []byte `json:"data"`
				Total int64  `json:"total"`
			}
			if code != 200 || json.Unmarshal(wire, &chunk) != nil || chunk.Total != job.Result.Bytes || len(chunk.Data) == 0 || len(chunk.Data) > 1<<20 {
				t.Fatal("bounded encrypted export", code, string(wire))
			}
			encrypted = append(encrypted, chunk.Data...)
			offset += int64(len(chunk.Data))
		}
		if !bytes.HasPrefix(encrypted, []byte("age-encryption.org/v1\n")) || bytes.Contains(encrypted, []byte(body)) || bytes.Contains(encrypted, []byte(passphrase)) {
			t.Fatal("API export lost encryption")
		}
		sequence++
		name := "transfer-" + strconv.Itoa(sequence) + ".age"
		if err := usbRoot.WriteFile(name, encrypted, 0600); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(usb, name), job
	}
	importFile := func(api *localAPI, file string) application.BundleJobStatus {
		t.Helper()
		before, err := usbRoot.ReadFile(filepath.Base(file))
		if err != nil {
			t.Fatal(err)
		}
		job := bundleAPIJob(t, api, "import", map[string]any{"archive_path": file, "passphrase": passphrase})
		after, err := usbRoot.ReadFile(filepath.Base(file))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("import modified the operator's file", err)
		}
		return job
	}
	file, first := export(apiA)
	queued := readMessages(apiA, peopleB.Identity.PublicKey)
	if first.Result.Packets != 1 || len(queued) != 1 || queued[0].Status != "queued" {
		t.Fatal("export invented recipient delivery", first.Result, queued)
	}
	received := importFile(apiB, file)
	if received.Result.Events.Processed != 1 || !received.Result.Events.Completed {
		t.Fatal("recipient did not consume the actual file", received.Result)
	}
	incoming := readMessages(apiB, peopleA.Identity.PublicKey)
	if len(incoming) != 1 || incoming[0].ID != sent.ID || incoming[0].Body != body || incoming[0].Path != "bundle" {
		t.Fatal("recipient arrival lost its content or USB path", incoming)
	}
	replay := importFile(apiB, file)
	if !replay.Result.AlreadyImported || !replay.Result.Events.AlreadyApplied || replay.Result.Events.Processed != 0 {
		t.Fatal("cached replay changed owner progress", replay.Result)
	}
	for _, pair := range [][2]*localAPI{{apiB, apiA}, {apiA, apiB}, {apiB, apiA}} {
		file, _ := export(pair[0])
		importFile(pair[1], file)
	}
	confirmed := readMessages(apiA, peopleB.Identity.PublicKey)
	if len(confirmed) != 1 || confirmed[0].Status != "delivered" || confirmed[0].FirstPath != "bundle" || len(confirmed[0].Receipts) != 1 {
		t.Fatal("sender lacks actual device confirmation", confirmed)
	}
	for _, api := range []*localAPI{apiA, apiB} {
		_, job := export(api)
		if job.Result.Packets != 0 {
			t.Fatal("completed file exchanges retained queued work", job.Result)
		}
	}
}

func bundleOperatorRequest(t *testing.T, api *localAPI, method, path string, payload any, csrf bool) (int, []byte) {
	t.Helper()
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
	}
	request, err := http.NewRequestWithContext(t.Context(), method, api.baseURL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if csrf {
		var status struct {
			Token string `json:"csrf_token"`
		}
		if err := api.get(t.Context(), "/_beacon/api/status", &status); err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", api.baseURL)
		request.Header.Set("X-Beacon-CSRF", status.Token)
	}
	response, err := api.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	wire, err := io.ReadAll(io.LimitReader(response.Body, maximumCLIResponse+1))
	if err != nil || len(wire) > maximumCLIResponse {
		t.Fatal("bundle response bound", err)
	}
	return response.StatusCode, wire
}

func TestBundleOperatorAPIRequiresPrivateAdmissionAndTransfersOnlyEncryptedChunks(t *testing.T) {
	node := startPathApplication(t)
	api, err := newLocalAPI(node.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	waitSeedApplication(t, api)
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		for _, path := range []string{"", "/export", "/import", "/cancel", "/jobs/unknown", "/jobs/unknown/chunk"} {
			request, err := http.NewRequestWithContext(t.Context(), method, node.URL+"/_beacon/api/bundle"+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.StatusCode != http.StatusForbidden {
				t.Fatal("guest bundle metadata boundary", method, path, response.StatusCode)
			}
		}
	}
	const passphrase = "public API fixture passphrase 239748" // #nosec G101 -- Public deterministic fixture, never installation key material.
	payload := map[string]any{"address_book": true, "passphrase": passphrase}
	if code, _ := bundleAPIRequest(t, api, http.MethodPost, "/export", payload, false); code != http.StatusForbidden {
		t.Fatal("missing UI nonce admitted a job", code)
	}
	private := filepath.Join(filepath.Dir(node.State), ".beacon-offline")
	if _, err := os.Lstat(private); !os.IsNotExist(err) {
		t.Fatal("unused or rejected request created bundle state", err)
	}
	for _, raw := range []string{`{"address_book":true,"passphrase":"x","Passphrase":"y"}`, `{"address_book":true,"passphrase":"x","passphrase":"y"}`} {
		if code, _ := bundleAPIRequest(t, api, http.MethodPost, "/export", json.RawMessage(raw), true); code != http.StatusBadRequest {
			t.Fatal("ambiguous bundle request accepted", code)
		}
	}
	code, wire := bundleAPIRequest(t, api, http.MethodPost, "/export", payload, true)
	var accepted struct {
		ID string `json:"id"`
	}
	if code != http.StatusAccepted || json.Unmarshal(wire, &accepted) != nil || len(accepted.ID) != 32 {
		t.Fatal("bundle admission", code, string(wire))
	}
	deadline := time.Now().Add(time.Minute)
	var job application.BundleJobStatus
	for {
		code, wire = bundleAPIRequest(t, api, http.MethodGet, "/jobs/"+accepted.ID, nil, false)
		if code != 200 || json.Unmarshal(wire, &job) != nil || bytes.Contains(wire, []byte(passphrase)) {
			t.Fatal("private job status", code, string(wire))
		}
		if job.State == "completed" {
			break
		}
		if job.State == "failed" || job.State == "canceled" || time.Now().After(deadline) {
			t.Fatal("bundle export did not finish", string(wire))
		}
		time.Sleep(10 * time.Millisecond)
	}
	code, wire = bundleAPIRequest(t, api, http.MethodGet, "/jobs/"+accepted.ID+"/chunk?offset=0&size=1048576", nil, false)
	var chunk struct {
		Data  []byte `json:"data"`
		Total int64  `json:"total"`
	}
	if code != 200 || json.Unmarshal(wire, &chunk) != nil || !bytes.HasPrefix(chunk.Data, []byte("age-encryption.org/v1\n")) || chunk.Total != job.Result.Bytes {
		t.Fatal("encrypted chunk", code, string(wire))
	}
	for _, query := range []string{"offset=-1&size=1", "offset=0&size=1048577", "offset=0&offset=1&size=1"} {
		if code, _ := bundleAPIRequest(t, api, http.MethodGet, "/jobs/"+accepted.ID+"/chunk?"+query, nil, false); code != 400 {
			t.Fatal("chunk range accepted", query, code)
		}
	}
	if bytes.Contains(chunk.Data, []byte(passphrase)) || strings.Contains(string(wire), "archive_path") {
		t.Fatal("request secret or path retained in result")
	}
}
