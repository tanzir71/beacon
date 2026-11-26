package links

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestRecordExchangeCodecRefusesAmbiguousOrUnboundedObjects(t *testing.T) {
	valid := []byte(`{"self":{"record":"opaque"},"cursor":0,"want":8}`)
	if _, err := decodeExchangeRequest(valid); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		[]byte(`{"self":{},"cursor":0,"cursor":1,"want":1}`),
		[]byte(`{"self":{},"cursor":0,"want":1,"private_name":"leak"}`),
		[]byte(`{"self":{},"cursor":0,"want":1} {}`),
		[]byte(`{"self":{},"cursor":-1,"want":1}`),
		[]byte(`{"self":{},"cursor":501,"want":1}`),
		[]byte(`{"self":{},"cursor":0,"want":9}`),
		[]byte(`{"self":null,"cursor":0,"want":1}`),
		[]byte(`{"self":{},"want":1}`),
		bytes.Repeat([]byte("!"), policy.Exchange().FrameBytes),
	} {
		if _, err := decodeExchangeRequest(bad); err == nil {
			t.Fatal("invalid request accepted", string(bad[:min(len(bad), 100)]))
		}
	}
	for _, bad := range [][]byte{[]byte(`{"records":[],"next":0}`), []byte(`{"records":[{}],"next":-1}`), []byte(`{"records":[{}],"next":0,"next":1}`)} {
		if _, err := decodeExchangeResponse(bad); err == nil {
			t.Fatal("invalid response accepted")
		}
	}
}

func FuzzRecordExchangeObjects(f *testing.F) {
	f.Add([]byte(`{"self":{},"cursor":0,"want":8}`))
	f.Add([]byte(`{"records":[{}],"next":0}`))
	f.Add([]byte(`{"records":null,"next":0}`))
	f.Fuzz(func(t *testing.T, wire []byte) {
		if request, err := decodeExchangeRequest(wire); err == nil {
			if request.Want < 1 || request.Want > policy.Exchange().RecordsPerFrame || request.Cursor < 0 || request.Cursor > 500 {
				t.Fatal("unbounded accepted request")
			}
			encoded, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := decodeExchangeRequest(encoded); err != nil {
				t.Fatal("request not reparseable", err)
			}
		}
		if response, err := decodeExchangeResponse(wire); err == nil {
			if len(response.Records) < 1 || len(response.Records) > policy.Exchange().RecordsPerFrame || response.Next < 0 || response.Next > 500 {
				t.Fatal("unbounded accepted response")
			}
		}
	})
}
