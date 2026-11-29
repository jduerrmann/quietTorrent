package vpnnet

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"

	"github.com/jduerrmann/quietTorrent/internal/wirefilter"
)

// families reports which address families a network name allows.
func families(network string) (proto string, v4, v6 bool, err error) {
	switch network {
	case "tcp", "udp":
		return network, true, true, nil
	case "tcp4", "udp4":
		return network[:3], true, false, nil
	case "tcp6", "udp6":
		return network[:3], false, true, nil
	}
	return "", false, false, net.UnknownNetworkError(network)
}

// family is the suffix of an explicit network name, so a socket never
// becomes dual-stack.
func family(a netip.Addr) string {
	if a.Is6() {
		return "6"
	}
	return "4"
}

// DialContext dials through the tunnel; it fits the library's
// TrackerDialContext and HTTPDialContext. Host names are resolved through
// the VPN's DNS server; addresses are tried in the order the lookup returns.
func (g *Guard) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	gen, err := g.current()
	if err != nil {
		return nil, err
	}
	proto, v4, v6, err := families(network)
	if err != nil {
		return nil, err
	}
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil {
		return nil, err
	}
	ctx, stop := gen.join(ctx)
	defer stop()

	ips, err := g.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	err = ErrFamilyOff
	for _, ip := range ips {
		if ip.Is4() && !v4 || ip.Is6() && !v6 {
			continue
		}
		var c net.Conn
		if c, err = g.dial(ctx, gen, proto, netip.AddrPortFrom(ip, uint16(port))); err == nil {
			return c, nil
		}
	}
	return nil, err
}

// lookup returns a literal as is and resolves a name through the tunnel.
func (g *Guard) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip.Unmap()}, nil
	}
	ips, err := g.resolver.LookupNetIP(ctx, "ip", host)
	for i := range ips {
		ips[i] = ips[i].Unmap()
	}
	return ips, err
}

// dial opens one socket from the binding's address on its interface.
func (g *Guard) dial(ctx context.Context, gen *generation, proto string, to netip.AddrPort) (net.Conn, error) {
	if err := g.allowed(gen, to.Addr()); err != nil {
		return nil, err
	}
	from, idx, _ := gen.local(to.Addr().Is6())
	var laddr net.Addr = &net.TCPAddr{IP: from.AsSlice()}
	if proto == "udp" {
		laddr = &net.UDPAddr{IP: from.AsSlice()}
	}
	d := net.Dialer{LocalAddr: laddr, Control: unicastIf(idx, from.Is6())}
	c, err := d.DialContext(ctx, proto+family(from), to.String())
	if err != nil {
		return nil, err
	}
	var w io.Closer = &conn{Conn: c, g: g, gen: gen}
	if uc, ok := c.(*net.UDPConn); ok {
		// Go's resolver frames DNS as UDP only if the conn is a PacketConn.
		w = &udpConn{UDPConn: uc, g: g, gen: gen}
	}
	if err := g.track(gen, w); err != nil {
		return nil, err
	}
	return w.(net.Conn), nil
}

// allowed refuses a destination the tunnel cannot carry or whose family is
// off: loopback, link-local, multicast, broadcast, unspecified, zoned.
func (g *Guard) allowed(gen *generation, a netip.Addr) error {
	if a.Zone() != "" || !g.reach(a) {
		return ErrNoRoute
	}
	_, _, err := gen.local(a.Is6())
	return err
}

// DialDNS is the Dial of every resolver in the process. It ignores the
// server Go chose from the Windows configuration and asks the VPN's.
func (g *Guard) DialDNS(ctx context.Context, network, _ string) (net.Conn, error) {
	gen, err := g.current()
	if err != nil {
		return nil, err
	}
	if len(gen.b.DNS) == 0 {
		return nil, ErrNoDNS
	}
	proto, _, _, err := families(network)
	if err != nil {
		return nil, err
	}
	ctx, stop := gen.join(ctx)
	defer stop()
	return g.dial(ctx, gen, proto, netip.AddrPortFrom(gen.b.DNS[0], g.dnsPort))
}

