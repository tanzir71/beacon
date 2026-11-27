package links

import (
	"io"
	"net"
	"syscall"

	"golang.org/x/net/ipv4"
)

// Windows' pinned QUIC adapter uses single-packet reads. x/net's batch syscall
// is unavailable there; retain the same native UDP/deadline/close semantics.
type singleQUICBatchReader struct{ conn *net.UDPConn }

func newQUICBatchReader(conn *net.UDPConn) quicBatchReader { return singleQUICBatchReader{conn} }

func (r singleQUICBatchReader) ReadBatch(messages []ipv4.Message, flags int) (int, error) {
	if len(messages) == 0 {
		return 0, nil
	}
	if flags != 0 {
		return 0, syscall.EINVAL
	}
	message := &messages[0]
	if len(message.Buffers) != 1 {
		return 0, io.ErrShortBuffer
	}
	n, nn, actualFlags, address, err := r.conn.ReadMsgUDP(message.Buffers[0], message.OOB)
	if err != nil {
		return 0, err
	}
	message.N, message.NN, message.Flags, message.Addr = n, nn, actualFlags, address
	return 1, nil
}
