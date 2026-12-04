package peerhttp

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"strconv"

	"github.com/tanzir71/beacon/internal/links/policy"
)

type siteResponse struct {
	conn              net.Conn
	request           *http.Request
	reader            *bufio.Reader
	start             func() error
	startFile         func(int64) error
	stop              func()
	enabled, hijacked bool
	rejected          bool
	written, length   int64
	chunk             io.WriteCloser
	responseBytes     int64
	file              bool
}

// NewNativeResponse retains buffered control semantics until the publisher
// explicitly enables this response under an exact captured site grant.
func NewNativeResponse(conn net.Conn, request *http.Request, reader *bufio.Reader, start func() error, fileStart ...func(int64) error) *Response {
	r := NewResponse()
	r.native = &siteResponse{conn: conn, request: request, reader: reader, start: start, length: -1, responseBytes: policy.SiteHTTP().ResponseBytes}
	if len(fileStart) == 1 {
		r.native.startFile = fileStart[0]
	}
	return r
}

func (r *Response) EnableSite(owner context.Context) error {
	return r.enableTransfer(owner, policy.SiteHTTP().ResponseBytes, false)
}

// EnableFile is called by the authenticated object publisher after verifying
// the stored message, recipient and exact chunk/manifest. No request opts in.
func (r *Response) EnableFile(owner context.Context, responseBytes int64) error {
	if responseBytes <= 0 || responseBytes > policy.FileTransfers().ResponseBytes {
		return ErrHTTP
	}
	return r.enableTransfer(owner, responseBytes, true)
}

func (r *Response) enableTransfer(owner context.Context, responseBytes int64, file bool) error {
	previous := r.Owner
	r.Owner = owner
	if owner == nil || owner.Err() != nil {
		return ErrHTTP
	}
	if r.native == nil {
		return nil
	}
	n := r.native
	if n.enabled || r.status != 0 || r.body.Len() != 0 {
		return ErrHTTP
	}
	if file && n.startFile != nil {
		if err := n.startFile(responseBytes); err != nil {
			return err
		}
	} else if !file && n.start != nil {
		if err := n.start(); err != nil {
			return err
		}
	}
	var stops []func()
	for _, ctx := range []context.Context{owner, previous} {
		if ctx == nil {
			continue
		}
		done := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { _ = n.conn.Close(); close(done) })
		stops = append(stops, func() {
			if !stop() {
				<-done
			}
		})
	}
	n.stop = func() {
		for _, stop := range stops {
			stop()
		}
	}
	n.enabled = true
	n.responseBytes, n.file = responseBytes, file
	return nil
}

func (n *siteResponse) close() {
	if n.stop != nil {
		n.stop()
	}
}

func (n *siteResponse) writeHeader(r *Response, code int) {
	if r.status != 0 || r.failed || n.hijacked {
		return
	}
	if code < 200 || code > 599 || r.Owner.Err() != nil {
		r.failed = true
		return
	}
	Protect(r.header)
	if value := r.header.Get("Content-Length"); value != "" {
		length, err := strconv.ParseInt(value, 10, 64)
		if err != nil || length < 0 {
			r.failed = true
			return
		}
		if length > n.responseBytes {
			// A refused resource is not a broken transport path. Send a bounded
			// terminal refusal before any source bytes, then abort upstream copy.
			r.header = make(http.Header)
			r.header.Set("Content-Length", "0")
			n.writeHeader(r, http.StatusRequestEntityTooLarge)
			n.rejected = true
			return
		}
		n.length = length
	}
	noBody := n.request.Method == http.MethodHead || code == http.StatusNoContent || code == http.StatusNotModified
	if !noBody && n.length < 0 {
		r.header.Set("Transfer-Encoding", "chunked")
		n.chunk = httputil.NewChunkedWriter(n.conn)
	}
	r.header.Set("Connection", "close")
	var header bytes.Buffer
	_, _ = fmt.Fprintf(&header, "HTTP/1.1 %d %s\r\n", code, http.StatusText(code))
	if err := r.header.Write(&header); err != nil || header.Len() > policy.PeerHTTP().HeaderBytes-2 {
		r.failed = true
		return
	}
	_, _ = header.WriteString("\r\n")
	if _, err := n.conn.Write(header.Bytes()); err != nil {
		r.failed = true
		return
	}
	r.status = code
}

func (n *siteResponse) write(r *Response, b []byte) (int, error) {
	if n.rejected {
		return 0, ErrHTTP
	}
	if r.failed || n.hijacked || r.Owner.Err() != nil || n.written+int64(len(b)) > n.responseBytes {
		r.failed = true
		return 0, ErrHTTP
	}
	if r.status == 0 {
		if r.header.Get("Content-Type") == "" {
			r.header.Set("Content-Type", http.DetectContentType(b))
		}
		n.writeHeader(r, http.StatusOK)
	}
	if r.failed {
		return 0, ErrHTTP
	}
	if n.request.Method == http.MethodHead || r.status == http.StatusNoContent || r.status == http.StatusNotModified {
		return len(b), nil
	}
	if n.length >= 0 && n.written+int64(len(b)) > n.length {
		r.failed = true
		return 0, ErrHTTP
	}
	var w io.Writer = n.conn
	if n.chunk != nil {
		w = n.chunk
	}
	count, err := w.Write(b)
	n.written += int64(count)
	if err != nil {
		r.failed = true
	}
	return count, err
}

