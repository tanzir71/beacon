package internet

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// Do not use net.Resolver's IP lookup here: RFC 6724 sorting internally opens
// unaccounted UDP route-probe sockets to answer IPs. Use the existing standard
// DNS message library with every socket passing through the owned guard instead.
func configuredResolvers() ([]netip.AddrPort, error) {
	if runtime.GOOS != "linux" {
		return nil, ErrAdmission
	}
	file, err := os.Open("/etc/resolv.conf")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	wire, err := io.ReadAll(io.LimitReader(file, policy.Internet().DNSConfigBytes+1))
	if err != nil {
		return nil, err
	}
	return parseResolvers(wire)
}

func parseResolvers(wire []byte) ([]netip.AddrPort, error) {
	limits := policy.Internet()
	if int64(len(wire)) > limits.DNSConfigBytes {
		return nil, ErrAdmission
	}
	var servers []netip.AddrPort
	for _, line := range strings.Split(string(wire), "\n") {
		line, _, _ = strings.Cut(line, "#")
		line, _, _ = strings.Cut(line, ";")
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "nameserver" {
			continue
		}
		if len(fields) != 2 {
			return nil, ErrAdmission
		}
		address, err := netip.ParseAddr(fields[1])
		if err != nil {
			return nil, ErrAdmission
		}
		address = address.Unmap()
		if (!address.IsGlobalUnicast() && !address.IsLoopback() && !address.IsLinkLocalUnicast()) || address.Zone() != "" && !address.IsLinkLocalUnicast() {
			return nil, ErrAdmission
		}
		server := netip.AddrPortFrom(address, 53)
		if !slices.Contains(servers, server) && len(servers) < limits.DNSServers {
			servers = append(servers, server)
		}
	}
	if len(servers) == 0 {
		return nil, ErrAdmission
	}
	return servers, nil
}

func (c *Client) lookup(ctx context.Context, hostname string) ([]netip.Addr, error) {
	var servers []netip.AddrPort
	if c.owner.dnsServer != "" {
		server, err := netip.ParseAddrPort(c.owner.dnsServer)
		if err != nil {
			return nil, err
		}
		servers = []netip.AddrPort{server}
	} else {
		var err error
		servers, err = configuredResolvers()
		if err != nil {
			return nil, err
		}
	}
	name, err := dnsmessage.NewName(hostname)
	if err != nil {
		return nil, ErrAdmission
	}
	var addresses []netip.Addr
	for _, kind := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
		question := dnsmessage.Question{Name: name, Type: kind, Class: dnsmessage.ClassINET}
		var last error
		for _, server := range servers {
			if err := c.check(ctx); err != nil {
				return nil, err
			}
			answer, err := c.query(ctx, server, question)
			if err != nil {
				last = err
				continue
			}
			addresses = append(addresses, answer...)
			last = nil
			break
		}
		if last != nil {
			return nil, last
		}
		if len(addresses) > policy.Internet().DNSAnswers {
			return nil, ErrAdmission
		}
	}
	return addresses, nil
}

