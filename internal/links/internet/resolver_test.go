package internet

import (
	"net/netip"
	"testing"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestResolverConfigurationHasNoImplicitDestinationOrSearchSuffix(t *testing.T) {
	servers, err := parseResolvers([]byte("search local.invalid\noptions rotate\nnameserver 192.0.2.53\nnameserver 2001:db8::53 # local comment\nnameserver 192.0.2.53\n"))
	if err != nil || len(servers) != 2 || servers[0] != netip.MustParseAddrPort("192.0.2.53:53") || servers[1] != netip.MustParseAddrPort("[2001:db8::53]:53") {
		t.Fatal("configured numeric servers not retained", servers, err)
	}
	for _, wire := range []string{"", "search example.com", "nameserver dns.example", "nameserver 0.0.0.0", "nameserver 224.0.0.1"} {
		if _, err := parseResolvers([]byte(wire)); err == nil {
			t.Fatal("invalid configuration gained a DNS target", wire)
		}
	}
}

func FuzzInternetDNSReply(f *testing.F) {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("approved.example."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	message := dnsmessage.Message{Header: dnsmessage.Header{ID: 7, Response: true}, Questions: []dnsmessage.Question{question}}
	wire, err := message.Pack()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(wire)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, wire []byte) {
		addresses, _, err := parseDNSReply(wire, 7, question)
		if err == nil && len(addresses) > policy.Internet().DNSAnswers {
			t.Fatal("unbounded DNS answer")
		}
	})
}

func FuzzInternetResolverConfiguration(f *testing.F) {
	f.Add([]byte("nameserver 192.0.2.53\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, wire []byte) {
		servers, err := parseResolvers(wire)
		if err == nil {
			if len(servers) == 0 || len(servers) > policy.Internet().DNSServers {
				t.Fatal("unbounded resolver list")
			}
			for _, server := range servers {
				if !server.IsValid() || server.Port() != 53 {
					t.Fatal("invalid configured server")
				}
			}
		}
	})
}

func TestDNSAnswersBindExactQueryAndBoundAliasChain(t *testing.T) {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("approved.example."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	alias := dnsmessage.MustNewName("alias.example.")
	message := dnsmessage.Message{Header: dnsmessage.Header{ID: 7, Response: true}, Questions: []dnsmessage.Question{question}, Answers: []dnsmessage.Resource{
		{Header: dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET}, Body: &dnsmessage.CNAMEResource{CNAME: alias}},
		{Header: dnsmessage.ResourceHeader{Name: alias, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}, Body: &dnsmessage.AResource{A: [4]byte{203, 0, 113, 7}}},
		{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("unrelated.example."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}, Body: &dnsmessage.AResource{A: [4]byte{203, 0, 113, 8}}},
	}}
	wire, err := message.Pack()
	if err != nil {
		t.Fatal(err)
	}
	addresses, truncated, err := parseDNSReply(wire, 7, question)
	if err != nil || truncated || len(addresses) != 1 || addresses[0] != netip.MustParseAddr("203.0.113.7") {
		t.Fatal("alias resolution widened the answer", addresses, truncated, err)
	}
	if _, _, err := parseDNSReply(wire, 8, question); err == nil {
		t.Fatal("reply ID not bound")
	}
	other := question
	other.Name = dnsmessage.MustNewName("other.example.")
	if _, _, err := parseDNSReply(wire, 7, other); err == nil {
		t.Fatal("reply name not bound")
	}
	message.Answers = append(message.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: alias, Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET}, Body: &dnsmessage.CNAMEResource{CNAME: question.Name}})
	wire, err = message.Pack()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := parseDNSReply(wire, 7, question); err == nil {
		t.Fatal("alias loop accepted")
	}
}
