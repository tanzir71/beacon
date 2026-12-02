package links

import (
	"context"
	"testing"
	"time"
)

type ingressProbeSource struct {
	RecordSource
	calls int
}

func (*ingressProbeSource) IncomingAllowed(string) bool { return true }
func (s *ingressProbeSource) AuthorizePeerRecordFor(context.Context, context.Context, []byte, time.Time) (context.Context, context.CancelFunc, error) {
	s.calls++
	return nil, nil, ErrRejected
}

func TestLANOnlyRoutingDoesNotAcquireWANSourceLeases(t *testing.T) {
	remote := loopbackService(t, "tcp", nil)
	source := &ingressProbeSource{}
	s := NewService(Options{Identity: testIdentity(t), Records: source})
	r := &serviceScope{ctx: t.Context(), localID: s.opts.Identity.PeerID(), gater: &lanGater{}}
	wire := routeRecord(t, remote, []string{"/ip4/192.0.2.1/tcp/443/p2p/" + remote.opts.Identity.PeerID().String()}, time.Now())
	if err := s.refreshIngress(t.Context(), r, [][]byte{wire}, time.Now()); err != nil || source.calls != 0 {
		t.Fatal("LAN-only routing performed WAN source work", source.calls, err)
	}
}
