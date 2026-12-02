"""Add one explicit fixture route inside an owned Linux network namespace.

Uses the installed kernel's rtnetlink ABI; it changes no host route or firewall.
The caller must grant NET_ADMIN to the fixture container only.
"""
import ipaddress
import json
import os
import socket
import struct
import sys

def attribute(kind, address):
    return struct.pack("=HH", 8, kind) + socket.inet_aton(str(address))

def request(kind, flags, payload, dump=False):
    message = struct.pack("=IHHII", 16 + len(payload), kind, flags, 1, 0) + payload
    messages = []
    with socket.socket(socket.AF_NETLINK, socket.SOCK_RAW, socket.NETLINK_ROUTE) as connection:
        connection.settimeout(2)
        connection.bind((0, 0))
        connection.sendto(message, (0, 0))
        while True:
            reply = connection.recv(65536)
            offset = 0
            while offset + 16 <= len(reply):
                length, response, response_flags, sequence, sender = struct.unpack_from("=IHHII", reply, offset)
                if length < 16 or offset + length > len(reply) or sequence != 1:
                    raise RuntimeError("invalid route acknowledgement")
                data = reply[offset + 16:offset + length]
                if response == 2:  # NLMSG_ERROR also carries successful ACKs.
                    error, = struct.unpack_from("=i", data)
                    if error:
                        raise OSError(-error, os.strerror(-error))
                    if not dump:
                        return messages
                elif response == 3:  # NLMSG_DONE
                    return messages
                elif dump and response == 24:
                    messages.append(data)
                offset += (length + 3) & ~3

def defaults():
    header = struct.pack("=BBBBBBBBI", socket.AF_INET, 0, 0, 0, 0, 0, 0, 0, 0)
    return [route for route in request(26, 0x301, header, dump=True)
            if len(route) >= 12 and route[0] == socket.AF_INET and route[1] == 0 and route[4] == 254]

isolating = sys.argv[1:] == ["--isolate"]
if not isolating:
    destination = ipaddress.ip_network(sys.argv[1], strict=True)
    gateway = ipaddress.ip_address(sys.argv[2])
    # Explicitly named, isolated observation fixtures need the production SDK's
    # public-address predicate. These three prefixes exist only on owned Docker
    # bridges with no masquerading, host ports or external default route.
    fixture_public = sys.argv[3:] == ["--fixture-public"]
    fixture_networks = [ipaddress.ip_network(f"23.86.{index}.0/24") for index in (1, 2, 3)]
    allowed_destination = destination.is_private or fixture_public and destination in fixture_networks
    allowed_gateway = gateway.is_private or fixture_public and any(gateway in network for network in fixture_networks)
    if destination.version != 4 or destination.prefixlen != 24 or not allowed_destination:
        raise ValueError("fixture destination must be a private IPv4 /24")
    if gateway.version != 4 or not allowed_gateway or gateway in destination:
        raise ValueError("fixture gateway must belong to the other private subnet")

# Only this fixture namespace's IPv4 default routes are removed. This permits
# cross-subnet forwarding without Docker internal-bridge filtering, while no
# endpoint or router has a route to an external destination.
removed = 0
for route in defaults():
    selected = route[:12]
    offset = 12
    while offset + 4 <= len(route):
        length, kind = struct.unpack_from("=HH", route, offset)
        if length < 4 or offset + length > len(route):
            raise RuntimeError("invalid route attribute")
        if kind in (1, 4, 5, 6, 15):  # destination, interface, gateway, metric, table
            selected += route[offset:offset + ((length + 3) & ~3)]
        offset += (length + 3) & ~3
    request(25, 5, selected)  # RTM_DELROUTE, REQUEST | ACK
    removed += 1
if defaults():
    raise RuntimeError("fixture still has an external default route")
result = {"default_routes_removed": removed, "isolated": True}
if not isolating:
    # RT_TABLE_MAIN=254, RTPROT_STATIC=4, RT_SCOPE_UNIVERSE=0, RTN_UNICAST=1.
    route = struct.pack("=BBBBBBBBI", socket.AF_INET, destination.prefixlen, 0, 0, 254, 4, 0, 1, 0)
    route += attribute(1, destination.network_address)  # RTA_DST
    route += attribute(5, gateway)  # RTA_GATEWAY
    request(24, 0x605, route)  # RTM_NEWROUTE, REQUEST | ACK | CREATE | EXCL
    result.update(destination=str(destination), gateway=str(gateway), installed=True)
print(json.dumps(result))
