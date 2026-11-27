package links

import (
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/ipv4"
)

type batchReaderFunc func([]ipv4.Message, int) (int, error)

func (f batchReaderFunc) ReadBatch(messages []ipv4.Message, flags int) (int, error) {
	return f(messages, flags)
}

func TestQUICBatchAdmissionPreservesCallerPacketAndOOBBuffers(t *testing.T) {
	messages := make([]ipv4.Message, 3)
	var original [3]*byte
	for index := range messages {
		messages[index].Buffers = [][]byte{make([]byte, 16)}
		messages[index].OOB = make([]byte, 8)
		original[index] = &messages[index].Buffers[0][0]
	}
	g := &lanGater{}
	c := &admittedQUICPackets{gater: g, batch: batchReaderFunc(func(items []ipv4.Message, _ int) (int, error) {
		for index, data := range []string{"refused", "first", "second"} {
			copy(items[index].Buffers[0], data)
			items[index].N, items[index].NN, items[index].Flags = len(data), 1, index
			items[index].OOB[0] = byte(index + 10)
			items[index].Addr = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1000 + index}
		}
		items[0].Addr = &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1000}
		return 3, nil
	})}
	n, err := c.ReadBatch(messages, 0)
	if err != nil || n != 2 || g.packets.refusedRead.Load() != 1 {
		t.Fatal("batch admission did not drop exactly the foreign datagram", n, err)
	}
	for index, expected := range []string{"first", "second"} {
		message := messages[index]
		if string(message.Buffers[0][:message.N]) != expected || &message.Buffers[0][0] != original[index] || message.NN != 1 || message.OOB[0] != byte(index+11) || message.Flags != index+1 || message.Addr.(*net.UDPAddr).Port != index+1001 {
			t.Fatal("compaction changed a pool-owned buffer or lost packet metadata", index, message)
		}
	}
}

func TestQUICBatchAdmissionWaitsPastAnEntireRejectedBatch(t *testing.T) {
	g := &lanGater{}
	calls := 0
	c := &admittedQUICPackets{gater: g, batch: batchReaderFunc(func(items []ipv4.Message, _ int) (int, error) {
		calls++
		items[0].Addr = &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1000}
		if calls == 2 {
			items[0].Addr = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1000}
		}
		items[0].N = copy(items[0].Buffers[0], "next")
		return 1, nil
	})}
	messages := []ipv4.Message{{Buffers: [][]byte{make([]byte, 8)}}}
	if n, err := c.ReadBatch(messages, 0); err != nil || n != 1 || calls != 2 || g.packets.refusedRead.Load() != 1 {
		t.Fatal("an entirely rejected batch returned an empty success", n, calls, err)
	}
}

func TestQUICBatchAdmissionRefusesAnUnsafePoolCompaction(t *testing.T) {
	c := &admittedQUICPackets{gater: &lanGater{}, batch: batchReaderFunc(func(items []ipv4.Message, _ int) (int, error) {
		items[0].Addr = &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1000}
		items[1].Addr = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1000}
		items[1].N = copy(items[1].Buffers[0], "too large")
		return 2, nil
	})}
	messages := []ipv4.Message{{Buffers: [][]byte{make([]byte, 1)}}, {Buffers: [][]byte{make([]byte, 16)}}}
	if n, err := c.ReadBatch(messages, 0); n != 0 || !errors.Is(err, io.ErrShortBuffer) {
		t.Fatal("batch metadata could overrun the caller's original buffer", n, err)
	}
}

func TestQUICBatchAdmissionRejectsImpossibleNativeCounts(t *testing.T) {
	for _, count := range []int{2, -1} {
		calls := 0
		c := &admittedQUICPackets{gater: &lanGater{}, batch: batchReaderFunc(func(_ []ipv4.Message, _ int) (int, error) {
			calls++
			if calls > 1 {
				return 0, io.EOF
			}
			return count, nil
		})}
		if n, err := c.ReadBatch([]ipv4.Message{{Buffers: [][]byte{make([]byte, 8)}}}, 0); n != 0 || !errors.Is(err, io.ErrShortBuffer) || calls != 1 {
			t.Fatal("an impossible native batch count reached caller buffers", count, n, err)
		}
	}
}

