package vpnnet

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/jduerrmann/quietTorrent/internal/wirefilter"
)

func TestNilGuardRefusesEverything(t *testing.T) {
	var g *Guard
	if _, err := g.DialContext(context.Background(), "tcp", "192.0.2.1:80"); !errors.Is(err, ErrDown) {
		t.Errorf("DialContext: %v", err)
	}
	if _, err := g.DialDNS(context.Background(), "udp", "192.0.2.53:53"); !errors.Is(err, ErrDown) {
		t.Errorf("DialDNS: %v", err)
	}
	if _, err := g.ListenPacket("udp4", ":0"); !errors.Is(err, ErrDown) {
		t.Errorf("ListenPacket: %v", err)
	}
	if _, err := g.PeerDialer(nil).Dial(context.Background(), "192.0.2.1:6881"); !errors.Is(err, ErrDown) {
		t.Errorf("PeerDialer: %v", err)
	}
	if _, ok := g.Current(); ok {
		t.Error("Current reports up")
	}
}

func TestDownGuardOpensNoSocketAndResolvesNothing(t *testing.T) {
	g := testGuard(53)
	before := ownSockets(t)
	ctx := context.Background()
	if _, err := g.DialContext(ctx, "tcp", "tracker.test:80"); !errors.Is(err, ErrDown) {
		t.Errorf("DialContext: %v", err)
	}
	if _, err := g.ListenPacket("udp", ":0"); !errors.Is(err, ErrDown) {
		t.Errorf("ListenPacket: %v", err)
	}
	_, err := g.resolver.LookupNetIP(ctx, "ip", "tracker.test")
	failsFrom(t, "lookup while down", err, ErrDown)
	_, err = net.ResolveUDPAddr("udp4", "udp-tracker.test:6969")
	failsFrom(t, "process-wide lookup while down", err, ErrDown)
	for s := range ownSockets(t) {
		if !before[s] {
			t.Errorf("socket opened while down: %+v", s)
		}
	}
}

func TestDialBindsToTheVPNAddressAndInterface(t *testing.T) {
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(53)
	b := loopBinding(t, "127.0.0.2")
	g.set(b, true)

	c, err := g.DialContext(context.Background(), "tcp", srv.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := netip.MustParseAddrPort(c.LocalAddr().String()).Addr(); got != b.V4 {
		t.Errorf("local address %v, want %v", got, b.V4)
	}
	raw := c.(*conn).Conn.(*net.TCPConn)
	// Windows takes the IPv4 index in network order and reads it back in host order.
	if got := sockopt(t, raw, windows.IPPROTO_IP, ipUnicastIf); uint32(got) != b.Index4 {
		t.Errorf("IP_UNICAST_IF = %#x, want %d", got, b.Index4)
	}
	echoes(t, c)
}

// A vanished adapter leaves an index Windows refuses, so even a stale binding
// cannot open a socket on another route.
func TestDialOnAnInterfaceThatDoesNotExistFails(t *testing.T) {
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(53)
	b := loopBinding(t, "127.0.0.2")
	b.Index4 = 9999
	g.set(b, true)
	if c, err := g.DialContext(context.Background(), "tcp", srv.String()); err == nil {
		c.Close()
		t.Fatal("dial succeeded on a missing interface")
	}
	// The loopback index in host order is refused, so the byte order matters.
	s, err := windows.Socket(windows.AF_INET, windows.SOCK_DGRAM, windows.IPPROTO_UDP)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.Closesocket(s)
	if err := windows.SetsockoptInt(s, windows.IPPROTO_IP, ipUnicastIf, int(loopbackIndex(t))); err == nil {
		t.Error("index in host byte order accepted")
	}
}

func TestPeerDialerDialsThroughTheTunnel(t *testing.T) {
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(53)
	g.set(loopBinding(t, "127.0.0.2"), true)
	d := g.PeerDialer(nil)
	if d.DialerNetwork() != "tcp" {
		t.Fatalf("DialerNetwork = %q", d.DialerNetwork())
	}
	c, err := d.Dial(context.Background(), srv.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(waitLimit))
	hs := peerHandshake()
	if _, err := c.Write(hs); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(hs))
	if _, err := io.ReadFull(c, buf); err != nil || !bytes.Equal(buf, hs) {
		t.Fatalf("echo = %x, %v", buf, err)
	}
	if _, err := d.Dial(context.Background(), "[2001:db8::1]:6881"); !errors.Is(err, ErrFamilyOff) {
		t.Errorf("IPv6 peer without tunnelled IPv6: %v", err)
	}
}

// peerHandshake is a BEP 3 handshake with only the BEP 10 extension bit.
func peerHandshake() []byte {
	b := append([]byte{19}, "BitTorrent protocol"...)
	b = append(b, 0, 0, 0, 0, 0, 0x10, 0, 0)
	return append(b, make([]byte, 40)...)
}

