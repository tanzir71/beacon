package router

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"

	"github.com/tanzir71/beacon/internal/links/policy"
)

const gatewayBodyBytes = 64 << 10

func validGatewayURL(plan gatewayPlan, u *url.URL) bool {
	if u == nil || len(u.String()) > 512 || u.Scheme != "http" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || ip != plan.gateway {
		return false
	}
	port := u.Port()
	if port == "" {
		return true
	}
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0
}

type gatewayHTTP struct {
	plan      gatewayPlan
	transport *http.Transport
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	closed    bool
	dials     sync.WaitGroup
	conns     map[*gatewayConn]struct{}
	closeOnce sync.Once
}

func newGatewayHTTP(plan gatewayPlan, budget *policy.ConnectionBudget) (*gatewayHTTP, http.Client) {
	bound := &gatewayHTTP{plan: plan}
	bound.ctx, bound.cancel = context.WithCancel(context.Background())
	bound.conns = make(map[*gatewayConn]struct{})
	bound.transport = &http.Transport{Proxy: nil, DisableKeepAlives: true, DisableCompression: true,
		MaxConnsPerHost: 1, MaxIdleConns: 1, MaxResponseHeaderBytes: 8 << 10,
		ResponseHeaderTimeout: OperationTimeout, TLSHandshakeTimeout: OperationTimeout,
		DialContext: func(ctx context.Context, family, address string) (net.Conn, error) {
			endpoint, err := netip.ParseAddrPort(address)
			if err != nil || endpoint.Addr() != plan.gateway || endpoint.Port() == 0 || family != "tcp" && family != "tcp4" {
				return nil, ErrResponse
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			bound.mu.Lock()
			if bound.closed {
				bound.mu.Unlock()
				return nil, ErrClosed
			}
			bound.dials.Add(1)
			bound.mu.Unlock()
			defer bound.dials.Done()
			op, cancel := context.WithCancel(ctx)
			stop := context.AfterFunc(bound.ctx, cancel)
			defer func() { stop(); cancel() }()
			release, ok := budget.Acquire(policy.AuxiliaryConnection)
			if !ok {
				return nil, ErrUnavailable
			}
			dialer := net.Dialer{Timeout: OperationTimeout, KeepAlive: -1, LocalAddr: &net.TCPAddr{IP: net.IP(plan.local.AsSlice())}}
			conn, err := dialer.DialContext(op, "tcp4", address)
			if err != nil {
				release()
				return nil, err
			}
			wrapped := &gatewayConn{Conn: conn, owner: bound, release: release}
			bound.mu.Lock()
			if bound.closed {
				bound.mu.Unlock()
				_ = wrapped.Close()
				return nil, ErrClosed
			}
			bound.conns[wrapped] = struct{}{}
			bound.mu.Unlock()
			return wrapped, nil
		}}
	return bound, http.Client{Transport: bound, Timeout: OperationTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrResponse }}
}

func (h *gatewayHTTP) RoundTrip(request *http.Request) (*http.Response, error) {
	if !validGatewayURL(h.plan, request.URL) || request.Method != http.MethodGet && request.Method != http.MethodPost || request.ContentLength > 8<<10 {
		return nil, ErrResponse
	}
	h.mu.Lock()
	closed := h.closed
	h.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	response, err := h.transport.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, gatewayBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > gatewayBodyBytes {
		return nil, ErrResponse
	}
	response.Body = io.NopCloser(bytes.NewReader(data))
	return response, nil
}

func (h *gatewayHTTP) close() {
	h.closeOnce.Do(func() {
		h.mu.Lock()
		h.closed = true
		h.mu.Unlock()
		h.cancel()
		h.dials.Wait()
		h.transport.CloseIdleConnections()
		h.mu.Lock()
		connections := make([]*gatewayConn, 0, len(h.conns))
		for conn := range h.conns {
			connections = append(connections, conn)
		}
		h.mu.Unlock()
		for _, conn := range connections {
			_ = conn.Close()
		}
	})
}

type gatewayConn struct {
	net.Conn
	owner   *gatewayHTTP
	release func()
	once    sync.Once
	err     error
}

func (c *gatewayConn) Close() error {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.release()
		c.owner.mu.Lock()
		delete(c.owner.conns, c)
		c.owner.mu.Unlock()
	})
	return c.err
}
