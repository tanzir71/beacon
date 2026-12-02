# Direct WAN application lab

`wan.ps1` builds the actual production command and runs two Beacon processes on
different private IPv4 /24s with one router. It exercises the CLI and private
operator API, signed QR-text invites, queued encrypted delivery, Internet path
evidence, a five-second Internet drill and delivery after automatic recovery.
It checks message IDs/deduplication, unknown geography, unchanged configuration
and absence of the known message bodies in the database/WAL bytes.

This is routed-subnet integration evidence. It does not implement or qualify NAT
traversal, public lighthouses, ISP behavior, physical phones or the B5 field test.
Focused native transport tests separately exercise TCP and QUIC.

Run from PowerShell with Docker Desktop using the locally prepared verification
image `beacon-integration-check:20261125` (Go, Node, Python and tar) and the owned
`beacon-go-build-cache` volume. No image is pulled by this script. Supply a tar
of the complete candidate source, a separate `.git` archive for original file
modes, and the populated Go module-cache archive. A HEAD-only source archive
omits uncommitted work and must not be used to verify a working-tree candidate.

```powershell
./scripts/lab/wan.ps1 -SourceArchive C:/lab/candidate-source.tar `
  -GitArchive C:/lab/candidate-git.tar -ModulesArchive C:/lab/modules.tar `
  -ArtifactRoot C:/lab/results -RunId beacon-wan86-app4
```

Use a fresh RunId. Existing Docker objects and artifact directories are refused.
The script owns only its exact named containers, networks and volumes. Each
endpoint and router removes its own namespace's IPv4 default route before
starting Beacon; only the explicit route to the other private /24 remains.
Docker bridge masquerading is disabled and no host ports are published. Route
changes and NET_ADMIN apply to these fixture namespaces, never the host. The
fixture uses the installed Linux rtnetlink ABI without an extra routing package.

The builder runs alone at four CPUs/six GiB. The two endpoint processes and
router together use at most 3.25 CPUs and 5,248 MiB. Shared coordination contains
only public invites, public identity, result metadata and message IDs; identity
keys and private stores stay inside their endpoint containers. A TCP preflight
separates fixture-routing failures from application failures before acceptance.

Each application must join normally. Cleanup inspects exit/OOM state, records
container logs/inspection and public results, removes the exact owned objects,
and refuses to delete a nonempty network. Archives, logs, public artifacts and
the build cache remain available for review. No publication, release, Git push
or host networking configuration is performed.

Pass `-Scenario rendezvous` for three production apps on three separate /24s.
Clients A and C have routes only to B's network and a TCP preflight verifies they
cannot reach each other. B starts with the ordinary 32-slot profile, enables the
specifically confirmed session rendezvous role, and shares its actual signed
role-bearing invitation. A registers first; C then accepts only B's invitation
and learns A's signed record through B. Native TCP/QUIC tests additionally check
the exact discovered subject and signature, rather than only aggregate counts.

The scenario verifies that directory registration creates no human contact or
personal-message reception. B stops the role, joins its old host, returns to the
32-slot profile and shares a signed role withdrawal that both clients verify with
the real acceptance command. Ordinary source-authorized connections may reconnect
after the role stops; their presence alone does not establish a public directory
or personal-message permission. Exact permission cancellation and retirement of
old native sockets are covered by the native transport tests.

The three endpoints plus router use at most 3.25 CPUs and 5,228 MiB. All default
routes are removed, there is no NAT or masquerading, and private identity/store
files stay inside their endpoint containers. This proves the rendezvous directory
across routed networks; NAT traversal, relay and mailbox roles remain separate
work.

Pass `-Scenario observation` for the standard libp2p Identify/AutoNAT v2 check.
B explicitly enables only the observation role. A and C separately accept B's
actual signed publication and verify their own addresses through real callback
connections. The server registers both clients without sharing their records or
accepting personal messages. Its signed withdrawal retires current address
evidence, restores the 32-slot profile and leaves saved configuration unchanged.
Geographic reach must remain unknown.

This scenario uses only `23.86.{1,2,3}.0/24` inside the owned isolated bridges so
the production SDK's public-address filter runs unchanged. The explicit
`--fixture-public` route option accepts only those three prefixes. There are no
external default routes, bridge masquerading or published host ports. These
public-looking fixture addresses do not establish public Internet accessibility,
NAT traversal or ISP/field qualification. The production binary uses no test-only
SDK options. Public observation transitions, aggregate shared-traffic debug
events and the endpoint daemon logs are retained to distinguish callback,
protocol and allowance failures. No identity keys or private database are copied
out of the endpoint containers.

`-Scenario observation-paced` is separate byte-window recovery evidence. It
introduces C after A's check and the conservative 61-second shared allowance
window, retaining the original 120-second endpoint deadline and every result,
privacy and withdrawal assertion. The original `observation` burst scenario is
unchanged: a burst can exhaust 59,000 bytes before the second callback completes.
The maintained SDK then throttles that observer for two minutes. A paced pass
does not repair or qualify burst throughput. The first client's earlier positive
result may expire before withdrawal; the second client's fresh result exercises
actual withdrawal. Keep burst/pressure qualification open separately.
