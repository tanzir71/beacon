# ADR-099: Mailbox-Only Source Permissions

Date: 2026-12-03. Status: direct introduced mailbox transport implemented for
mailbox-only/cautious delivery with focused smoke checks. Circuit mailbox
clients and broader native/NAT/field qualification remain open.

The application now starts native Links when Beacon mailbox permission is
available even if private Beacon and Internet delivery are disabled. The new
AllowMailbox callback is separate from AllowOutbound and AllowWAN. It selects
the existing Beacon mailbox lane; it never enables a direct private-message
lane, public role, router mapping, unintroduced socket or Internet relay list.

Routing applies the current signed or approved source's mailbox role before
reserving its persisted dial retry. The transport revalidates the exact key,
address, signature/approval, expiry and live policy at socket admission. Ordinary
contacts and untrusted discovery cannot borrow mailbox permission. Personal
send and receive checks remain tied to their ordinary family permission even
when the same authenticated connection offers mailbox or record protocols.
DNS and unsupported addresses remain refused. Circuit routing still requires
ordinary permission; mailbox-only circuit access is a separate unfinished step.

WAN TCP and QUIC retain their existing exact source leases and shared connection,
handshake and encrypted-byte ownership. Packet admission now distinguishes a
live mailbox source from ordinary WAN permission. A known introduced mailbox's
signed IP may admit the pre-identity handshake; secured admission checks the
exact peer and source again. Public ingress through this new permission requires
this Run's explicitly installed mailbox role. It does not grant other public
roles or private reception.

LAN mailbox connections also retain an exact record/seed address lease through
the existing native connection wrapper. Its authority survives the short dial
operation but expires on committed source change, approval withdrawal, expiry,
owner shutdown or policy withdrawal. Incoming LAN mailbox admission uses the
current introduced mailbox's key/IP context; mailbox RPCs bind cancellation to
that source as well. Raw LAN QUIC packets no longer bypass a disabled ordinary
LAN policy; a live mailbox source or explicit mailbox-serving grant is needed.
The policy worker closes disallowed LAN and WAN connections, preserving allowed
mailbox sessions when ordinary Internet delivery is paused.

Automatic mDNS and signed/legacy UDP discovery do not start without ordinary
LAN permission. Already queued discovery cannot dial while it is disabled, and
the announcement write checks live permission too. The existing named, signed
record/approved-source route is the way to connect in cautious mode. Mailbox-only
record exchange serves the owner's self record and does not grant directory
access. Wider directory, observation and relay serving retain their ordinary
connection policy checks in addition to their separate session grants.

The private lighthouse snapshot adds mailbox_wan_allowed alongside ordinary
wan_allowed. The Network card uses the separate mailbox field, so cautious mode
can honestly report an available wider mailbox while private Internet delivery
remains off. English/Banglish operator copy, generated lazy assets and labelled
demo reflect direct mailbox-only support and keep forwarded mailbox access
explicitly unfinished. No initial Home asset is added.

Focused evidence:

- Native TCP mailbox-only smoke passed in 0.29s (package 0.351s), covering signed
  introduced store/fetch/recipient commit/delete, private-send rejection, contact
  rejection before native dial, live mailbox permission withdrawal and connection
  retirement, exact serving-epoch withdrawal and unchanged shared byte limits.
- Isolated native QUIC mailbox-only smoke passed in 0.53s (package 0.581s) before
  the additional client-withdrawal assertion was added. The earlier combined
  TCP/QUIC run passed TCP but QUIC missed the existing five-second readiness and
  cancellation-join bounds. Its later isolated pass is not a repair or combined
  native qualification. The prior timing failure remains open.
- A real three-app cautious run passed in 186.40s: offline In mailbox, automatic
  recipient recovery, signed recipient proof/terminal retirement and retained
  copies reaching zero. The sender selected only beacon-mailbox; both clients
  had no direct contact connection, LAN-discovery dial or explicit raw dial.
  Quota windows were unchanged. This establishes a local native flow, not NAT,
  Internet-outage or regional field acceptance.
- One real English/dark 320px cautious mailbox-role browser flow passed with
  private WAN disabled, wider mailbox permission enabled, separate fresh consent,
  actual readiness, stop/32-slot restoration, unchanged config and no overflow
  or page errors. Its active card was inspected. Brand lint had zero errors;
  seven existing uppercase-key-construction heuristics remain warnings.
- Catalog parity passed in 0.035s. No full gate, broad race/fuzz/browser matrix,
  external lab, public relay, PR, push, Actions, tag, release or publication ran.

Next: independently introduced relay infrastructure for mailbox-only circuit
clients, exact mailbox-source binding through limited connections, remaining
spoken invitations and full B2/B5 acceptance. Resource/traffic/retry limits and
recipient-commit semantics must remain unchanged. Full native startup,
capacity/hostile-input and platform/field qualification are still unproven.