// TestPeerConnectionClosesOnAForbiddenFrame: a frame outside the allowlist
// never reaches the peer and closes the connection; the frames before it do.
func TestPeerConnectionClosesOnAForbiddenFrame(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan []byte, 1)
	go func() {
		s, err := ln.Accept()
		if err != nil {
			got <- nil
			return
		}
		defer s.Close()
		s.SetDeadline(time.Now().Add(waitLimit))
		b, _ := io.ReadAll(s) // until the client closes
		got <- b
	}()
	g := testGuard(53)
	g.set(loopBinding(t, "127.0.0.2"), true)
	var reported []string
	c, err := g.PeerDialer(func(v *wirefilter.Violation) { reported = append(reported, v.What) }).
		Dial(context.Background(), ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	defer func() {
		if len(reported) != 1 || reported[0] != "have" {
			t.Errorf("reported %q, want exactly one report naming have", reported)
		}
	}()
	interested := []byte{0, 0, 0, 1, 2}
	have := []byte{0, 0, 0, 5, 4, 0, 0, 0, 7}
	if _, err := c.Write(append(peerHandshake(), interested...)); err != nil {
		t.Fatal(err)
	}
	var v *wirefilter.Violation
	if _, err := c.Write(have); !errors.As(err, &v) {
		t.Fatalf("have: err %v, want a violation", err)
	}
	if _, err := c.Write(interested); err == nil {
		t.Error("write after the violation succeeded")
	}
	select {
	case b := <-got:
		if want := append(peerHandshake(), interested...); !bytes.Equal(b, want) {
			t.Errorf("peer received %x, want only the handshake and interested", b)
		}
	case <-time.After(waitLimit):
		t.Fatal("connection not closed after the forbidden frame")
	}
}

func TestDialRefusesIPv6WhenNotTunnelled(t *testing.T) {
	g := testGuard(53)
	g.set(loopBinding(t, "127.0.0.2"), true)
	before := ownSockets(t)
	for _, tc := range []struct{ network, addr string }{
		{"tcp", "[::1]:80"},
		{"tcp6", "[::1]:80"},
		{"udp", "[::1]:53"},
	} {
		if _, err := g.DialContext(context.Background(), tc.network, tc.addr); !errors.Is(err, ErrFamilyOff) {
			t.Errorf("%s %s: %v, want ErrFamilyOff", tc.network, tc.addr, err)
		}
	}
	if _, err := g.ListenPacket("udp6", ":0"); !errors.Is(err, ErrFamilyOff) {
		t.Errorf("ListenPacket udp6: %v, want ErrFamilyOff", err)
	}
	for s := range ownSockets(t) {
		if !before[s] {
			t.Errorf("socket opened for a refused IPv6 dial: %+v", s)
		}
	}
}

func TestDialUsesIPv6WhenTunnelled(t *testing.T) {
	srv := echoServer(t, "tcp6", "[::1]:0")
	g := testGuard(53)
	b := loopBinding(t, "127.0.0.2")
	b.V6 = netip.MustParseAddr("::1")
	g.set(b, true)
	c, err := g.DialContext(context.Background(), "tcp6", srv.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	raw := c.(*conn).Conn.(*net.TCPConn)
	if got := sockopt(t, raw, windows.IPPROTO_IPV6, ipv6UnicastIf); uint32(got) != b.Index6 {
		t.Errorf("IPV6_UNICAST_IF = %d, want %d", got, b.Index6)
	}
	echoes(t, c)
}

func TestDialRefusesDestinationsOutsideTheTunnel(t *testing.T) {
	g := New() // the real reachability rule
	b := loopBinding(t, "127.0.0.2")
	b.V6 = netip.MustParseAddr("::1")
	g.set(b, true)
	for _, addr := range []string{"127.0.0.1:80", "[::1]:80", "169.254.1.1:80", "[fe80::1]:80", "0.0.0.0:80", "224.0.0.1:80", "255.255.255.255:80", "[2001:db8::1%1]:80"} {
		if _, err := g.DialContext(context.Background(), "tcp", addr); !errors.Is(err, ErrNoRoute) {
			t.Errorf("%s: %v, want ErrNoRoute", addr, err)
		}
	}
}

func TestDialResolvesNamesThroughTheVPNDNS(t *testing.T) {
	port, queries := fakeDNS(t)
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(port)
	g.set(loopBinding(t, "127.0.0.2"), true)

	c, err := g.DialContext(context.Background(), "tcp", net.JoinHostPort("tracker.test", strconv.Itoa(int(srv.Port()))))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	echoes(t, c)
	q := <-queries
	if q.name != "tracker.test" || q.from.Addr() != netip.MustParseAddr("127.0.0.2") {
		t.Errorf("DNS query %+v, want tracker.test from the VPN address", q)
	}
}

func TestProcessWideLookupsGoToTheVPNDNS(t *testing.T) {
	port, queries := fakeDNS(t)
	processGuard.dnsPort = port
	processGuard.reach = func(netip.Addr) bool { return true }
	processGuard.set(loopBinding(t, "127.0.0.2"), true)
	defer processGuard.set(Binding{}, false)

	// The library resolves UDP tracker names exactly like this.
	addr, err := net.ResolveUDPAddr("udp4", "udp-tracker.test:6969")
	if err != nil {
		t.Fatal(err)
	}
	if !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		t.Errorf("resolved %v", addr)
	}
	q := <-queries
	if q.name != "udp-tracker.test" || q.from.Addr() != netip.MustParseAddr("127.0.0.2") {
		t.Errorf("DNS query %+v, want udp-tracker.test from the VPN address", q)
	}
}

