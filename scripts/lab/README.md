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