func TestQUICBatchAdmissionPreservesNativeErrorWithNegativeCount(t *testing.T) {
	for _, failure := range []error{net.ErrClosed, os.ErrDeadlineExceeded} {
		c := &admittedQUICPackets{gater: &lanGater{}, batch: batchReaderFunc(func(_ []ipv4.Message, _ int) (int, error) { return -1, failure })}
		if n, err := c.ReadBatch([]ipv4.Message{{Buffers: [][]byte{make([]byte, 8)}}}, 0); n != 0 || !errors.Is(err, failure) {
			t.Fatal("native timeout/close error was replaced by a count diagnostic", n, err)
		}
	}
}

func TestQUICPacketWritesKeepAllowedSocketsUsableAfterRefusal(t *testing.T) {
	g := &lanGater{}
	conn, err := g.listenQUICUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	guard := conn.(*admittedQUICPackets)
	for _, address := range []*net.UDPAddr{nil, {IP: net.IPv4(127, 0, 0, 1), Port: 0}, {IP: net.IPv4(192, 0, 2, 1), Port: 1234}} {
		if n, err := guard.WriteTo([]byte("refused"), address); n != 0 || !errors.Is(err, errLANOnly) {
			t.Fatal("WriteTo bypassed admission", n, err)
		}
		if n, nn, err := guard.WriteMsgUDP([]byte("refused"), nil, address); n != 0 || nn != 0 || !errors.Is(err, errLANOnly) {
			t.Fatal("WriteMsgUDP bypassed admission", n, nn, err)
		}
	}
	if g.packets.refusedWrite.Load() != 6 {
		t.Fatal("unfunded writes reached native I/O")
	}
	peer, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peer.Close() }()
	for _, oob := range []bool{false, true} {
		if oob {
			if _, _, err := guard.WriteMsgUDP([]byte("allowed"), nil, peer.LocalAddr().(*net.UDPAddr)); err != nil {
				t.Fatal(err)
			}
		} else if _, err := guard.WriteTo([]byte("allowed"), peer.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		buffer := make([]byte, 32)
		if n, _, err := peer.ReadFromUDP(buffer); err != nil || string(buffer[:n]) != "allowed" {
			t.Fatal("refusal poisoned an allowed shared socket", n, err)
		}
	}
}

func TestQUICPacketReadsRetainDeadlinesAndJoinCloseAfterRefusedTraffic(t *testing.T) {
	ip := localOffLinkIPv4(t)
	for _, method := range []string{"read", "oob", "batch"} {
		t.Run(method, func(t *testing.T) {
			g := &lanGater{}
			conn, err := g.listenQUICUDP("udp4", &net.UDPAddr{IP: ip})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			peer, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = peer.Close() }()
			guard := conn.(*admittedQUICPackets)
			read := func() error {
				buffer := make([]byte, 128)
				switch method {
				case "oob":
					_, _, _, _, err := guard.ReadMsgUDP(buffer, make([]byte, 128))
					return err
				case "batch":
					_, err := guard.ReadBatch([]ipv4.Message{{Buffers: [][]byte{buffer}, OOB: make([]byte, 128)}}, 0)
					return err
				default:
					_, _, err := guard.ReadFrom(buffer)
					return err
				}
			}
			for range 8 {
				if _, err := peer.WriteToUDP([]byte("refused"), conn.LocalAddr().(*net.UDPAddr)); err != nil {
					t.Fatal(err)
				}
			}
			if err := conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			var timeout net.Error
			if err := read(); !errors.As(err, &timeout) || !timeout.Timeout() || time.Since(started) > time.Second || g.packets.refusedRead.Load() == 0 {
				t.Fatal("refused traffic reset a deadline or escaped admission", err)
			}
			if err := conn.SetReadDeadline(time.Time{}); err != nil {
				t.Fatal(err)
			}
			var joined sync.WaitGroup
			joined.Add(1)
			finished := make(chan error, 1)
			go func() { defer joined.Done(); finished <- read() }()
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-finished:
				if !errors.Is(err, net.ErrClosed) {
					t.Fatal("close did not end the native packet read", err)
				}
			case <-time.After(time.Second):
				t.Fatal("close did not join a native packet read")
			}
			joined.Wait()
		})
	}
}