func TestLookupWithoutVPNDNSServerFails(t *testing.T) {
	g := testGuard(53)
	b := loopBinding(t, "127.0.0.2")
	b.DNS = nil
	g.set(b, true)
	if _, err := g.DialDNS(context.Background(), "udp", "192.0.2.53:53"); !errors.Is(err, ErrNoDNS) {
		t.Errorf("DialDNS: %v, want ErrNoDNS", err)
	}
	_, err := g.DialContext(context.Background(), "tcp", "tracker.test:80")
	failsFrom(t, "dial by name without a VPN DNS server", err, ErrNoDNS)
}

func TestListenPacketBindsToTheVPNAddressAndInterface(t *testing.T) {
	peer, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	g := testGuard(53)
	b := loopBinding(t, "127.0.0.2")
	g.set(b, true)

	pc, err := g.ListenPacket("udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	raw := pc.(*packetConn).PacketConn.(*net.UDPConn)
	if got := sockopt(t, raw, windows.IPPROTO_IP, ipUnicastIf); uint32(got) != b.Index4 {
		t.Errorf("IP_UNICAST_IF = %#x", got)
	}
	if _, err := pc.WriteTo([]byte("x"), peer.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	peer.SetDeadline(time.Now().Add(waitLimit))
	_, from, err := peer.ReadFrom(make([]byte, 8))
	if err != nil {
		t.Fatal(err)
	}
	if got := netip.MustParseAddrPort(from.String()).Addr(); got != b.V4 {
		t.Errorf("datagram from %v, want %v", got, b.V4)
	}
	if _, err := g.ListenPacket("tcp", ":0"); err == nil {
		t.Error("ListenPacket accepted tcp")
	}
}

// The library picks a UDP tracker's address only at WriteTo, so every
// datagram's destination is checked, not just the socket.
func TestListenPacketRefusesDestinationsOutsideTheTunnel(t *testing.T) {
	g := New() // the real reachability rule
	g.set(loopBinding(t, "127.0.0.2"), true)
	pc, err := g.ListenPacket("udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	for _, to := range []string{"127.0.0.1:6969", "255.255.255.255:6969", "224.0.0.1:6969", "0.0.0.0:6969", "169.254.1.1:6969"} {
		if _, err := pc.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(to))); !errors.Is(err, ErrNoRoute) {
			t.Errorf("WriteTo %s: %v, want ErrNoRoute", to, err)
		}
	}
	if _, err := pc.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("[2001:db8::1]:6969"))); !errors.Is(err, ErrFamilyOff) {
		t.Errorf("WriteTo IPv6 on an IPv4 socket: %v, want ErrFamilyOff", err)
	}
	if _, err := pc.WriteTo([]byte("x"), &net.IPAddr{IP: net.IPv4(192, 0, 2, 1)}); !errors.Is(err, ErrNoRoute) {
		t.Errorf("WriteTo a non-UDP address: %v, want ErrNoRoute", err)
	}
}

func TestDNSConnStaysAPacketConn(t *testing.T) {
	port, _ := fakeDNS(t)
	g := testGuard(port)
	g.set(loopBinding(t, "127.0.0.2"), true)
	c, err := g.DialDNS(context.Background(), "udp", "192.0.2.53:53")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, ok := c.(net.PacketConn); !ok {
		t.Errorf("DNS conn %T is no PacketConn; Go would frame queries as TCP", c)
	}
}

func TestListenPacketUsesIPv6WhenTunnelled(t *testing.T) {
	peer, err := net.ListenPacket("udp6", "[::1]:0")
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	g := testGuard(53)
	b := loopBinding(t, "127.0.0.2")
	b.V4 = netip.Addr{} // IPv6 only: plain "udp" must pick it
	b.V6 = netip.MustParseAddr("::1")
	g.set(b, true)
	pc, err := g.ListenPacket("udp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	raw := pc.(*packetConn).PacketConn.(*net.UDPConn)
	if got := sockopt(t, raw, windows.IPPROTO_IPV6, ipv6UnicastIf); uint32(got) != b.Index6 {
		t.Errorf("IPV6_UNICAST_IF = %d, want %d", got, b.Index6)
	}
	if _, err := pc.WriteTo([]byte("x"), peer.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	peer.SetDeadline(time.Now().Add(waitLimit))
	if _, from, err := peer.ReadFrom(make([]byte, 8)); err != nil || netip.MustParseAddrPort(from.String()).Addr() != b.V6 {
		t.Errorf("datagram from %v, %v; want %v", from, err, b.V6)
	}
	if _, err := pc.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("10.2.0.1:6969"))); !errors.Is(err, ErrFamilyOff) {
		t.Errorf("WriteTo IPv4 on an IPv6 socket: %v, want ErrFamilyOff", err)
	}
}
