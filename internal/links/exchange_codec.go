package links

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

var (
	// ErrRecordExchange refuses malformed, unauthentic or unbounded record traffic.
	ErrRecordExchange = i18n.Errorf("transport.errorRecordExchangeInvalid")
	// ErrExchangeQuota refuses exhausted authenticated peer/global allowances.
	ErrExchangeQuota = i18n.Errorf("transport.errorRecordExchangeQuota")
)

type exchangeRequest struct {
	Self   json.RawMessage `json:"self"`
	Cursor int             `json:"cursor"`
	Want   int             `json:"want"`
}
type exchangeResponse struct {
	Records []json.RawMessage `json:"records"`
	Next    int               `json:"next"`
}

func decodeExchangeObject(data []byte, out any, fields ...string) error {
	if len(data) == 0 || len(data) > policy.Exchange().FrameBytes-4 || !utf8.Valid(data) {
		return ErrRecordExchange
	}
	keys := make(map[string]bool, len(fields))
	for _, field := range fields {
		keys[field] = false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return ErrRecordExchange
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return ErrRecordExchange
		}
		key, ok := token.(string)
		if !ok {
			return ErrRecordExchange
		}
		seen, known := keys[key]
		if !known || seen {
			return ErrRecordExchange
		}
		keys[key] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return ErrRecordExchange
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return ErrRecordExchange
	}
	var tail any
	if err := decoder.Decode(&tail); err != io.EOF {
		return ErrRecordExchange
	}
	for _, seen := range keys {
		if !seen {
			return ErrRecordExchange
		}
	}
	if json.Unmarshal(data, out) != nil {
		return ErrRecordExchange
	}
	return nil
}

func decodeExchangeRequest(data []byte) (exchangeRequest, error) {
	var request exchangeRequest
	if decodeExchangeObject(data, &request, "self", "cursor", "want") != nil || request.Cursor < 0 || request.Cursor > addressbook.MaxRecords || request.Want < 1 || request.Want > policy.Exchange().RecordsPerFrame || len(request.Self) == 0 || len(request.Self) > addressbook.MaxRecordBytes || bytes.Equal(request.Self, []byte("null")) {
		return exchangeRequest{}, ErrRecordExchange
	}
	return request, nil
}
func decodeExchangeResponse(data []byte) (exchangeResponse, error) {
	var response exchangeResponse
	if decodeExchangeObject(data, &response, "records", "next") != nil || len(response.Records) < 1 || len(response.Records) > policy.Exchange().RecordsPerFrame || response.Next < 0 || response.Next > addressbook.MaxRecords {
		return exchangeResponse{}, ErrRecordExchange
	}
	for _, wire := range response.Records {
		if len(wire) == 0 || len(wire) > addressbook.MaxRecordBytes {
			return exchangeResponse{}, ErrRecordExchange
		}
	}
	return response, nil
}
