//go:build windows

package seedertest

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/jduerrmann/quietTorrent/internal/sockets"
	"github.com/jduerrmann/quietTorrent/internal/vpnnet"
	"github.com/jduerrmann/quietTorrent/internal/wirefilter"
)

// netEvent is one call of a network hook the client was given.
type netEvent struct {
	At      time.Time
	Hook    string // "peer-dial", "tracker-dial", "http-dial", "udp-listen", "udp-write"
	Addr    string
	Allowed bool
	Reason  string // why a refused call was refused
}

// netRec stands in for the VPN-bound dialer, listener and resolver: it lets
// through only the test endpoints, records every call, and can drop "the
// adapter" to simulate the kill switch.
type netRec struct {
	peers       map[netip.AddrPort]bool
	httpTracker netip.AddrPort
	udpTracker  netip.AddrPort

	mu       sync.Mutex
	events   []netEvent
	conns    []net.Conn
	pconns   []net.PacketConn
	localTCP map[netip.AddrPort]bool
	localUDP map[netip.AddrPort]bool
	down     bool
	// Dials to holdAddr wait for release, so one is still in flight when the
	// download completes.
	holdAddr netip.AddrPort
	release  chan struct{}
	held     []heldDial
	// violations are the frames the outgoing filter refused: a source the
	// fork still has, which the filter hides from the test peers.
	violations []string
}

func (r *netRec) violation(v *wirefilter.Violation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.violations = append(r.violations, v.What)
}

func (r *netRec) Violations() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.violations...)
}

// heldDial is one dial the hook held back.
type heldDial struct {
	Start, End time.Time
	Err        error // the context error if the client gave up before the release
}

var errRefused = errors.New("seedertest: refused by recording hook")

func (r *netRec) holdDials(ap netip.AddrPort) {
	r.holdAddr, r.release = ap, make(chan struct{})
}

// releaseHeld lets held dials proceed and returns those that ended so far.
func (r *netRec) releaseHeld() []heldDial {
	if r.release == nil {
		return nil
	}
	close(r.release)
	time.Sleep(200 * time.Millisecond) // fixed wait: lets a released dial record its end
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]heldDial(nil), r.held...)
}

// hold blocks a dial to the held address until release or the client gives up.
func (r *netRec) hold(ctx context.Context, ap netip.AddrPort) error {
	if r.release == nil || ap != r.holdAddr {
		return nil
	}
	h := heldDial{Start: time.Now()}
	var err error
	select {
	case <-r.release:
	case <-ctx.Done():
		err = ctx.Err()
		h.Err = err
	}
	h.End = time.Now()
	r.mu.Lock()
	r.held = append(r.held, h)
	r.mu.Unlock()
	return err
}

func newNetRec(peers []netip.AddrPort, httpTracker, udpTracker netip.AddrPort) *netRec {
	r := &netRec{peers: map[netip.AddrPort]bool{}, httpTracker: httpTracker, udpTracker: udpTracker,
		localTCP: map[netip.AddrPort]bool{}, localUDP: map[netip.AddrPort]bool{}}
	for _, p := range peers {
		r.peers[p] = true
	}
	return r
}

// admit records a call and returns nil only if it may proceed.
func (r *netRec) admit(hook, addr string, ok bool, reason string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.down {
		ok, reason = false, "vpn down"
	}
	if ok {
		reason = "" // a reason describes a refusal only
	}
	r.events = append(r.events, netEvent{At: time.Now(), Hook: hook, Addr: addr, Allowed: ok, Reason: reason})
	if !ok {
		if r.down {
			return errVPNDown
		}
		return errRefused
	}
	return nil
}

func (r *netRec) Events() []netEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]netEvent(nil), r.events...)
}

func (r *netRec) keep(c net.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ap, err := netip.ParseAddrPort(c.LocalAddr().String()); err == nil {
		r.localTCP[ap] = true
	}
	r.conns = append(r.conns, c)
}

// dropVPN closes everything the hooks handed out and refuses from now on.
func (r *netRec) dropVPN() {
	setDNSDown(true)
	r.mu.Lock()
	r.down = true
	cs, ps := r.conns, r.pconns
	r.mu.Unlock()
	for _, c := range cs {
		_ = c.Close()
	}
	for _, p := range ps {
		_ = p.Close()
	}
}

func dialTCP4(ctx context.Context, ap netip.AddrPort) (net.Conn, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	return d.DialContext(ctx, "tcp4", ap.String())
}

// peerDialer is added with Client.AddDialer; built-in TCP and uTP are off.
type peerDialer struct{ r *netRec }

func (d peerDialer) Dial(ctx context.Context, addr string) (net.Conn, error) {
	ap, err := netip.ParseAddrPort(addr)
	reason := ""
	switch {
	case err != nil:
		reason = "not an IP:port"
	case ap.Addr().Unmap().Is6():
		reason = "IPv6 peer without an IPv6 tunnel"
	case !d.r.peers[ap]:
		reason = "not a test peer"
	}
	if err := d.r.admit("peer-dial", addr, reason == "", reason); err != nil {
		return nil, err
	}
	if err := d.r.hold(ctx, ap); err != nil {
		return nil, err
	}
	c, err := dialTCP4(ctx, ap)
	if err != nil {
		return nil, err
	}
	d.r.keep(c)
	// The same outgoing allowlist the VPN-bound peer dialer applies.
	return vpnnet.Filtered(c, d.r.violation), nil
}

