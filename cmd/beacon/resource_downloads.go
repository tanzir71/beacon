package main

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/platform/updatecheck"
	"github.com/tanzir71/beacon/internal/sites/runtimes"
)

type resourceEpoch struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func (runtime *peerRuntime) resourceAllowed(purpose string) bool {
	if !runtime.internetPathsAllowed() {
		return false
	}
	switch purpose {
	case "runtime":
		return true
	case "updates":
		return runtime.config().Updates.Check
	}
	return false
}

func (runtime *peerRuntime) invalidateResourceInvocations(purpose string) {
	runtime.resourceMu.Lock()
	var epochs []*resourceEpoch
	for name, epoch := range runtime.resourceEpochs {
		if purpose == "" || name == purpose {
			epochs = append(epochs, epoch)
			delete(runtime.resourceEpochs, name)
		}
	}
	runtime.resourceMu.Unlock()
	for _, epoch := range epochs {
		epoch.cancel()
	}
}

func (runtime *peerRuntime) closeResourceInvocations() {
	runtime.resourceMu.Lock()
	runtime.resourcesClosed = true
	runtime.resourceMu.Unlock()
	runtime.invalidateResourceInvocations("")
}

func (runtime *peerRuntime) refreshPaths() {
	runtime.invalidateResourceInvocations("")
	runtime.events.RefreshInternet()
	runtime.links.RefreshPolicy()
}

func (runtime *peerRuntime) resourceInvocation(parent context.Context, purpose string) (context.Context, func(), func(context.Context) error, error) {
	if parent.Err() != nil || !runtime.resourceAllowed(purpose) {
		return nil, nil, nil, internet.ErrAdmission
	}
	runtime.resourceMu.Lock()
	if runtime.resourcesClosed {
		runtime.resourceMu.Unlock()
		return nil, nil, nil, internet.ErrAdmission
	}
	if runtime.resourceEpochs == nil {
		runtime.resourceEpochs = make(map[string]*resourceEpoch, 2)
	}
	epoch := runtime.resourceEpochs[purpose]
	if epoch == nil {
		ctx, cancel := context.WithCancel(context.Background())
		epoch = &resourceEpoch{ctx: ctx, cancel: cancel}
		runtime.resourceEpochs[purpose] = epoch
	}
	runtime.resourceMu.Unlock()
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(epoch.ctx, cancel)
	check := func(operation context.Context) error {
		if err := operation.Err(); err != nil {
			return err
		}
		if ctx.Err() != nil || epoch.ctx.Err() != nil || !runtime.resourceAllowed(purpose) {
			return internet.ErrAdmission
		}
		runtime.resourceMu.Lock()
		current := !runtime.resourcesClosed && runtime.resourceEpochs[purpose] == epoch
		runtime.resourceMu.Unlock()
		if !current {
			return internet.ErrAdmission
		}
		return nil
	}
	return ctx, func() { stop(); cancel() }, check, nil
}

type reviewedResource struct {
	route  addressbook.ResourceSeedRoute
	ctx    context.Context
	client *internet.ResourceClient
	check  func(context.Context) error
	close  func()
}

// openReviewedResource selects one deterministic, fully reviewed source; failure
// never crawls or falls back to an unrelated endpoint. Import starts no action.
func (runtime *peerRuntime) openReviewedResource(ctx context.Context, purpose string, matches func(addressbook.SeedResource) bool) (reviewedResource, error) {
	invocation, stopInvocation, current, err := runtime.resourceInvocation(ctx, purpose)
	if err != nil {
		return reviewedResource{}, err
	}
	fail := func(err error) (reviewedResource, error) { stopInvocation(); return reviewedResource{}, err }
	routes, err := runtime.contacts.ResourceSeedRoutes(invocation, time.Now())
	if err != nil {
		return fail(err)
	}
	for _, route := range routes {
		if route.Resource.Purpose != purpose || !matches(route.Resource) {
			continue
		}
		lease, cancel, err := runtime.contacts.AuthorizeResourceSeedRoute(invocation, invocation, route, time.Now())
		if err != nil {
			return fail(err)
		}
		client, err := runtime.resources.ResourceClient(lease, route)
		if err != nil {
			cancel()
			return fail(err)
		}
		check := func(operation context.Context) error {
			if err := current(operation); err != nil {
				return err
			}
			if err := lease.Err(); err != nil {
				return err
			}
			validated, release, err := runtime.contacts.AuthorizeResourceSeedRoute(operation, lease, route, time.Now())
			if err != nil {
				return err
			}
			defer release()
			if err := validated.Err(); err != nil {
				return err
			}
			return current(operation)
		}
		return reviewedResource{route: route, ctx: lease, client: client, check: check, close: func() { _ = client.Close(); cancel(); stopInvocation() }}, nil
	}
	return fail(i18n.Errorf("seeds.errorResourceSourceRequired"))
}

func (runtime *peerRuntime) runtimeDownloadSource(ctx context.Context, pack runtimes.Pack) (runtimes.DownloadSource, error) {
	source, err := runtime.openReviewedResource(ctx, "runtime", func(resource addressbook.SeedResource) bool {
		return resource.Name == pack.Name && resource.Version == pack.Version && resource.OS == pack.OS && resource.Arch == pack.Arch && resource.SHA256 == pack.SHA256
	})
	if err != nil {
		return runtimes.DownloadSource{}, err
	}
	return runtimes.DownloadSource{URL: source.route.Resource.URL, Client: source.client, Context: source.ctx, Check: source.check, Close: source.close}, nil
}

func (runtime *peerRuntime) checkReviewedUpdate(ctx context.Context, options updatecheck.Options) (updatecheck.Notification, error) {
	source, err := runtime.openReviewedResource(ctx, "updates", func(resource addressbook.SeedResource) bool { return resource.Name == "beacon" })
	if err != nil {
		return updatecheck.Notification{}, err
	}
	defer source.close()
	options.Client, options.Endpoint, options.ReleasePrefix = source.client, source.route.Resource.URL, source.route.Resource.ReleasePrefix
	value, err := updatecheck.Check(source.ctx, options)
	if err == nil {
		err = source.check(ctx)
	}
	return value, err
}
