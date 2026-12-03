package internet

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type resourceSources interface {
	ResourceInternetRoute(context.Context, addressbook.ResourceSeedRoute, string, time.Time) (addressbook.InternetSeedRoute, error)
	AuthorizeResourceSeedRoute(context.Context, context.Context, addressbook.ResourceSeedRoute, time.Time) (context.Context, context.CancelFunc, error)
}

// ResourceClient owns one explicit resource request, its reviewed redirects and
// response body. Runtime actions get a finite active transfer; update metadata
// retains ordinary traffic admission. Close cancels and joins all owned I/O.
type ResourceClient struct {
	transport  *Transport
	sources    resourceSources
	route      addressbook.ResourceSeedRoute
	ctx        context.Context
	cancel     context.CancelFunc
	active     *policy.ActiveTransfer
	mu         sync.Mutex
	clients    map[string]*Client
	closed     bool
	used       atomic.Bool
	once       sync.Once
	operations sync.WaitGroup
}

func (t *Transport) ResourceClient(ctx context.Context, route addressbook.ResourceSeedRoute) (*ResourceClient, error) {
	if t == nil || t.sources == nil || t.allowed == nil || !t.allowed() || t.connections == nil || t.traffic == nil {
		return nil, ErrAdmission
	}
	sources, ok := t.sources.(resourceSources)
	if !ok {
		return nil, ErrAdmission
	}
	lease, cancel, err := sources.AuthorizeResourceSeedRoute(ctx, ctx, route, time.Now())
	if err != nil {
		return nil, err
	}
	route.Resource.Redirects = slices.Clone(route.Resource.Redirects)
	r := &ResourceClient{transport: t, sources: sources, route: route, ctx: lease, cancel: cancel, clients: make(map[string]*Client)}
	return r, nil
}

func (r *ResourceClient) begin() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	r.operations.Add(1)
	return true
}

func (r *ResourceClient) current(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if !r.transport.allowed() {
		return ErrAdmission
	}
	return nil
}

// Do allows only the signed initial GET. Standard redirect handling uses the
// same reviewed artifact and at most three exact alternate destinations.
func (r *ResourceClient) Do(request *http.Request) (*http.Response, error) {
	if request == nil || request.URL == nil || request.URL.String() != r.route.Resource.URL || !r.used.CompareAndSwap(false, true) || !r.begin() {
		return nil, ErrAdmission
	}
	defer r.operations.Done()
	if err := r.current(request.Context()); err != nil {
		r.shutdown()
		return nil, err
	}
	if r.route.Resource.Purpose == "runtime" {
		active, ok := r.transport.traffic.NewActiveTransfer(r.route.Resource.MaxBytes)
		if !ok {
			r.shutdown()
			return nil, ErrAdmission
		}
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			active.Close()
			return nil, ErrAdmission
		}
		r.active = active
		r.mu.Unlock()
	}
	ctx, cancel := context.WithTimeout(request.Context(), time.Duration(policy.ResourceHTTP().LifetimeMillis)*time.Millisecond)
	stop := context.AfterFunc(r.ctx, cancel)
	// Keep the request context alive through its response body, including waits.
	client := &http.Client{Transport: resourceRoundTripper{r}, CheckRedirect: func(next *http.Request, previous []*http.Request) error {
		if len(previous) > policy.ResourceHTTP().Redirects || !slices.Contains(r.route.Resource.Redirects, next.URL.String()) {
			return ErrAdmission
		}
		next.Header.Del("Referer")
		return r.current(next.Context())
	}}
	response, err := client.Do(request.Clone(ctx))
	if err != nil {
		stop()
		cancel()
		r.shutdown()
		return nil, err
	}
	response.Body = &resourceResponseBody{ReadCloser: response.Body, owner: r, ctx: ctx, remaining: r.route.Resource.MaxBytes, finish: func() { stop(); cancel() }}
	return response, nil
}

type resourceRoundTripper struct{ owner *ResourceClient }

func (round resourceRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	r := round.owner
	if err := r.current(request.Context()); err != nil {
		return nil, err
	}
	resource := r.route.Resource
	if request.URL.String() != resource.URL && !slices.Contains(resource.Redirects, request.URL.String()) {
		return nil, ErrAdmission
	}
	key := request.URL.Scheme + "://" + request.URL.Host
	r.mu.Lock()
	c := r.clients[key]
	closed := r.closed
	r.mu.Unlock()
	if closed {
		return nil, ErrAdmission
	}
	if c == nil {
		route, err := r.sources.ResourceInternetRoute(request.Context(), r.route, request.URL.String(), time.Now())
		if err != nil {
			return nil, err
		}
		c, err = r.transport.newClient(r.ctx, route, &resource, r.active)
		if err != nil {
			return nil, err
		}
		r.mu.Lock()
		if r.closed || len(r.clients) >= policy.ResourceHTTP().Redirects+1 {
			r.mu.Unlock()
			_ = c.Close()
			return nil, ErrAdmission
		}
		r.clients[key] = c
		r.mu.Unlock()
	}
	return c.RoundTrip(request)
}

