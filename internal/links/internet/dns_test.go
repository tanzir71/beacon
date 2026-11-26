package internet

import (
	"context"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// Both fixture servers are bound to one loopback port. Truncation exercises the
// owned resolver's TCP fallback through the same guarded socket boundary.
func localDNS(t *testing.T, truncated bool, observe func(dnsmessage.Question)) (string, *atomic.Int32) {
	t.Helper()
	listener := &net.ListenConfig{}
	tcp, err := listener.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := listener.ListenPacket(t.Context(), "udp", tcp.Addr().String())
	if err != nil {
		_ = tcp.Close()
		t.Fatal(err)
	}
	tcpQueries := &atomic.Int32{}
	answer := func(wire []byte, stream bool) []byte {
		var query dnsmessage.Message
		if err := query.Unpack(wire); err != nil || len(query.Questions) != 1 {
			t.Error("invalid DNS query", err)
			return nil
		}
		question := query.Questions[0]
		observe(question)
		reply := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true, Authoritative: true, RecursionAvailable: true}, Questions: query.Questions}
		if truncated && !stream {
			reply.Truncated = true
		} else if question.Type == dnsmessage.TypeA {
			reply.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 1}, Body: &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}}}
		}
		result, err := reply.Pack()
		if err != nil {
			t.Error(err)
		}
		return result
	}
	done := make(chan struct{}, 2)
	go func() {
		defer func() { done <- struct{}{} }()
		buffer := make([]byte, 4096)
		for {
			n, remote, err := udp.ReadFrom(buffer)
			if err != nil {
				return
			}
			_, _ = udp.WriteTo(answer(buffer[:n], false), remote)
		}
	}()
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			conn, err := tcp.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			var prefix [2]byte
			if _, err := io.ReadFull(conn, prefix[:]); err == nil {
				size := int(binary.BigEndian.Uint16(prefix[:]))
				if size > 0 && size <= 4096 {
					wire := make([]byte, size)
					if _, err := io.ReadFull(conn, wire); err == nil {
						tcpQueries.Add(1)
						reply := answer(wire, true)
						if len(reply) > 0 && len(reply) <= 4096 {
							prefix[0], prefix[1] = byte((len(reply)>>8)&255), byte(len(reply)&255)
							_, _ = conn.Write(append(prefix[:], reply...))
						}
					}
				}
			}
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() { _ = udp.Close(); _ = tcp.Close(); <-done; <-done })
	return udp.LocalAddr().String(), tcpQueries
}

func TestGuardedDNSUsesAbsoluteApprovedNameAndTCPFallback(t *testing.T) {
	server, hits := socketFixture(t)
	_, port, err := net.SplitHostPort(strings.TrimPrefix(server.URL, "https://"))
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Certificate().VerifyHostname("example.com"); err != nil {
		t.Fatal("fixture certificate", err)
	}
	book, route := approvedRoute(t, "wss://example.com:"+port+"/inbox/")
	connections := policy.NewConnectionBudget()
	queries := &atomic.Int32{}
	resolver, tcpQueries := localDNS(t, true, func(question dnsmessage.Question) {
		queries.Add(1)
		if question.Name.String() != "example.com." {
			t.Error("resolver expanded authority", question.Name)
		}
		if counts := connections.Snapshot(); counts.Total < 1 || counts.Internet != 0 {
			t.Error("DNS socket bypassed shared capacity", counts)
		}
	})
	transport := New(book, connections, policy.NewTrafficBudget(), func() bool { return true })
	transport.allowLocal, transport.dnsServer = true, resolver
	transport.roots = x509.NewCertPool()
	transport.roots.AddCert(server.Certificate())
	client, err := transport.Client(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	conn, err := dialSocket(ctx, route.URL, client.HTTP())
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.CloseNow()
	_ = client.Close()
	if hits.Load() != 1 || queries.Load() < 2 || tcpQueries.Load() == 0 {
		t.Fatal("did not exercise real DNS/TCP/TLS", hits.Load(), queries.Load(), tcpQueries.Load())
	}
	if counts := connections.Snapshot(); counts.Total != 0 {
		t.Fatal("resolver or endpoint leaked", counts)
	}
	// The same origin's durable reservation prevents immediate second resolution.
	second, err := transport.Client(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	before := queries.Load()
	if conn, err := dialSocket(ctx, route.URL, second.HTTP()); err == nil {
		_ = conn.CloseNow()
		t.Fatal("retry bypassed due time")
	}
	if queries.Load() != before {
		t.Fatal("retry was checked after DNS")
	}
}

func TestPolicyAndSourceChangesDuringDNSPreventEndpointIO(t *testing.T) {
	for _, mode := range []string{"policy", "source", "private", "close"} {
		t.Run(mode, func(t *testing.T) {
			server, _ := socketFixture(t)
			_, port, _ := net.SplitHostPort(strings.TrimPrefix(server.URL, "https://"))
			book, route := approvedRoute(t, "wss://example.com:"+port+"/inbox/")
			connections := policy.NewConnectionBudget()
			allowed := &atomic.Bool{}
			allowed.Store(true)
			queried, releaseDNS := make(chan struct{}, 1), make(chan struct{})
			resolver, _ := localDNS(t, false, func(dnsmessage.Question) {
				select {
				case queried <- struct{}{}:
				default:
				}
				<-releaseDNS
			})
			transport := New(book, connections, policy.NewTrafficBudget(), allowed.Load)
			transport.allowLocal, transport.dnsServer = mode != "private", resolver
			transport.roots = x509.NewCertPool()
			transport.roots.AddCert(server.Certificate())
			client, err := transport.Client(t.Context(), route)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			endpointSockets := &atomic.Int32{}
			server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateNew {
					endpointSockets.Add(1)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				conn, err := dialSocket(ctx, route.URL, client.HTTP())
				if err == nil {
					_ = conn.CloseNow()
				}
				done <- err
			}()
			select {
			case <-queried:
			case <-ctx.Done():
				close(releaseDNS)
				t.Fatal("no DNS request")
			}
			switch mode {
			case "policy":
				allowed.Store(false)
			case "source":
				if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, time.Now()); err != nil {
					close(releaseDNS)
					t.Fatal(err)
				}
			case "close":
				if err := client.Close(); err != nil {
					close(releaseDNS)
					t.Fatal(err)
				}
			}
			close(releaseDNS)
			if err := <-done; err == nil {
				t.Fatal("forbidden endpoint connected")
			}
			_ = client.Close()
			if endpointSockets.Load() != 0 || connections.Snapshot().Total != 0 {
				t.Fatal("DNS result escaped current admission", endpointSockets.Load(), connections.Snapshot())
			}
		})
	}
}