// Rejected reports only a locally generated, already framed size refusal. It
// allows the native owner to finish that response after ReverseProxy aborts its
// source copy, rather than quarantining an otherwise healthy connection.
func (r *Response) Rejected() bool {
	return r.native != nil && r.native.rejected && r.status == http.StatusRequestEntityTooLarge && !r.failed
}

func (n *siteResponse) finish(r *Response) error {
	if r.failed || r.Owner.Err() != nil {
		return ErrHTTP
	}
	if n.hijacked {
		return nil
	}
	if r.status == 0 {
		n.writeHeader(r, http.StatusOK)
	}
	if r.failed {
		return ErrHTTP
	}
	if n.chunk != nil {
		if err := n.chunk.Close(); err != nil {
			return err
		}
		_, err := io.WriteString(n.conn, "\r\n")
		return err
	}
	if n.request.Method != http.MethodHead && r.status != http.StatusNoContent && r.status != http.StatusNotModified && n.length >= 0 && n.written != n.length {
		return ErrHTTP
	}
	return nil
}

func (r *Response) Flush() {
	if r.native != nil && r.native.enabled && r.status == 0 {
		r.native.writeHeader(r, http.StatusOK)
	}
}

func (r *Response) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	n := r.native
	if n == nil || !n.enabled || n.file || n.hijacked || r.status != 0 || r.failed || r.Owner.Err() != nil || !WebSocketRequest(n.request) {
		return nil, nil, http.ErrNotSupported
	}
	n.hijacked = true
	conn := &tunnelConn{Conn: n.conn, reader: n.reader, readLeft: policy.SiteHTTP().TunnelBytes, writeLeft: policy.SiteHTTP().TunnelBytes + int64(policy.PeerHTTP().HeaderBytes)}
	return conn, bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn)), nil
}

type tunnelConn struct {
	net.Conn
	reader              io.Reader
	readLeft, writeLeft int64 // One reader and one writer, as required by net.Conn.
	header              bytes.Buffer
	headerDone          bool
}

func (c *tunnelConn) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	if c.readLeft <= 0 {
		_ = c.Close()
		return 0, ErrHTTP
	}
	b = b[:min(int64(len(b)), c.readLeft)]
	n, err := c.reader.Read(b)
	c.readLeft -= int64(n)
	return n, err
}
func (c *tunnelConn) Write(b []byte) (int, error) {
	if !c.headerDone {
		prefix := b[:min(len(b), policy.PeerHTTP().HeaderBytes-c.header.Len())]
		_, _ = c.header.Write(prefix)
		if bytes.Contains(c.header.Bytes(), []byte("\r\n\r\n")) {
			c.headerDone = true
			c.header.Reset()
		} else if len(prefix) != len(b) || c.header.Len() == policy.PeerHTTP().HeaderBytes {
			_ = c.Close()
			return 0, ErrHTTP
		}
	}
	if int64(len(b)) > c.writeLeft {
		_ = c.Close()
		return 0, ErrHTTP
	}
	n, err := c.Conn.Write(b)
	c.writeLeft -= int64(n)
	return n, err
}

type streamBody struct {
	reader io.Reader
	conn   net.Conn
	left   int64
}

func (b *streamBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.left == 0 {
		var extra [1]byte
		n, err := b.reader.Read(extra[:])
		_ = b.Close()
		if n != 0 {
			return 0, ErrHTTP
		}
		return 0, err
	}
	p = p[:min(int64(len(p)), b.left)]
	n, err := b.reader.Read(p)
	b.left -= int64(n)
	if err != nil {
		_ = b.Close()
	}
	return n, err
}
func (b *streamBody) Close() error { return b.conn.Close() }

type upgradedBody struct {
	*streamBody
	leftWrite int64
}

func (b *upgradedBody) Write(p []byte) (int, error) {
	if int64(len(p)) > b.leftWrite {
		_ = b.Close()
		return 0, ErrHTTP
	}
	n, err := b.conn.Write(p)
	b.leftWrite -= int64(n)
	return n, err
}

// ReadSiteResponse returns bounded streaming ownership to the caller. The
// connection must release its native request/memory/context leases on Close.
func ReadSiteResponse(conn net.Conn, request *http.Request) (*http.Response, error) {
	limit := policy.SiteHTTP().ResponseBytes
	fileLimit, file := FileResponseLimit(request.Context())
	if file {
		limit = fileLimit
	}
	r, err := headerReader(bufio.NewReader(conn))
	if err != nil {
		return nil, err
	}
	reader := bufio.NewReader(r)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		return nil, err
	}
	if response.ProtoMajor != 1 || response.ProtoMinor != 1 || response.StatusCode > 599 {
		return nil, ErrHTTP
	}
	if response.StatusCode == http.StatusSwitchingProtocols {
		if file || !validWebSocketResponse(response, request) {
			return nil, ErrHTTP
		}
		response.Body = &upgradedBody{&streamBody{reader, conn, policy.SiteHTTP().TunnelBytes}, policy.SiteHTTP().TunnelBytes}
	} else {
		if response.StatusCode < 200 || response.ContentLength > limit || len(response.Trailer) != 0 {
			return nil, ErrHTTP
		}
		response.Body = &streamBody{response.Body, conn, limit}
	}
	ProtectResponse(response)
	return response, nil
}
