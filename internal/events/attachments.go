package events

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
	"lukechampine.com/blake3"
)

// Attachment limits are shared across desktop and held phone identities. File
// bytes never enter a gift wrap; only these small authenticated references do.
const (
	MaxAttachments          = 4
	MaxAttachmentBytes      = 8 << 20
	AttachmentChunkBytes    = 16 << 10
	maxAttachmentStoreBytes = 32 << 20
	maxAttachmentManifests  = 64
	maxAttachmentManifest   = 40 << 10
	attachmentDomain        = "beacon/message-attachment/v1"
	attachmentTag           = "beacon-attachment"
	attachmentStoreDomain   = "beacon/events/attachment-store/v1:"
	AttachmentPrefix        = "/_beacon/message-attachments/"
)

var ErrAttachment = i18n.Errorf("message.attachmentInvalid")
var ErrAttachmentMissing = i18n.Errorf("message.attachmentMissing")
var ErrAttachmentFull = i18n.Errorf("message.attachmentFull")

// Attachment binds a filename, exact length and whole-file digest to a chunk
// manifest. ID is BLAKE3 of the canonical manifest, inside the SDK-sealed rumor.
// Neither a digest nor a filename on its own grants access to any stored bytes.
type Attachment struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	BLAKE3 string `json:"blake3"`
}

type attachmentManifest struct {
	Domain string   `json:"domain"`
	Size   int64    `json:"size"`
	BLAKE3 string   `json:"blake3"`
	Chunks []string `json:"chunks"`
}

func attachmentHash(data []byte) string {
	hash := blake3.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func validAttachmentName(name string) bool {
	if len(name) == 0 || len(name) > 180 || !utf8.ValidString(name) || strings.TrimSpace(name) != name || name == "." || name == ".." || strings.ContainsAny(name, "/\\:") {
		return false
	}
	return !strings.ContainsFunc(name, unicode.IsControl)
}

func validAttachments(values []Attachment) bool {
	if len(values) > MaxAttachments {
		return false
	}
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if !canonicalEventID(value.ID) || !canonicalEventID(value.BLAKE3) || !validAttachmentName(value.Name) || value.Size < 0 || value.Size > MaxAttachmentBytes || seen[value.ID] {
			return false
		}
		seen[value.ID] = true
	}
	return true
}

func validMessageContent(body string, attachments []Attachment) bool {
	return validAttachments(attachments) && (validBody(body) || body == "" && len(attachments) > 0)
}

func attachmentTags(values []Attachment) nostr.Tags {
	tags := make(nostr.Tags, 0, len(values))
	for _, value := range values {
		wire, _ := json.Marshal(value) // All fields are bounded scalar values.
		tags = append(tags, nostr.Tag{attachmentTag, string(wire)})
	}
	return tags
}

func rumorAttachments(rumor nostr.Event) ([]Attachment, error) {
	var result []Attachment
	for _, tag := range rumor.Tags {
		if len(tag) == 0 || tag[0] != attachmentTag {
			continue
		}
		if len(tag) != 2 || len(tag[1]) > 1536 || len(result) >= MaxAttachments {
			return nil, ErrAttachment
		}
		var value Attachment
		if json.Unmarshal([]byte(tag[1]), &value) != nil {
			return nil, ErrAttachment
		}
		canonical, err := json.Marshal(value)
		if err != nil || !bytes.Equal(canonical, []byte(tag[1])) {
			return nil, ErrAttachment
		}
		result = append(result, value)
	}
	if !validAttachments(result) || len(result) > 0 && (isReceipt(rumor) || isReceiptCompletion(rumor)) {
		return nil, ErrAttachment
	}
	return result, nil
}

func validRumorContent(rumor nostr.Event) bool {
	attachments, err := rumorAttachments(rumor)
	return err == nil && validMessageContent(rumor.Content, attachments)
}

func verifyAttachmentManifest(ref Attachment, wire []byte) (attachmentManifest, error) {
	var manifest attachmentManifest
	if !validAttachments([]Attachment{ref}) || len(wire) == 0 || len(wire) > maxAttachmentManifest || attachmentHash(wire) != ref.ID || json.Unmarshal(wire, &manifest) != nil {
		return attachmentManifest{}, ErrAttachment
	}
	canonical, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(canonical, wire) || manifest.Domain != attachmentDomain || manifest.Size != ref.Size || manifest.BLAKE3 != ref.BLAKE3 || len(manifest.Chunks) != int((ref.Size+AttachmentChunkBytes-1)/AttachmentChunkBytes) {
		return attachmentManifest{}, ErrAttachment
	}
	sizes := make(map[string]int, len(manifest.Chunks))
	for index, hash := range manifest.Chunks {
		size := manifest.chunkSize(index)
		if !canonicalEventID(hash) || sizes[hash] != 0 && sizes[hash] != size {
			return attachmentManifest{}, ErrAttachment
		}
		sizes[hash] = size
	}
	if manifest.Size == 0 && manifest.BLAKE3 != attachmentHash(nil) {
		return attachmentManifest{}, ErrAttachment
	}
	return manifest, nil
}

func (m attachmentManifest) chunkSize(index int) int {
	return int(min(int64(AttachmentChunkBytes), m.Size-int64(index)*AttachmentChunkBytes))
}

func attachmentReference(message Message, id string) (Attachment, error) {
	for _, ref := range message.Attachments {
		if ref.ID == id {
			return ref, nil
		}
	}
	return Attachment{}, ErrAttachmentMissing
}

func equalAttachments(a, b []Attachment) bool { return slices.Equal(a, b) }
