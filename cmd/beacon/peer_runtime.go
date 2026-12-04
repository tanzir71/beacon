package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/app/drill"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	peerlinks "github.com/tanzir71/beacon/internal/links"
	"github.com/tanzir71/beacon/internal/links/defaultseeds"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/router"
	"github.com/tanzir71/beacon/internal/platform/activity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

type peerRuntime struct {
	identity        *identity.Identity
	links           *peerlinks.Service
	contacts        *peerlinks.ContactsService
	events          *events.Service
	drill           *drill.Controller
	lighthouse      *lighthouse.Session
	router          *router.Session
	config          func() config.Config
	allowLAN        bool
	connections     *policy.ConnectionBudget
	traffic         *policy.TrafficBudget
	siteHTTP        http.Handler // Bound before starting the four-service supervisor.
	activity        *activity.Monitor
	resources       *internet.Transport
	resourceMu      sync.Mutex
	resourceEpochs  map[string]*resourceEpoch
	resourcesClosed bool
}

func newPeerRuntime(directory string, allowLAN bool, configuration func() config.Config, routerFactories ...router.Factory) (*peerRuntime, func(), error) {
	cleanup := func() {}
	if directory == "" {
		var err error
		directory, err = os.MkdirTemp("", "beacon-session-")
		if err != nil {
			return nil, cleanup, err
		}
		cleanup = func() { _ = os.RemoveAll(directory) }
	}
	key, err := identity.Open(filepath.Join(directory, "identity.key"))
	if err != nil {
		cleanup()
		return nil, func() {}, i18n.Errorf("cli.openInstallationIdentity", err)
	}
	runtime := &peerRuntime{identity: key, config: configuration, allowLAN: allowLAN, connections: policy.NewConnectionBudget(), traffic: policy.NewTrafficBudget()}
	runtime.lighthouse = lighthouse.NewSession()
	runtime.router = router.NewSession()
	previousCleanup := cleanup
	cleanup = func() {
		runtime.closeResourceInvocations()
		runtime.router.Close()
		runtime.lighthouse.Close()
		previousCleanup()
	}
	var routerFactory router.Factory
	if len(routerFactories) > 0 {
		routerFactory = routerFactories[0]
	}
	runtime.contacts = peerlinks.NewContactsService(key, filepath.Join(directory, "contacts.db"), peerlinks.WithBundledInternetSeeds(defaultseeds.Document()))
	runtime.activity = activity.NewMonitor()
	runtime.resources = internet.New(runtime.contacts, runtime.connections, runtime.traffic, runtime.internetPathsAllowed, internet.Options{StateDirectory: directory})
	peerAvailable := make(chan string, policy.MaxConnections)
	runtime.events = events.NewService(events.Options{
		Identity: key, DatabasePath: filepath.Join(directory, "messages.db"),
		Paths:               runtime.messagePaths,
		PhonePaths:          runtime.phoneMessagePaths,
		AttachmentRoundTrip: runtime.siteRoundTrip,
		Policy:              runtime.deliveryPolicy,
		PeerAvailable:       peerAvailable,
		Mailboxes:           runtime.mailboxSources,
		Squares:             &events.SquareOptions{Enabled: func() bool { return runtime.config().Messages.Squares }, Allowed: func() bool { return runtime.peerPathsAllowed() || runtime.peerInternetPathsAllowed() }, Peers: runtime.squarePeers, Exchange: runtime.exchangeSquare},
		Internet:            &events.InternetOptions{Sources: runtime.contacts, Transport: runtime.resources, Activity: runtime.activity},
	})
	runtime.links = peerlinks.NewService(peerlinks.Options{
		Identity: key, DisplayName: configuration().People.DisplayName,
		Receive: runtime.events.Receive, Records: runtime.contacts,
		ReceiveVia: func(ctx context.Context, family, sender string, payload []byte) error {
			return runtime.events.ReceivePeerVia(ctx, events.PathKind(family), sender, payload)
		},
		ReceiveHosted: func(ctx context.Context, family, host string, payload []byte) ([]byte, error) {
			return runtime.events.ReceiveHosted(ctx, events.PathKind(family), host, payload)
		},
		AllowOutbound: runtime.peerPathsAllowed,
		AllowWAN:      runtime.peerInternetPathsAllowed,
		AllowMailbox:  runtime.peerMailboxPathsAllowed,
		Connections:   runtime.connections,
		Traffic:       runtime.traffic,
		PeerAvailable: peerAvailable,
		Lighthouse:    runtime.lighthouse,
		RouterMapping: runtime.router,
		RouterFactory: routerFactory,
		Mailbox:       runtime.events,
		ServePeerHTTP: runtime.servePeerHTTP,
	})
	runtime.drill = drill.New(drill.Options{
		ActiveInternet:      func() int { return runtime.events.InternetStatus().Active },
		ActivePeerInternet:  runtime.links.InternetConnectionCount,
		PeerConnectionLimit: runtime.connections.Limit,
		Reach:               runtime.networkReach,
		Refresh:             runtime.refreshPaths,
	})
	return runtime, cleanup, nil
}

func (runtime *peerRuntime) peerPathsAllowed() bool {
	return runtime.allowLAN && runtime.deliveryPolicy().Allows("beacon", false)
}

func (runtime *peerRuntime) internetPathsAllowed() bool {
	return runtime.deliveryPolicy().Allows("internet", false)
}

