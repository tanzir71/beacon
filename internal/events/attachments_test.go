package events

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachmentSmoke(t *testing.T) {
	ctx := t.Context()
	author, recipient, stranger := newIdentity(t), newIdentity(t), newIdentity(t)
	authorPath, recipientPath := filepath.Join(t.TempDir(), "author.db"), filepath.Join(t.TempDir(), "recipient.db")
	sender := NewService(Options{Identity: author, DatabasePath: authorPath})
	stopSender := start(t, sender)
	data := make([]byte, 3*AttachmentChunkBytes+317)
	for index := range data {
		data[index] = byte(index*13 + index/AttachmentChunkBytes)
	}
	copy(data, []byte("private attachment contents must stay encrypted at rest"))
	ref, err := sender.StageAttachment(ctx, "private-photo.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	message, err := sender.SendAttachments(ctx, recipient.NostrPublicKey().Hex(), "", []Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	packets, err := sender.OfflineEvents(ctx)
	if err != nil || len(packets) != 1 {
		t.Fatal("queued SDK gift wrap", len(packets), err)
	}
	chunkRequests := make(map[string]int)
	interrupt, corrupt := true, false
	options := Options{Identity: recipient, DatabasePath: recipientPath, AttachmentRoundTrip: func(ctx context.Context, peer string, request *http.Request) (*http.Response, error) {
		if peer != author.NostrPublicKey().Hex() {
			t.Fatal("attachment request changed author")
		}
		object := request.URL.Path[strings.LastIndexByte(request.URL.Path, '/')+1:]
		if object != "manifest" {
			chunkRequests[object]++
			if interrupt && len(chunkRequests) > 1 {
				return nil, ErrNoPath
			}
		}
		response := httptest.NewRecorder()
		sender.ServeAttachment(ctx, recipient.NostrPublicKey().Hex(), response, request)
		result := response.Result()
		if corrupt && object != "manifest" {
			_ = result.Body.Close()
			result.Body = io.NopCloser(bytes.NewReader(bytes.Repeat([]byte{42}, int(result.ContentLength))))
		}
		return result, nil
	}}
	receiver := NewService(options)
	stopReceiver := start(t, receiver)
	if err := receiver.Receive(ctx, author.NostrPublicKey().Hex(), packets[0]); err != nil {
		t.Fatal("receive SDK-sealed reference", err)
	}
	values := messages(t, receiver, author)
	if len(values) != 1 || values[0].Body != "" || !equalAttachments(values[0].Attachments, []Attachment{ref}) {
		t.Fatal("attachment metadata was lost", values)
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, attachmentPath(message, ref, "manifest"), nil)
	denied := httptest.NewRecorder()
	sender.ServeAttachment(ctx, stranger.NostrPublicKey().Hex(), denied, request)
	if denied.Code != http.StatusNotFound {
		t.Fatal("file reference authorized a different identity", denied.Code)
	}
	if err := receiver.FetchAttachment(ctx, message.ID, ref.ID); !errors.Is(err, ErrNoPath) {
		t.Fatal("interruption not reported", err)
	}
	if _, err := receiver.ReadAttachment(ctx, message.ID, ref.ID); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("incomplete file presented as available", err)
	}
	stopReceiver()
	receiver = NewService(options)
	stopReceiver = start(t, receiver)
	interrupt, corrupt = false, true
	if err := receiver.FetchAttachment(ctx, message.ID, ref.ID); !errors.Is(err, ErrAttachment) {
		t.Fatal("corrupt chunk accepted", err)
	}
	corrupt = false
	if err := receiver.FetchAttachment(ctx, message.ID, ref.ID); err != nil {
		t.Fatal("resume after restart", err)
	}
	got, err := receiver.ReadAttachment(ctx, message.ID, ref.ID)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("complete file differs", len(got), err)
	}
	first := attachmentHash(data[:AttachmentChunkBytes])
	if chunkRequests[first] != 1 {
		t.Fatal("verified prefix was downloaded again after restart", chunkRequests[first])
	}
	stopReceiver()
	stopSender()
	for _, path := range []string{authorPath, recipientPath} {
		stored, err := os.ReadFile(path)
		if err != nil || bytes.Contains(stored, data[:128]) || bytes.Contains(stored, []byte(ref.Name)) {
			t.Fatal("attachment plaintext on disk", err)
		}
	}
}