func (c *Client) query(ctx context.Context, server netip.AddrPort, question dnsmessage.Question) ([]netip.Addr, error) {
	var nonce [2]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	id := binary.BigEndian.Uint16(nonce[:])
	message := dnsmessage.Message{Header: dnsmessage.Header{ID: id, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}
	request, err := message.Pack()
	if err != nil {
		return nil, err
	}
	for _, network := range []string{"udp", "tcp"} {
		wire, err := c.exchangeDNS(ctx, server, question.Name.String(), network, request)
		if err != nil {
			return nil, err
		}
		addresses, truncated, err := parseDNSReply(wire, id, question)
		if err != nil {
			return nil, err
		}
		if truncated {
			if network == "tcp" {
				return nil, ErrAdmission
			}
			continue
		}
		return addresses, nil
	}
	return nil, ErrAdmission
}

func (c *Client) exchangeDNS(ctx context.Context, server netip.AddrPort, hostname, network string, request []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(policy.Internet().DNSSocketMillis)*time.Millisecond)
	defer cancel()
	conn, err := c.open(ctx, network, server.String(), policy.AuxiliaryConnection, func() (context.Context, context.CancelFunc, error) {
		return c.owner.sources.AuthorizeInternetDNSFor(ctx, ctx, c.reservation, hostname, network, server, time.Now())
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	if network == "tcp" {
		prefix := []byte{byte((len(request) >> 8) & 255), byte(len(request) & 255)}
		request = append(prefix, request...)
	}
	if _, err := conn.Write(request); err != nil {
		return nil, err
	}
	if network == "udp" {
		buffer := make([]byte, policy.Internet().DNSUDPPayloadBytes)
		n, err := conn.Read(buffer)
		return buffer[:n], err
	}
	var prefix [2]byte
	if _, err := io.ReadFull(conn, prefix[:]); err != nil {
		return nil, err
	}
	size := int(binary.BigEndian.Uint16(prefix[:]))
	if size == 0 || size > policy.Internet().DNSMessageBytes {
		return nil, ErrAdmission
	}
	buffer := make([]byte, size)
	_, err = io.ReadFull(conn, buffer)
	return buffer, err
}

func parseDNSReply(wire []byte, id uint16, question dnsmessage.Question) ([]netip.Addr, bool, error) {
	if len(wire) > policy.Internet().DNSMessageBytes {
		return nil, false, ErrAdmission
	}
	var parser dnsmessage.Parser
	header, err := parser.Start(wire)
	if err != nil || !header.Response || header.ID != id || header.OpCode != 0 {
		return nil, false, ErrAdmission
	}
	actual, err := parser.Question()
	if err != nil || !strings.EqualFold(actual.Name.String(), question.Name.String()) || actual.Type != question.Type || actual.Class != dnsmessage.ClassINET {
		return nil, false, ErrAdmission
	}
	if _, err := parser.Question(); !errors.Is(err, dnsmessage.ErrSectionDone) {
		return nil, false, ErrAdmission
	}
	if header.Truncated {
		return nil, true, nil
	}
	if header.RCode == dnsmessage.RCodeNameError {
		return nil, false, nil
	}
	if header.RCode != dnsmessage.RCodeSuccess {
		return nil, false, ErrAdmission
	}
	var message dnsmessage.Message
	if err := message.Unpack(wire); err != nil {
		return nil, false, ErrAdmission
	}
	current := strings.ToLower(question.Name.String())
	seen := map[string]bool{current: true}
	for {
		next := ""
		for _, answer := range message.Answers {
			if answer.Header.Class != dnsmessage.ClassINET || !strings.EqualFold(answer.Header.Name.String(), current) {
				continue
			}
			if alias, ok := answer.Body.(*dnsmessage.CNAMEResource); ok {
				target := strings.ToLower(alias.CNAME.String())
				if next != "" && next != target {
					return nil, false, ErrAdmission
				}
				next = target
			}
		}
		if next == "" {
			break
		}
		if seen[next] || len(seen) >= policy.Internet().DNSAnswers {
			return nil, false, ErrAdmission
		}
		seen[next], current = true, next
	}
	var addresses []netip.Addr
	for _, answer := range message.Answers {
		if answer.Header.Class != dnsmessage.ClassINET || !strings.EqualFold(answer.Header.Name.String(), current) {
			continue
		}
		switch value := answer.Body.(type) {
		case *dnsmessage.AResource:
			if question.Type == dnsmessage.TypeA {
				addresses = append(addresses, netip.AddrFrom4(value.A))
			}
		case *dnsmessage.AAAAResource:
			if question.Type == dnsmessage.TypeAAAA {
				addresses = append(addresses, netip.AddrFrom16(value.AAAA))
			}
		}
		if len(addresses) > policy.Internet().DNSAnswers {
			return nil, false, ErrAdmission
		}
	}
	return addresses, false, nil
}