// ListenPacket opens a UDP socket on the binding's address; it fits the
// library's TrackerListenPacket. Plain "udp" uses IPv4 when it is on.
func (g *Guard) ListenPacket(network, address string) (net.PacketConn, error) {
	gen, err := g.current()
	if err != nil {
		return nil, err
	}
	proto, v4, v6, err := families(network)
	if err != nil || proto != "udp" {
		return nil, net.UnknownNetworkError(network)
	}
	port, err := listenPort(address)
	if err != nil {
		return nil, err
	}
	useV6 := !v4 || !gen.b.V4.IsValid()
	if useV6 && !v6 {
		return nil, ErrFamilyOff
	}
	from, idx, err := gen.local(useV6)
	if err != nil {
		return nil, err
	}
	lc := net.ListenConfig{Control: unicastIf(idx, useV6)}
	pc, err := lc.ListenPacket(gen.ctx, "udp"+family(from), netip.AddrPortFrom(from, port).String())
	if err != nil {
		return nil, err
	}
	w := &packetConn{PacketConn: pc, g: g, gen: gen, v6: useV6}
	if err := g.track(gen, w); err != nil {
		return nil, err
	}
	return w, nil
}

// listenPort takes the port of ":0", "" or "host:port"; the host is ignored
// because the socket always binds to the VPN address.
func listenPort(address string) (uint16, error) {
	if address == "" {
		return 0, nil
	}
	_, p, err := net.SplitHostPort(address)
	if err != nil {
		return 0, err
	}
	if p == "" {
		return 0, nil
	}
	n, err := strconv.ParseUint(p, 10, 16)
	return uint16(n), err
}

// PeerDialer is the dialer for the library's Client.AddDialer. The library
// tries every dialer for every peer, so one "tcp" dialer covers both
// families; DialContext refuses IPv6 unless it is tunnelled. Every peer
// connection writes through the outgoing allowlist.
type PeerDialer struct {
	g      *Guard
	report func(*wirefilter.Violation)
}

// PeerDialer returns the peer dialer; report, if not nil, is called once per
// connection the allowlist closes, so a missed source in the fork shows up.
func (g *Guard) PeerDialer(report func(*wirefilter.Violation)) PeerDialer {
	return PeerDialer{g, report}
}

func (d PeerDialer) Dial(ctx context.Context, addr string) (net.Conn, error) {
	c, err := d.g.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	return Filtered(c, d.report), nil
}

func (PeerDialer) DialerNetwork() string { return "tcp" }

// Filtered wraps a peer connection so every write passes the outgoing
// allowlist; the first forbidden frame is reported, never written, and
// closes the connection. Embedding the net.Conn interface hides ReadFrom and
// similar fast paths that would bypass Write.
func Filtered(c net.Conn, report func(*wirefilter.Violation)) net.Conn {
	return &filteredConn{Conn: c, f: wirefilter.New(), report: report}
}

type filteredConn struct {
	net.Conn
	report func(*wirefilter.Violation)
	mu     sync.Mutex
	f      *wirefilter.Filter
	err    error // set once; every later write fails with it
}

func (c *filteredConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return 0, c.err
	}
	out, err := c.f.Check(p)
	if len(out) > 0 {
		if _, werr := c.Conn.Write(out); werr != nil {
			c.err = werr
			return 0, werr
		}
	}
	if err != nil {
		c.err = err
		_ = c.Conn.Close()
		var v *wirefilter.Violation
		if c.report != nil && errors.As(err, &v) {
			c.report(v)
		}
		return 0, err
	}
	return len(p), nil
}

// conn, udpConn and packetConn leave the guard's books when closed.
type conn struct {
	net.Conn
	g   *Guard
	gen *generation
}

func (c *conn) Close() error {
	c.g.untrack(c.gen, c)
	return c.Conn.Close()
}

// udpConn is a connected UDP socket (DNS) that stays a net.PacketConn.
type udpConn struct {
	*net.UDPConn
	g   *Guard
	gen *generation
}

func (c *udpConn) Close() error {
	c.g.untrack(c.gen, c)
	return c.UDPConn.Close()
}

// packetConn is an unconnected UDP socket; the library picks each
// destination at WriteTo, so every datagram's destination is checked.
type packetConn struct {
	net.PacketConn
	g   *Guard
	gen *generation
	v6  bool
}

func (c *packetConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	ua, ok := addr.(*net.UDPAddr)
	if !ok {
		return 0, ErrNoRoute
	}
	to := ua.AddrPort()
	a := to.Addr().Unmap()
	if a.Is6() != c.v6 {
		return 0, ErrFamilyOff
	}
	if err := c.g.allowed(c.gen, a); err != nil {
		return 0, err
	}
	return c.PacketConn.WriteTo(b, net.UDPAddrFromAddrPort(netip.AddrPortFrom(a, to.Port())))
}

func (c *packetConn) Close() error {
	c.g.untrack(c.gen, c)
	return c.PacketConn.Close()
}
