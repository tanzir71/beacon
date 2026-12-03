// Package peerhttp defines bounded HTTP/1.1 exchanges inside authenticated links.
package peerhttp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
)

var ErrHTTP = i18n.Errorf("sites.peerInvalidHTTP")

const Sandbox = "sandbox allow-scripts allow-forms"

func ValidPath(value string) bool {
	return len(value) <= policy.PeerHTTP().HeaderBytes && strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && !strings.ContainsAny(value, "\\\x00\r\n") && (path.Clean(value) == strings.TrimSuffix(value, "/") || value == "/")
}

func WorkerRequest(h http.Header) bool {
	return h.Get("Service-Worker") != "" || strings.EqualFold(h.Get("Sec-Fetch-Dest"), "serviceworker")
}

// Cookies have no port isolation, so both gateway and publisher strip them.
// Connection-named fields cannot smuggle credentials or override the sandbox.
func Strip(h http.Header) {
	for _, key := range strings.Split(h.Get("Connection"), ",") {
		h.Del(strings.TrimSpace(key))
	}
	for key := range h {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "x-forwarded-") || strings.HasPrefix(lower, "proxy-") {
			h.Del(key)
		}
	}
	for _, key := range []string{"Cookie", "Cookie2", "Set-Cookie", "Set-Cookie2", "Authorization", "WWW-Authenticate", "Connection", "Keep-Alive", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Forwarded", "Origin", "Referer", "X-Beacon-Operator", "X-Beacon-CSRF", "X-Beacon-Phone-CSRF"} {
		h.Del(key)
	}
}

func Protect(h http.Header) {
	Strip(h)
	h.Set("Content-Security-Policy", Sandbox)
	h.Del("Content-Security-Policy-Report-Only")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Del("Refresh")
	if target := h.Get("Location"); target != "" {
		u, err := url.Parse(target)
		if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(target, "//") {
			h.Del("Location")
		}
	}
}

func headerReader(r *bufio.Reader) (io.Reader, error) {
	var header bytes.Buffer
	for {
		line, err := r.ReadSlice('\n')
		if header.Len()+len(line) > policy.PeerHTTP().HeaderBytes {
			return nil, ErrHTTP
		}
		header.Write(line)
		if err != nil {
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			return nil, err
		}
		if bytes.Equal(line, []byte("\r\n")) {
			return io.MultiReader(bytes.NewReader(header.Bytes()), r), nil
		}
	}
}

func ReadRequest(wire io.Reader) (*http.Request, error) {
	request, _, err := ReadStreamRequest(wire)
	return request, err
}

// ReadStreamRequest retains buffered bytes after the headers for an admitted
// WebSocket tunnel. Request bodies remain fully bounded before dispatch.
func ReadStreamRequest(wire io.Reader) (*http.Request, *bufio.Reader, error) {
	limited := &io.LimitedReader{R: wire, N: int64(2*policy.PeerHTTP().HeaderBytes + policy.PeerHTTP().RequestBytes)}
	r, err := headerReader(bufio.NewReader(limited))
	if err != nil {
		return nil, nil, err
	}
	reader := bufio.NewReader(r)
	request, err := http.ReadRequest(reader)
	if err != nil {
		return nil, nil, err
	}
	if request.ProtoMajor != 1 || request.ProtoMinor != 1 || request.URL.IsAbs() || request.URL.Host != "" || request.URL.Opaque != "" || !ValidPath(request.URL.Path) || len(request.URL.RawQuery) > 4096 || WorkerRequest(request.Header) || request.Method == "CONNECT" || request.Method == "TRACE" || request.ContentLength > int64(policy.PeerHTTP().RequestBytes) {
		return nil, nil, ErrHTTP
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, int64(policy.PeerHTTP().RequestBytes)+1))
	if err != nil || len(body) > policy.PeerHTTP().RequestBytes || len(request.Trailer) > 0 {
		return nil, nil, ErrHTTP
	}
	if request.Header.Get("Upgrade") != "" && !WebSocketRequest(request) {
		return nil, nil, ErrHTTP
	}
	StripRequest(request.Header)
	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	if len(body) == 0 {
		request.Body = http.NoBody
	}
	request.TransferEncoding, request.Trailer, request.Close = nil, nil, !WebSocketRequest(request)
	limited.N = policy.SiteHTTP().TunnelBytes + int64(policy.PeerHTTP().HeaderBytes)
	return request, reader, nil
}

