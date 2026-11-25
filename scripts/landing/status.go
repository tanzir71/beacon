package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

var featureIDs = []string{"internet-delivery", "lan-chat", "phone-join", "invites", "lighthouse", "peer-sites", "saved-copies", "usb", "self-install", "fire-drill"}

type featureStatus struct {
	Schema   int      `json:"schema_version"`
	Features []string `json:"features"`
	Shipped  []string `json:"shipped"`
}

func readStatus(root string) (featureStatus, error) {
	var status featureStatus
	data, err := os.ReadFile(filepath.Join(root, "docs/status.json")) // #nosec G304 -- fixed ledger below the repository root.
	if err != nil {
		return status, err
	}
	if len(data) > 16*1024 {
		return status, errors.New("feature ledger exceeds 16 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&status); err != nil {
		return status, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return status, errors.New("feature ledger must contain one JSON object")
	}
	known, supplied := slices.Clone(featureIDs), slices.Clone(status.Features)
	slices.Sort(known)
	slices.Sort(supplied)
	if status.Schema != 1 || status.Shipped == nil || !slices.Equal(known, supplied) {
		return status, errors.New("feature ledger has an unsupported schema or feature set")
	}
	seen := map[string]bool{}
	for _, id := range status.Shipped {
		if !slices.Contains(featureIDs, id) || seen[id] {
			return status, errors.New("feature ledger has an unknown or repeated shipped ID")
		}
		seen[id] = true
	}
	return status, nil
}

// validateFeatures checks the actual generated DOM, including inherited hidden
// states. Browser checks additionally verify labels' computed visibility.
func validateFeatures(data []byte, status featureStatus) error {
	document, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return err
	}
	attribute := func(node *html.Node, key string) (string, bool) {
		for _, attr := range node.Attr {
			if attr.Key == key {
				return attr.Val, true
			}
		}
		return "", false
	}
	hidden := func(node *html.Node) bool {
		for current := node; current != nil; current = current.Parent {
			if current.Type == html.ElementNode && slices.Contains([]string{"template", "script", "style"}, current.Data) {
				return true
			}
			if _, found := attribute(current, "hidden"); found {
				return true
			}
			if value, _ := attribute(current, "aria-hidden"); value == "true" {
				return true
			}
		}
		return false
	}
	var text func(*html.Node) string
	text = func(node *html.Node) string {
		if hidden(node) {
			return ""
		}
		if node.Type == html.TextNode {
			return node.Data
		}
		var result strings.Builder
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			result.WriteString(text(child))
		}
		return result.String()
	}
	var hasLabel func(*html.Node) bool
	hasLabel = func(node *html.Node) bool {
		inlineStyle := false
		for current := node; current != nil; current = current.Parent {
			if _, found := attribute(current, "style"); found {
				inlineStyle = true
			}
		}
		if _, exists := attribute(node, "data-coming"); exists && !inlineStyle && !hidden(node) && strings.TrimSpace(text(node)) != "" {
			return true
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if hasLabel(child) {
				return true
			}
		}
		return false
	}
	var inspect func(*html.Node) error
	inspect = func(node *html.Node) error {
		if id, found := attribute(node, "data-feature"); found {
			if !slices.Contains(status.Features, id) {
				return fmt.Errorf("unknown advertised feature %q", id)
			}
			if !hidden(node) && !slices.Contains(status.Shipped, id) && !hasLabel(node) {
				return fmt.Errorf("unshipped feature %s needs a visible Coming label", id)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := inspect(child); err != nil {
				return err
			}
		}
		return nil
	}
	return inspect(document)
}
