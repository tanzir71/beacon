package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	"lukechampine.com/blake3"
)

func fileCommandID(value string) bool {
	data, err := hex.DecodeString(value)
	return err == nil && len(data) == 32 && hex.EncodeToString(data) == value
}

func attachmentCommand(args []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "messages files", err)
		return code
	}
	if len(args) == 0 {
		args = []string{"status"}
	}
	action, count := args[0], 1
	switch action {
	case "status", "clear":
	case "stop":
		count = 2
	case "receive", "read":
		count = 3
	case "send":
		count = len(args)
	default:
		return fail(2, i18n.Errorf("cli.unknownCommandUseHelp", "messages files "+action))
	}
	if len(args) != count || action == "send" && (count < 2 || count > events.MaxAttachments+1) {
		return fail(2, i18n.Errorf("cli.attachmentHelp"))
	}
	for key := range options {
		if key != "--state" && !(action == "send" && (key == "--to" || key == "--body")) && !(action == "clear" && (key == "--confirm" || key == "--phone")) {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "messages files "+action))
		}
	}
	if action == "send" && (!fileCommandID(options["--to"]) || len(options["--body"]) > delivery.MaxBodyBytes || !utf8.ValidString(options["--body"]) || options["--body"] != "" && strings.TrimSpace(options["--body"]) == "") {
		return fail(2, events.ErrAttachment)
	}
	if (action == "receive" || action == "read") && (!fileCommandID(args[1]) || !fileCommandID(args[2])) {
		return fail(2, events.ErrAttachment)
	}
	if action == "clear" && options["--confirm"] != "remove-files" {
		return fail(2, i18n.Errorf("cli.attachmentClearConfirm"))
	}
	if public, selected := options["--phone"]; selected && !fileCommandID(public) {
		return fail(2, events.ErrAttachment)
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const root = "/_beacon/api/attachments"
	var result any
	switch action {
	case "status":
		var status events.AttachmentStorage
		err = api.get(ctx, root, &status)
		result = status
	case "receive", "stop":
		payload := map[string]string{"id": args[1]}
		endpoint := "/cancel"
		if action == "receive" {
			payload = map[string]string{"message": args[1], "attachment": args[2]}
			endpoint = "/fetch"
		}
		var job events.AttachmentJob
		err = api.postJSONStatus(ctx, root+endpoint, payload, &job, http.StatusAccepted)
		result = job
	case "send":
		var refs []events.Attachment
		for _, path := range args[1:] {
			name, data, readErr := readCommandAttachment(path)
			if readErr != nil {
				return fail(1, readErr)
			}
			response, uploadErr := api.attachmentRequest(ctx, root+"/upload?name="+url.QueryEscape(name), "application/octet-stream", data, http.StatusCreated)
			if uploadErr != nil {
				return fail(1, uploadErr)
			}
			var ref events.Attachment
			wire, readErr := io.ReadAll(io.LimitReader(response.Body, 2049))
			_ = response.Body.Close()
			if readErr != nil || len(wire) > 2048 || json.Unmarshal(wire, &ref) != nil || !fileCommandID(ref.ID) || ref.Name != name || ref.Size != int64(len(data)) {
				return fail(1, events.ErrAttachment)
			}
			refs = append(refs, ref)
		}
		var message json.RawMessage
		err = api.postJSONStatus(ctx, "/_beacon/api/messages", map[string]any{"recipient": options["--to"], "body": options["--body"], "attachments": refs}, &message, http.StatusAccepted)
		result = message
	case "read":
		body, _ := json.Marshal(map[string]string{"message": args[1], "attachment": args[2]})
		response, readErr := api.attachmentRequest(ctx, root+"/download", "application/json", body, http.StatusOK)
		if readErr != nil {
			return fail(1, readErr)
		}
		data, readErr := io.ReadAll(io.LimitReader(response.Body, events.MaxAttachmentBytes+1))
		_ = response.Body.Close()
		kind, attrs, parseErr := mime.ParseMediaType(response.Header.Get("Content-Disposition"))
		digest := blake3.Sum256(data)
		if readErr != nil || parseErr != nil || kind != "attachment" || attrs["filename"] == "" || len(data) > events.MaxAttachmentBytes || response.ContentLength != int64(len(data)) || response.Header.Get("X-Beacon-File-BLAKE3") != hex.EncodeToString(digest[:]) {
			return fail(1, events.ErrAttachment)
		}
		result = struct {
			Name   string `json:"name"`
			Size   int    `json:"size"`
			BLAKE3 string `json:"blake3"`
			Data   []byte `json:"data"`
		}{attrs["filename"], len(data), hex.EncodeToString(digest[:]), data}
	case "clear":
		endpoint, payload := root+"/clear", []byte(`{"confirmed":true}`)
		if public, selected := options["--phone"]; selected {
			endpoint = root + "/clear-hosted"
			payload, _ = json.Marshal(map[string]any{"confirmed": true, "public_key": public})
		}
		response, clearErr := api.attachmentRequest(ctx, endpoint, "application/json", payload, http.StatusNoContent)
		if clearErr != nil {
			return fail(1, clearErr)
		}
		_ = response.Body.Close()
		result = struct {
			Cleared bool   `json:"cleared"`
			Phone   string `json:"phone,omitempty"`
		}{true, options["--phone"]}
	}
	if err != nil {
		return fail(1, err)
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return fail(1, err)
	}
	return 0
}

// Read only an explicitly selected regular file, with stable handle metadata.
// Local path names are never passed to the running application or another peer.
func readCommandAttachment(path string) (string, []byte, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", nil, err
	}
	root, err := os.OpenRoot(filepath.Dir(abs))
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(abs)
	before, err := root.Lstat(name)
	if err != nil {
		return "", nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > events.MaxAttachmentBytes {
		return "", nil, events.ErrAttachment
	}
	file, err := root.Open(name)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = file.Close() }()
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) || !after.Mode().IsRegular() || after.Size() > events.MaxAttachmentBytes {
		return "", nil, events.ErrAttachment
	}
	data, err := io.ReadAll(io.LimitReader(file, events.MaxAttachmentBytes+1))
	if err != nil || len(data) > events.MaxAttachmentBytes {
		return "", nil, events.ErrAttachment
	}
	final, err := file.Stat()
	if err != nil || !os.SameFile(after, final) || final.Size() != after.Size() || !final.ModTime().Equal(after.ModTime()) || int64(len(data)) != after.Size() {
		return "", nil, events.ErrAttachment
	}
	return name, data, nil
}

func (api *localAPI) attachmentRequest(ctx context.Context, path, contentType string, data []byte, expected int) (*http.Response, error) {
	var status struct {
		Token string `json:"csrf_token"`
	}
	if err := api.get(ctx, "/_beacon/api/status", &status); err != nil {
		return nil, err
	}
	if status.Token == "" {
		return nil, i18n.Errorf("cli.theRunningBeaconServerDidNotProvideASecurity")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, api.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Origin", api.baseURL)
	request.Header.Set("X-Beacon-CSRF", status.Token)
	request.Header.Set("Content-Type", contentType)
	// #nosec G704 -- fixed attachment API paths on validated persisted loopback state; scoped operator transport, no redirects or proxies.
	response, err := api.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != expected {
		defer func() { _ = response.Body.Close() }()
		return nil, responseError(response)
	}
	return response, nil
}