// DialerNetwork matches vpnnet.PeerDialer: one dialer for both families.
func (peerDialer) DialerNetwork() string { return "tcp" }

// trackerDial resolves through the process resolver (the test DNS), as the
// VPN-bound dialer resolves through the tunnel.
func (r *netRec) trackerDial(ctx context.Context, _, addr string) (net.Conn, error) {
	host, port, _ := net.SplitHostPort(addr)
	want := fmt.Sprint(r.httpTracker.Port())
	ok := host == trackerHost && port == want
	if err := r.admit("tracker-dial", addr, ok, "not the HTTP test tracker"); err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("seedertest: resolve %s: %v", host, err)
	}
	c, err := dialTCP4(ctx, netip.AddrPortFrom(ips[0], r.httpTracker.Port()))
	if err == nil {
		r.keep(c)
	}
	return c, err
}

func (r *netRec) httpDial(_ context.Context, _, addr string) (net.Conn, error) {
	return nil, r.admit("http-dial", addr, false, "no web seeds or metainfo fetches in this test")
}

func (r *netRec) listenPacket(network, addr string) (net.PacketConn, error) {
	ok := network == "udp" || network == "udp4"
	if err := r.admit("udp-listen", network+" "+addr, ok, "IPv6 without an IPv6 tunnel"); err != nil {
		return nil, err
	}
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if ap, err := netip.ParseAddrPort(pc.LocalAddr().String()); err == nil {
		r.localUDP[ap] = true
	}
	r.pconns = append(r.pconns, pc)
	r.mu.Unlock()
	return recPacketConn{pc, r}, nil
}

// recPacketConn lets datagrams go only to the UDP test tracker.
type recPacketConn struct {
	net.PacketConn
	r *netRec
}

func (c recPacketConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	ap, err := netip.ParseAddrPort(addr.String())
	ok := err == nil && ap.Addr().Unmap() == c.r.udpTracker.Addr() && ap.Port() == c.r.udpTracker.Port()
	if err := c.r.admit("udp-write", addr.String(), ok, "not the UDP test tracker"); err != nil {
		return 0, err
	}
	return c.PacketConn.WriteTo(b, addr)
}

// sampler lists the process's sockets every 50 ms, because a recording hook
// only sees what passes it.
type sampler struct {
	stop, done chan struct{}
	baseline   map[sockets.Socket]bool
	mu         sync.Mutex
	seen       map[sockets.Socket]time.Time
	err        error
}

func startSampler() (*sampler, error) {
	base, err := sockets.ForProcess(uint32(os.Getpid()))
	if err != nil {
		return nil, err
	}
	s := &sampler{stop: make(chan struct{}), done: make(chan struct{}),
		baseline: map[sockets.Socket]bool{}, seen: map[sockets.Socket]time.Time{}}
	for _, b := range base {
		s.baseline[b] = true
	}
	go s.loop()
	return s, nil
}

func (s *sampler) loop() {
	defer close(s.done)
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		s.sample()
		select {
		case <-s.stop:
			s.sample()
			return
		case <-t.C:
		}
	}
}

func (s *sampler) sample() {
	ss, err := sockets.ForProcess(uint32(os.Getpid()))
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.err = err
		return
	}
	for _, x := range ss {
		if _, ok := s.seen[x]; !ok && !s.baseline[x] {
			s.seen[x] = now
		}
	}
}

type seenSocket struct {
	sockets.Socket
	At time.Time
}

func (s *sampler) Stop() ([]seenSocket, error) {
	close(s.stop)
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]seenSocket, 0, len(s.seen))
	for x, at := range s.seen {
		out = append(out, seenSocket{x, at})
	}
	return out, s.err
}

// unexpectedSockets returns every new socket that is neither a test server
// socket on loopback nor a socket the recording hooks handed to the client.
func unexpectedSockets(ss []seenSocket, tcpServers map[uint16]bool, udpServer uint16, r *netRec) []seenSocket {
	r.mu.Lock()
	defer r.mu.Unlock()
	loop := netip.AddrFrom4([4]byte{127, 0, 0, 1})
	local := func(s seenSocket) netip.AddrPort {
		return netip.AddrPortFrom(s.Local.Addr().Unmap(), s.Local.Port())
	}
	var out []seenSocket
	for _, s := range ss {
		l := local(s)
		switch s.Proto {
		case "tcp4", "tcp6":
			if (l.Addr() == loop && tcpServers[l.Port()]) || r.localTCP[l] {
				continue
			}
		case "udp4", "udp6":
			if (l.Addr() == loop && l.Port() == udpServer) || r.localUDP[l] {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}