func ReadResponse(wire io.Reader, request *http.Request) (*http.Response, error) {
	r, err := headerReader(bufio.NewReader(io.LimitReader(wire, int64(2*policy.PeerHTTP().HeaderBytes+policy.PeerHTTP().ResponseBytes))))
	if err != nil {
		return nil, err
	}
	response, err := http.ReadResponse(bufio.NewReader(r), request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.ContentLength > int64(policy.PeerHTTP().ResponseBytes) {
		return nil, ErrHTTP
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, int64(policy.PeerHTTP().ResponseBytes)+1))
	if err != nil || len(body) > policy.PeerHTTP().ResponseBytes || len(response.Trailer) > 0 {
		return nil, ErrHTTP
	}
	Protect(response.Header)
	response.Body = io.NopCloser(bytes.NewReader(body))
	if request.Method != http.MethodHead {
		response.ContentLength = int64(len(body))
		response.Header.Set("Content-Length", strconv.Itoa(len(body)))
	}
	response.TransferEncoding, response.Trailer, response.Close = nil, nil, true
	return response, nil
}

// Response buffers at most one bounded control response. Native site responses
// can stream or upgrade only after EnableSite binds their exact publisher grant.
// Neither mode injects page markup or permits an unbounded transfer.
type Response struct {
	header  http.Header
	status  int
	body    bytes.Buffer
	failed  bool
	Owner   context.Context // Optional captured site grant; never serialized.
	Release func()          // Optional operation lease, released after the native write.
	native  *siteResponse
}

func (r *Response) Close() {
	if r.native != nil {
		r.native.close()
	}
	if r.Release != nil {
		r.Release()
		r.Release = nil
	}
}

func NewResponse() *Response            { return &Response{header: make(http.Header)} }
func (r *Response) Header() http.Header { return r.header }
func (r *Response) WriteHeader(code int) {
	if r.native != nil && r.native.enabled {
		r.native.writeHeader(r, code)
		return
	}
	if r.status == 0 {
		if code < 200 || code > 599 {
			r.failed = true
			return
		}
		r.status = code
	}
}
func (r *Response) Write(b []byte) (int, error) {
	if r.native != nil && r.native.enabled {
		return r.native.write(r, b)
	}
	if r.body.Len()+len(b) > policy.PeerHTTP().ResponseBytes {
		r.failed = true
		return 0, ErrHTTP
	}
	if r.status == 0 {
		if r.header.Get("Content-Type") == "" {
			r.header.Set("Content-Type", http.DetectContentType(b))
		}
		r.WriteHeader(http.StatusOK)
	}
	return r.body.Write(b)
}
func (r *Response) WriteTo(w io.Writer, request *http.Request) error {
	if r.native != nil && r.native.enabled {
		return r.native.finish(r)
	}
	if r.failed || r.Owner != nil && r.Owner.Err() != nil {
		return ErrHTTP
	}
	if r.status == 0 {
		r.status = http.StatusOK
	}
	Protect(r.header)
	length := int64(r.body.Len())
	if request.Method == http.MethodHead {
		if value := r.header.Get("Content-Length"); value != "" {
			var err error
			length, err = strconv.ParseInt(value, 10, 64)
			if err != nil || length < 0 || length > int64(policy.PeerHTTP().ResponseBytes) {
				return ErrHTTP
			}
		}
	}
	r.header.Set("Content-Length", strconv.FormatInt(length, 10))
	response := http.Response{StatusCode: r.status, ProtoMajor: 1, ProtoMinor: 1, Header: r.header, ContentLength: length, Body: io.NopCloser(bytes.NewReader(r.body.Bytes())), Close: true, Request: request}
	var header bytes.Buffer
	if err := r.header.Write(&header); err != nil || header.Len() > policy.PeerHTTP().HeaderBytes-128 {
		return ErrHTTP
	}
	return response.Write(w)
}
