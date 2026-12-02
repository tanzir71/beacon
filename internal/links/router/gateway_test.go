package router

import (
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestSessionNATPMPWireSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	permission := NewSession()
	t.Cleanup(permission.Close)
	budget := policy.NewConnectionBudget()
	if _, err := Discover(ctx, permission.Capture(), nil, budget); !errors.Is(err, ErrConsent) {
		t.Fatal("discovery ignored default-off permission", err)
	}
	if err := permission.Enable(ctx, false); !errors.Is(err, ErrConsent) || permission.Capture().Enabled() {
		t.Fatal("unspecific action enabled mapping", err)
	}
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5351})
	if err != nil {
		t.Skip("controlled loopback NAT-PMP port is already owned", err)
	}
	var calls atomic.Int32
	var active atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		var data [32]byte
		mappings := make(map[string]bool)
		for {
			n, source, err := socket.ReadFromUDP(data[:])
			if err != nil {
				return
			}
			calls.Add(1)
			if n == 2 && data[1] == 0 {
				reply := []byte{0, 128, 0, 0, 0, 0, 0, 1, 203, 0, 113, 8}
				_, _ = socket.WriteToUDP(reply, source)
			} else if n == 12 && (data[1] == 1 || data[1] == 2) {
				port := binary.BigEndian.Uint16(data[4:6])
				key := fmt.Sprintf("%d/%d", data[1], port)
				seconds := binary.BigEndian.Uint32(data[8:12])
				if seconds == 0 {
					delete(mappings, key)
				} else {
					mappings[key] = true
				}
				active.Store(int32(len(mappings)))
				var reply [16]byte
				reply[1] = data[1] + 128
				binary.BigEndian.PutUint16(reply[8:10], port)
				binary.BigEndian.PutUint16(reply[10:12], port+10000)
				binary.BigEndian.PutUint32(reply[12:], seconds)
				_, _ = socket.WriteToUDP(reply[:], source)
			}
		}
	}()
	t.Cleanup(func() { _ = socket.Close(); <-done })
	plan := gatewayPlan{local: netip.MustParseAddr("127.0.0.1"), gateway: netip.MustParseAddr("127.0.0.1"), ports: map[gatewayPort]bool{{"tcp", 4001}: true, {"udp", 4002}: true}}
	if err := permission.Enable(ctx, true); err != nil {
		t.Fatal(err)
	}
	gateway := &pmpGateway{plan: plan, grant: permission.Capture(), budget: budget, owner: &leaseOwner{}}
	var leases []Lease
	for _, protocol := range []string{"tcp", "udp"} {
		port := uint16(4001)
		if protocol == "udp" {
			port = 4002
		}
		lease, err := gateway.Add(ctx, protocol, port, Lease{})
		if err != nil || !lease.Confirmed || lease.External.Port() != port+10000 || !lease.Expires.After(time.Now()) {
			t.Fatal("maintained NAT-PMP did not confirm finite mapping", lease, err)
		}
		renewed, err := gateway.Add(ctx, protocol, port, lease)
		if err != nil || !renewed.Confirmed {
			t.Fatal("owned renewal failed", renewed, err)
		}
		leases = append(leases, renewed)
	}
	if active.Load() != 2 {
		t.Fatal("TCP and UDP ownership was conflated", active.Load())
	}
	before := calls.Load()
	if _, err := gateway.Add(ctx, "tcp", 8080, Lease{}); err == nil || calls.Load() != before {
		t.Fatal("unowned listener port caused I/O", err)
	}
	if err := permission.Disable(ctx); err != nil {
		t.Fatal(err)
	}
	if err := permission.Enable(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := gateway.Add(ctx, "tcp", 4001, leases[0]); !errors.Is(err, ErrConsent) || calls.Load() != before {
		t.Fatal("old gateway borrowed a later permission epoch", err)
	}
	foreign := &pmpGateway{plan: plan, grant: permission.Capture(), budget: budget, owner: &leaseOwner{}}
	if err := foreign.Remove(ctx, leases[0]); !errors.Is(err, ErrResponse) || calls.Load() != before {
		t.Fatal("foreign gateway accepted old ownership", err)
	}
	for _, lease := range leases {
		if err := gateway.Remove(ctx, lease); err != nil {
			t.Fatal("zero-lifetime cleanup after withdrawal failed", err)
		}
	}
	_ = gateway.Close()
	if active.Load() != 0 || budget.Snapshot().Total != 0 {
		t.Fatal("native mappings or sockets survived cleanup", active.Load(), budget.Snapshot())
	}
}

type upnpFixtureEntry struct {
	port                uint16
	client, description string
	seconds             uint32
}

func TestSessionUPnPWireSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	permission := NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(ctx, true); err != nil {
		t.Fatal(err)
	}
	budget := policy.NewConnectionBudget()
	var mu sync.Mutex
	entries := make(map[string]upnpFixtureEntry)
	var requests, deletions atomic.Int32
	const namespace = "urn:schemas-upnp-org:service:WANIPConnection:1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion><device><deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType><serviceList><service><serviceType>`+namespace+`</serviceType><serviceId>urn:upnp-org:serviceId:WANIPConn1</serviceId><controlURL>/control</controlURL><SCPDURL>/unused.xml</SCPDURL><eventSubURL>/unused</eventSubURL></service></serviceList></device></root>`)
			return
		}
		var request struct {
			Body struct {
				Action struct {
					External    uint16 `xml:"NewExternalPort"`
					Internal    uint16 `xml:"NewInternalPort"`
					Protocol    string `xml:"NewProtocol"`
					Client      string `xml:"NewInternalClient"`
					Description string `xml:"NewPortMappingDescription"`
					Seconds     uint32 `xml:"NewLeaseDuration"`
				} `xml:",any"`
			} `xml:"Body"`
		}
		if err := xml.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "bad fixture request", 400)
			return
		}
		action := strings.Trim(strings.Split(r.Header.Get("SOAPAction"), "#")[1], `"`)
		key := fmt.Sprintf("%s/%d", request.Body.Action.Protocol, request.Body.Action.External)
		mu.Lock()
		defer mu.Unlock()
		var fields string
		switch action {
		case "GetExternalIPAddress":
			fields = `<NewExternalIPAddress>203.0.113.9</NewExternalIPAddress>`
		case "GetSpecificPortMappingEntry":
			entry, ok := entries[key]
			if !ok {
				w.WriteHeader(500)
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>714</errorCode><errorDescription>NoSuchEntryInArray</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
				return
			}
			fields = fmt.Sprintf(`<NewInternalPort>%d</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled><NewPortMappingDescription>%s</NewPortMappingDescription><NewLeaseDuration>%d</NewLeaseDuration>`, entry.port, entry.client, entry.description, entry.seconds)
		case "AddPortMapping":
			if request.Body.Action.Seconds == 0 || request.Body.Action.Seconds > 60 {
				t.Error("requested a permanent or oversized lease")
			}
			entries[key] = upnpFixtureEntry{port: request.Body.Action.Internal, client: request.Body.Action.Client, description: request.Body.Action.Description, seconds: 30}
		case "DeletePortMapping":
			delete(entries, key)
			deletions.Add(1)
		default:
			http.Error(w, "unexpected fixture action", 400)
			return
		}
		fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:%sResponse xmlns:u="%s">%s</u:%sResponse></s:Body></s:Envelope>`, action, namespace, fields, action)
	}))
	t.Cleanup(server.Close)
	location, _ := url.Parse(server.URL + "/root.xml")
	plan := gatewayPlan{local: netip.MustParseAddr("127.0.0.1"), gateway: netip.MustParseAddr("127.0.0.1"), ports: map[gatewayPort]bool{{"tcp", 4001}: true, {"udp", 4002}: true}}
	device, err := openUPnP(ctx, permission.Capture(), plan, location, budget)
	if err != nil {
		t.Fatal("bounded maintained UPnP client did not open fixture", err)
	}
	t.Cleanup(func() { _ = device.Close() })
	lease, err := device.Add(ctx, "tcp", 4001, Lease{})
	if err != nil || !lease.Confirmed || time.Until(lease.Expires) > 31*time.Second {
		t.Fatal("owned finite UPnP mapping was not verified", lease, err)
	}
	lease, err = device.Add(ctx, "tcp", 4001, lease)
	if err != nil || !lease.Confirmed {
		t.Fatal("UPnP renewal lost ownership", lease, err)
	}
	before := requests.Load()
	if err := permission.Disable(ctx); err != nil {
		t.Fatal(err)
	}
	if err := permission.Enable(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := device.Add(ctx, "tcp", 4001, lease); !errors.Is(err, ErrConsent) || requests.Load() != before {
		t.Fatal("old UPnP client borrowed new consent", err)
	}
	mu.Lock()
	entry := entries["TCP/4001"]
	entry.description = "Someone else"
	entries["TCP/4001"] = entry
	mu.Unlock()
	if err := device.Remove(ctx, lease); !errors.Is(err, ErrResponse) || deletions.Load() != 0 {
		t.Fatal("cleanup deleted another owner's mapping", err)
	}
	mu.Lock()
	entry.description = device.(*upnpGateway).description
	entries["TCP/4001"] = entry
	mu.Unlock()
	if err := device.Remove(ctx, lease); err != nil || deletions.Load() != 1 {
		t.Fatal("owned cleanup after withdrawal failed", err)
	}
	_ = device.Close()
	if budget.Snapshot().Total != 0 {
		t.Fatal("gateway sockets remained owned after close", budget.Snapshot())
	}
	poisoned, _ := url.Parse("http://198.51.100.9/root.xml")
	if _, err := openUPnP(ctx, permission.Capture(), plan, poisoned, budget); !errors.Is(err, ErrResponse) {
		t.Fatal("foreign discovery URL was accepted", err)
	}
}