func (runtime *peerRuntime) peerInternetPathsAllowed() bool {
	return runtime.allowLAN && runtime.internetPathsAllowed()
}

func (runtime *peerRuntime) peerMailboxPathsAllowed() bool {
	return runtime.allowLAN && runtime.deliveryPolicy().Allows("beacon", true)
}

func (runtime *peerRuntime) runLinks(ctx context.Context) error {
	return runNetworkWorkers(ctx, runtime.contacts.Run, runtime.runTransport)
}

func (runtime *peerRuntime) runTransport(ctx context.Context) error {
	if !runtime.peerPathsAllowed() && !runtime.peerInternetPathsAllowed() && !runtime.peerMailboxPathsAllowed() {
		<-ctx.Done()
		return nil
	}
	return runtime.runLighthouseTransport(ctx)
}

func (runtime *peerRuntime) people(context.Context) (dashboard.PeopleSnapshot, error) {
	configuration := runtime.config()
	name := strings.TrimSpace(configuration.People.DisplayName)
	if name == "" {
		name = "This computer"
	}
	people := []dashboard.Person{}
	for _, peer := range runtime.links.Peers() {
		transport := "Beacon"
		if peer.Evidence == "authenticated-lan-stream" {
			transport = "LAN"
		}
		if peer.Family == "internet" {
			transport = "Internet"
		}
		people = append(people, dashboard.Person{
			ID: peer.NostrPublicKey, Name: peer.DisplayName, PeerID: peer.PeerID,
			LastSeen: peer.LastSeen.Unix(), Reachable: true, Transport: transport,
		})
	}
	for _, peer := range runtime.links.LegacyPeers() {
		people = append(people, dashboard.Person{ID: "legacy:" + peer.Address + ":" + peer.ID, Name: peer.Name, LastSeen: peer.LastSeen.Unix(), Transport: "legacy-udp", Legacy: true})
	}
	return dashboard.PeopleSnapshot{
		People: people, Available: true, DiscoveryAvailable: runtime.links.Ready(),
		Identity: dashboard.IdentityInfo{PublicKey: runtime.identity.NostrPublicKey().Hex(), PeerID: runtime.identity.PeerID().String(), Name: name},
	}, nil
}

func (runtime *peerRuntime) messages(ctx context.Context, peer string) ([]dashboard.Message, error) {
	stored, err := runtime.events.Messages(ctx, peer)
	if err != nil {
		return nil, err
	}
	result := make([]dashboard.Message, 0, len(stored))
	for _, message := range stored {
		result = append(result, dashboardMessage(message))
	}
	return result, nil
}

func (runtime *peerRuntime) send(ctx context.Context, recipient, body string) (dashboard.Message, error) {
	return runtime.sendAttachments(ctx, recipient, body, nil)
}

func (runtime *peerRuntime) sendAttachments(ctx context.Context, recipient, body string, attachments []events.Attachment) (dashboard.Message, error) {
	message, err := runtime.events.SendAttachments(ctx, recipient, body, attachments)
	if err == nil {
		runtime.contacts.AllowIncoming(message.To)
	}
	return dashboardMessage(message), err
}

func dashboardMessage(message events.Message) dashboard.Message {
	result := dashboard.Message{
		ID: message.ID, From: message.From, To: message.To, Body: message.Body,
		Attachments: append([]events.Attachment(nil), message.Attachments...),
		CreatedAt:   message.CreatedAt, Status: message.Status, Path: message.Path,
		FirstPath: string(message.FirstPath), ConfirmedAt: message.ConfirmedAt,
		Mailbox: message.Mailbox, MailboxExpiresAt: message.MailboxExpiresAt,
	}
	for _, receipt := range message.Receipts {
		result.Receipts = append(result.Receipts, dashboard.MessageReceipt{Kind: string(receipt.Kind), ID: receipt.ID, ReceivedAt: receipt.ReceivedAt})
	}
	for _, path := range message.Paths {
		value := dashboard.MessagePath{Kind: string(path.Kind), Status: path.Status, Offers: path.Offers, StartedAt: path.StartedAt, FinishedAt: path.FinishedAt,
			Outcomes: map[string]uint64{"delivered": path.Outcomes.Delivered, "accepted": path.Outcomes.Accepted, "failed": path.Outcomes.Failed, "unavailable": path.Outcomes.Unavailable, "interrupted": path.Outcomes.Interrupted}}
		for _, attempt := range path.Recent {
			value.Recent = append(value.Recent, dashboard.MessageAttempt{Offer: attempt.Offer, Status: attempt.Status, StartedAt: attempt.StartedAt, FinishedAt: attempt.FinishedAt})
		}
		result.Paths = append(result.Paths, value)
	}
	return result
}

// runNetworkWorkers owns both network workers; either failure cancels and joins
// its sibling before the containing Links service can be restarted.
func runNetworkWorkers(ctx context.Context, first, second func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, 2)
	run := func(worker func(context.Context) error) {
		defer func() {
			if failure := recover(); failure != nil {
				results <- i18n.Errorf("cli.networkWorkerPanicked", failure)
			}
		}()
		results <- worker(ctx)
	}
	go run(first)
	go run(second)
	firstError := <-results
	cancel()
	secondError := <-results
	if firstError != nil || secondError != nil {
		return errors.Join(firstError, secondError)
	}
	return nil
}
