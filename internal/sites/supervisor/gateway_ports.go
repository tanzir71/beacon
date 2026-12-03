package supervisor

import (
	"context"
	"net"
	"strconv"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
)

// AcquireGatewayListener binds before returning and shares the command-site
// reservation table. A gateway can never borrow a reserved command port while
// that command is still starting. Close joins the socket before releasing it.
func AcquireGatewayListener(ctx context.Context) (net.Listener, error) {
	processPortReservations.Lock()
	defer processPortReservations.Unlock()
	owner := &portRegistry{}
	for port := firstAppPort; port <= lastAppPort; port++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if processPortReservations.owners[port] != nil {
			continue
		}
		var config net.ListenConfig
		listener, err := config.Listen(ctx, "tcp4", net.JoinHostPort(net.IPv4(127, 0, 0, 1).String(), strconv.Itoa(port)))
		if err != nil {
			continue
		}
		processPortReservations.owners[port] = owner
		return &gatewayListener{Listener: listener, owner: owner, port: port}, nil
	}
	return nil, i18n.Errorf("service.errorNoAppPortIsAvailableFromThrough", firstAppPort, lastAppPort)
}

type gatewayListener struct {
	net.Listener
	owner *portRegistry
	port  int
	once  sync.Once
	err   error
}

func (l *gatewayListener) Close() error {
	l.once.Do(func() {
		l.err = l.Listener.Close()
		processPortReservations.Lock()
		if processPortReservations.owners[l.port] == l.owner {
			delete(processPortReservations.owners, l.port)
		}
		processPortReservations.Unlock()
	})
	return l.err
}