func (r *ResourceClient) shutdown() {
	r.once.Do(func() {
		r.mu.Lock()
		r.closed = true
		clients := make([]*Client, 0, len(r.clients))
		for _, client := range r.clients {
			clients = append(clients, client)
		}
		active := r.active
		r.mu.Unlock()
		r.cancel()
		for _, client := range clients {
			_ = client.Close()
		}
		active.Close()
	})
}

func (r *ResourceClient) Close() error {
	r.shutdown()
	r.operations.Wait()
	return nil
}

type resourceResponseBody struct {
	io.ReadCloser
	owner     *ResourceClient
	ctx       context.Context
	remaining int64
	finish    func()
	once      sync.Once
	err       error
}

func (body *resourceResponseBody) Read(buffer []byte) (int, error) {
	if !body.owner.begin() {
		return 0, ErrAdmission
	}
	defer body.owner.operations.Done()
	if err := body.owner.current(body.ctx); err != nil {
		return 0, err
	}
	buffer = buffer[:min(int64(len(buffer)), body.remaining+1)]
	n, err := body.ReadCloser.Read(buffer)
	if int64(n) > body.remaining {
		n = int(body.remaining)
		body.remaining = 0
		body.owner.shutdown()
		return n, ErrAdmission
	}
	body.remaining -= int64(n)
	if failure := body.owner.current(body.ctx); failure != nil {
		return 0, failure
	}
	return n, err
}

func (body *resourceResponseBody) Close() error {
	body.once.Do(func() {
		body.finish()
		body.err = errors.Join(body.ReadCloser.Close(), body.owner.Close())
	})
	return body.err
}

// roundTripResource shares the existing raw DNS/TLS/socket guards. Same-origin
// reviewed redirects can reuse the admitted HTTP/1.1 connection; any second
// physical dial still needs the original one-use permit and therefore fails.
func (c *Client) roundTripResource(request *http.Request) (*http.Response, error) {
	resource := c.resource
	if request == nil || request.URL == nil || request.Method != http.MethodGet || request.Body != nil || request.ContentLength != 0 || len(request.TransferEncoding) != 0 || request.URL.Opaque != "" || request.URL.User != nil || request.URL.Scheme != "https" || request.URL.Host != c.endpoint.Host || request.Host != "" && request.Host != request.URL.Host || request.URL.String() != resource.URL && !slices.Contains(resource.Redirects, request.URL.String()) {
		return nil, ErrAdmission
	}
	var headerBytes int
	for name, values := range request.Header {
		switch strings.ToLower(name) {
		case "authorization", "proxy-authorization", "cookie", "upgrade", "connection", "proxy-connection", "range", "accept-encoding", "content-length", "transfer-encoding", "trailer", "host":
			return nil, ErrAdmission
		}
		for _, value := range values {
			headerBytes += len(name) + len(value) + 4
		}
	}
	if int64(headerBytes) > policy.Internet().ResponseHeaderBytes || !c.beginOperation() {
		return nil, ErrAdmission
	}
	defer c.operations.Done()
	if err := c.check(request.Context()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(request.Context())
	stop := context.AfterFunc(c.ctx, cancel)
	timer := time.AfterFunc(time.Duration(policy.Internet().AttemptMillis)*time.Millisecond, cancel)
	finished := false
	defer func() {
		timer.Stop()
		if !finished {
			stop()
			cancel()
		}
	}()
	if c.used.CompareAndSwap(false, true) {
		finish, ok := c.owner.traffic.BeginHandshake()
		if !ok {
			return nil, ErrAdmission
		}
		defer finish()
		reservation, err := c.owner.sources.ReserveInternetDial(ctx, c.route, time.Now())
		if err != nil || !reservation.Granted() {
			if err == nil {
				err = ErrAdmission
			}
			return nil, err
		}
		c.reservation = reservation
	} else if !c.succeeded.Load() {
		return nil, ErrAdmission
	}
	response, err := c.backend.RoundTrip(request.Clone(ctx))
	if err != nil {
		_ = c.shutdown()
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode > 599 || response.ContentLength > resource.MaxBytes || response.Header.Get("Content-Encoding") != "" && !strings.EqualFold(response.Header.Get("Content-Encoding"), "identity") {
		_ = response.Body.Close()
		return nil, ErrAdmission
	}
	if response.StatusCode < 400 {
		if err := c.sourceSucceeded(ctx); err != nil {
			_ = response.Body.Close()
			return nil, err
		}
	}
	finished = true
	response.Body = &resourceHeaderBody{ReadCloser: response.Body, finish: func() { stop(); cancel() }}
	return response, nil
}

type resourceHeaderBody struct {
	io.ReadCloser
	finish func()
	once   sync.Once
	err    error
}

func (body *resourceHeaderBody) Close() error {
	body.once.Do(func() {
		body.err = body.ReadCloser.Close()
		body.finish()
	})
	return body.err
}
