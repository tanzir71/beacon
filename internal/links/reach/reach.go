// Package reach infers reach from fresh, authenticated owner observations.
// It opens no sockets and does not turn addresses or settings into evidence.
package reach

import (
	"sort"
	"strings"
	"time"
)

// FreshFor bounds the age of a confirmed answer or failed attempt.
const FreshFor = time.Minute
const clockSkew = 5 * time.Second

// State is an evidence classification, not a configured delivery preference.
type State string

// Reach states use stable wire values; presentation supplies localized labels.
const (
	Unknown  State = "unknown"
	Internet State = "internet"
	Country  State = "country"
	ISP      State = "isp"
	LAN      State = "lan"
	OffGrid  State = "off_grid"
	Filtered State = "filtered"
)

// Source identifies the authenticated owner of an observation.
type Source string

// Observation sources must be authorized before submitting reducer input.
const (
	Contact       Source = "contact"
	Lighthouse    Source = "lighthouse"
	InternetRelay Source = "internet_relay"
)

// Scope is trusted topology metadata, never a guess based on an IP address.
type Scope string

// Known scopes are relative to the observing node.
const (
	ScopeLAN   Scope = "lan"
	OwnNetwork Scope = "own_network"
	Domestic   Scope = "domestic"
	Abroad     Scope = "abroad"
)

// Transport identifies the observed attempt needed to assess filtering.
type Transport string

// Observation transports include the current authenticated LAN stream.
const (
	LANStream Transport = "lan_stream"
	TCP443    Transport = "tcp_443"
	TCP       Transport = "tcp"
	QUIC      Transport = "quic"
	Circuit   Transport = "circuit"
)

// Coverage identifies active observation owners, not connectivity or policy.
type Coverage struct {
	LAN         bool `json:"lan"`
	Contacts    bool `json:"contacts"`
	Lighthouses bool `json:"lighthouses"`
	Internet    bool `json:"internet"`
}

// Observation must come from an authenticated response or a completed attempt
// to an authorized target. Geography/bucket scope comes from trusted records,
// never IP guesses, unsigned discovery, user names or network advertisements.
// The latest target/transport outcome replaces an earlier answer immediately.
type Observation struct {
	Target    string
	Source    Source
	Scope     Scope
	Transport Transport
	Answered  bool
	At        time.Time
}

// Evidence is one latest, fresh target/transport outcome in a snapshot.
type Evidence struct {
	Target    string    `json:"target"`
	Source    Source    `json:"source"`
	Scope     Scope     `json:"scope"`
	Transport Transport `json:"transport"`
	Answered  bool      `json:"answered"`
	At        int64     `json:"at"`
}

// Snapshot records classification, observation coverage and its validity window.
type Snapshot struct {
	State      State      `json:"state"`
	Coverage   Coverage   `json:"coverage"`
	ObservedAt int64      `json:"observed_at"`
	ValidUntil int64      `json:"valid_until"`
	Evidence   []Evidence `json:"evidence"`
}

func (coverage Coverage) accepts(observation Observation) bool {
	switch observation.Source {
	case Contact:
		if observation.Scope == ScopeLAN {
			return coverage.LAN
		}
		return coverage.Contacts
	case Lighthouse:
		return coverage.Lighthouses
	case InternetRelay:
		return coverage.Internet
	default:
		return false
	}
}

// Infer reports the widest supported state. Unknown metadata cannot justify a
// confined reach label. Filtering requires both failed QUIC and non-443 TCP
// attempts for each answering domestic lighthouse, not just missing evidence.
func Infer(now time.Time, coverage Coverage, observations []Observation) Snapshot {
	result := Snapshot{State: Unknown, Coverage: coverage, ObservedAt: now.Unix(), ValidUntil: now.Add(FreshFor).Unix(), Evidence: []Evidence{}}
	if now.IsZero() || !coverage.LAN && !coverage.Contacts && !coverage.Lighthouses && !coverage.Internet {
		return result
	}
	type key struct {
		source    Source
		target    string
		transport Transport
	}
	latest := make(map[key]Observation)
	for _, observation := range observations {
		if !coverage.accepts(observation) || strings.TrimSpace(observation.Target) == "" || len(observation.Target) > 512 || observation.At.IsZero() || now.Sub(observation.At) >= FreshFor || observation.At.After(now.Add(clockSkew)) {
			continue
		}
		if observation.Transport != LANStream && observation.Transport != TCP443 && observation.Transport != TCP && observation.Transport != QUIC && observation.Transport != Circuit {
			continue
		}
		id := key{observation.Source, observation.Target, observation.Transport}
		previous, exists := latest[id]
		if exists && observation.At.Before(previous.At) {
			continue
		}
		if exists && observation.At.Equal(previous.At) {
			observation.Answered = observation.Answered && previous.Answered
			if observation.Scope != previous.Scope {
				observation.Scope = ""
			}
		}
		latest[id] = observation
	}
	var internet, country, ownNetwork, lan, unclassified bool
	domestic443 := make(map[string]bool)
	failedTCP, failedQUIC := make(map[string]bool), make(map[string]bool)
	otherDomesticAnswer := false
	for _, observation := range latest {
		result.Evidence = append(result.Evidence, Evidence{observation.Target, observation.Source, observation.Scope, observation.Transport, observation.Answered, observation.At.Unix()})
		if until := observation.At.Add(FreshFor).Unix(); until < result.ValidUntil {
			result.ValidUntil = until
		}
		if observation.Source == Lighthouse && observation.Scope == Domestic {
			if !observation.Answered {
				if observation.Transport == TCP {
					failedTCP[observation.Target] = true
				}
				if observation.Transport == QUIC {
					failedQUIC[observation.Target] = true
				}
			} else if observation.Transport == TCP443 {
				domestic443[observation.Target] = true
			} else {
				otherDomesticAnswer = true
			}
		}
		if !observation.Answered {
			continue
		}
		switch {
		case observation.Source == InternetRelay, observation.Source == Lighthouse && observation.Scope == Abroad:
			internet = true
		case observation.Source == Lighthouse && observation.Scope == Domestic:
			country = true
		case (observation.Source == Contact || observation.Source == Lighthouse) && observation.Scope == OwnNetwork:
			ownNetwork = true
		case observation.Source == Contact && observation.Scope == ScopeLAN:
			lan = true
		default:
			unclassified = true
		}
	}
	sort.Slice(result.Evidence, func(i, j int) bool {
		a, b := result.Evidence[i], result.Evidence[j]
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.Target != b.Target {
			return a.Target < b.Target
		}
		return a.Transport < b.Transport
	})
	switch {
	case internet:
		result.State = Internet
	case unclassified:
		result.State = Unknown
	case country:
		result.State = Country
		filtered := len(domestic443) > 0 && !otherDomesticAnswer
		for target := range domestic443 {
			filtered = filtered && failedTCP[target] && failedQUIC[target]
		}
		if filtered {
			result.State = Filtered
		}
	case ownNetwork:
		result.State = ISP
	case lan:
		result.State = LAN
	default:
		result.State = OffGrid
	}
	return result
}
