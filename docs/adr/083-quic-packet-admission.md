# ADR-083: QUIC Packet Admission Before Stateless Replies

Date: 2026-11-27. Status: scoped native and isolated whole-gate proof; wider
network/lighthouse implementation and native whole-suite stability remain open.

The handover's lighthouse roles require guarded wider-network transport and
explicit session exposure. The existing Links host is LAN-only, but its libp2p
connection gater runs after some QUIC stateless responses. Those responses must
respect the same boundary before any wider-network capability can be enabled.

The fresh complete isolated baseline passed at b6b469a, with unchanged default
scheduling, four CPUs/six GiB, original deadlines, builds and shipped scan.
A real local UDP probe against the production Links service reproduced a 31-byte
version-negotiation response from a source outside the fixture's LAN predicate.
A positive allowed probe first proved that the request/listener could respond.
All packets stayed on this computer. An initial Windows NIC-to-loopback route
error was corrected by using separate owned local listeners; that error is not
claimed as the functional red result.

The libp2p QUIC reuse manager now installs a guarded native PacketConn from Run.
The adapter applies the existing on-link predicate at ReadFrom, ReadMsgUDP,
ReadBatch, WriteTo and WriteMsgUDP. It starts no worker or timer, and retains
the underlying deadline, close, socket-option, ECN/GSO and batching behavior.
NewService remains free of I/O and background work. No library, cryptography,
wire protocol, ALPN, source authority, configuration or resource ceiling changes.

An explicit ReadBatch is necessary: the pinned quic-go OOB adapter otherwise
unwraps SyscallConn and reads through x/net, bypassing ReadMsgUDP. Filtering a
batch must copy admitted payload and metadata into the original destination
buffer slots. Swapping whole messages would detach quic-go's separately owned
packet-buffer pool. Short destination storage returns ErrShortBuffer. A complete
rejected batch keeps waiting on the original socket deadline. Private per-Run
refusal counters let tests distinguish processed admission from a silent fixture.

The production socket regression passed after the repair (native package 1.578s).
Focused batch/buffer/admission tests passed in 1.693s. The first full native
Links run failed the added batch-deadline test: x/net's batch receive syscall is
unavailable on Windows. The pinned QUIC stack uses single-packet reads there.
The adapter now supplies that native Windows path and retains x/net batching on
the other targets. Revised targeted races passed in 2.485s, including actual
IPv6 authenticated delivery, ordinary/OOB/batch deadlines and close, plus the
existing TCP/QUIC reciprocal payload and persistence-ACK tests. The revised full
native Links races passed in 100.683s, including existing admission, provenance,
retry, quotas, discovery, mDNS and lifecycle checks. Native lint then found an
unchecked native batch count. A bounded malformed-reader regression reproduced
an out-of-range panic; count validation now fails closed before indexing, without
an analyzer exclusion. Revised targeted races passed in 2.377s and full native
lint has zero issues. The first changed-source gate at tree
07cd882603041fbaee6b4fb3d0c9f669893e8d1e failed the added Linux batch-deadline
test. x/net can return -1 together with a timeout/close error; count validation
incorrectly replaced that native error with ErrShortBuffer. The fixture exited 1
without OOM, was inspected/removed and its helper joined. A separate native
regression reproduced the error replacement. Native errors now take priority
when no packet was read; impossible successful counts still fail closed. Revised
focused races passed in 2.369s and final full native lint has zero issues.
No deadline, rule or count was weakened.

The focused Linux race run passed in 2.101s with no skips, including actual IPv6
delivery, stateless-response refusal, buffer/OOB metadata, native deadline/close
and malformed counts, plus reciprocal TCP/QUIC persistence-ACK behavior. The
complete revised isolated gate used the same exact source tree
70ef79ea0f67aaa8f58f39cd68bd365a9f0b8fcd and passed format, zero lint issues,
default races (command 204.579s, application 217.897s, Links 111.375s, dashboard
2.515s, demo 1.249s), version injection, three zero-CGO targets, tray and shipped
scan. Unchanged Events/Internet/bundle/book and other packages reused passing
Go cache. Whole gates stayed sequential with default scheduling and original
counts/deadlines/resources. The four-CPU/six-GiB final fixture ran
15:16:51Z-15:21:49Z, exited 0 without OOM, was inspected/removed and its helper
joined. The focused fixture was inspected/removed as well; all owned handles are
joined and the empty sole internal network was removed. Artifacts/cache remain.
Only STATE and this ADR changed after the accepted source.

This closes a default packet-admission gap; it does not implement lighthouse
roles, a WAN dial permit, public exposure consent, observation/rendezvous/forwarding/
mailbox protocols or the required CLI. Those remain the active implementation
target, with the existing publication and native-stability holds preserved.
