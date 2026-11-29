package vpnnet

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestKillSwitchClosesEverythingAndRefusesUntilTheVPNReturns(t *testing.T) {
	port, _ := fakeDNS(t)
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(port)
	b := loopBinding(t, "127.0.0.2")
	g.set(b, true)
	ctx := context.Background()

	c, err := g.DialContext(ctx, "tcp", srv.String())
	if err != nil {
		t.Fatal(err)
	}
	pc, err := g.ListenPacket("udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}

	if !g.set(Binding{}, false) {
		t.Fatal("going down reported no change")
	}
	c.SetDeadline(time.Now().Add(waitLimit))
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Errorf("open connection after kill switch: %v, want closed", err)
	}
	pc.SetDeadline(time.Now().Add(waitLimit))
	if _, _, err := pc.ReadFrom(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Errorf("packet conn after kill switch: %v, want closed", err)
	}
	if _, err := g.DialContext(ctx, "tcp", srv.String()); !errors.Is(err, ErrDown) {
		t.Errorf("dial while down: %v", err)
	}
	if _, err := g.DialDNS(ctx, "udp", ""); !errors.Is(err, ErrDown) {
		t.Errorf("DNS while down: %v", err)
	}
	_, err = g.resolver.LookupNetIP(ctx, "ip", "tracker.test")
	failsFrom(t, "lookup while down", err, ErrDown)
	if _, err := g.ListenPacket("udp4", ":0"); !errors.Is(err, ErrDown) {
		t.Errorf("listen while down: %v", err)
	}

	g.set(b, true)
	c2, err := g.DialContext(ctx, "tcp", net.JoinHostPort("tracker.test", strconv.Itoa(int(srv.Port()))))
	if err != nil {
		t.Fatalf("dial after the VPN returned: %v", err)
	}
	defer c2.Close()
	echoes(t, c2)
}

func TestUnchangedBindingKeepsConnections(t *testing.T) {
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(53)
	b := loopBinding(t, "127.0.0.2")
	g.set(b, true)
	c, err := g.DialContext(context.Background(), "tcp", srv.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if g.set(loopBinding(t, "127.0.0.2"), true) {
		t.Error("the same binding again reported a change")
	}
	echoes(t, c)
}

func TestChangedBindingClosesConnectionsOfTheOldOne(t *testing.T) {
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(53)
	g.set(loopBinding(t, "127.0.0.2"), true)
	c, err := g.DialContext(context.Background(), "tcp", srv.String())
	if err != nil {
		t.Fatal(err)
	}
	if !g.set(loopBinding(t, "127.0.0.3"), true) {
		t.Fatal("new address reported no change")
	}
	c.SetDeadline(time.Now().Add(waitLimit))
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Errorf("connection of the old binding: %v, want closed", err)
	}
	c2, err := g.DialContext(context.Background(), "tcp", srv.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if got := netip.MustParseAddrPort(c2.LocalAddr().String()).Addr(); got != netip.MustParseAddr("127.0.0.3") {
		t.Errorf("new connection from %v, want 127.0.0.3", got)
	}
}

type closer struct{ closed atomic.Bool }

func (c *closer) Close() error { c.closed.Store(true); return nil }

func TestSocketThatRacedTheKillSwitchIsClosed(t *testing.T) {
	g := testGuard(53)
	g.set(loopBinding(t, "127.0.0.2"), true)
	gen, _ := g.current()
	g.set(Binding{}, false)
	c := &closer{}
	if err := g.track(gen, c); !errors.Is(err, ErrDown) {
		t.Errorf("track after the generation ended: %v", err)
	}
	if !c.closed.Load() {
		t.Error("late socket left open")
	}
}

func TestGenerationContextEndsWhenTheVPNDrops(t *testing.T) {
	g := testGuard(53)
	g.set(loopBinding(t, "127.0.0.2"), true)
	gen, _ := g.current()
	ctx, stop := gen.join(context.Background())
	defer stop()
	g.set(Binding{}, false)
	select {
	case <-ctx.Done():
	case <-time.After(waitLimit):
		t.Fatal("dial context still live after the VPN dropped")
	}
}

// A dial waiting for a DNS answer that never comes must end at once when the
// VPN drops, well before Go's own 5 s resolver timeout.
func TestDialInFlightEndsWhenTheVPNDrops(t *testing.T) {
	silent, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	asked := make(chan struct{}, 16)
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, err := silent.ReadFrom(buf); err != nil {
				return
			}
			asked <- struct{}{}
		}
	}()
	g := testGuard(uint16(silent.LocalAddr().(*net.UDPAddr).Port))
	g.set(loopBinding(t, "127.0.0.2"), true)
	result := make(chan error, 1)
	go func() {
		c, err := g.DialContext(context.Background(), "tcp", "tracker.test:80")
		if c != nil {
			c.Close()
		}
		result <- err
	}()
	<-asked
	start := time.Now()
	g.set(Binding{}, false)
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("dial succeeded after the VPN dropped")
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("dial ended %v after the VPN dropped", d)
		}
	case <-time.After(waitLimit):
		t.Fatal("dial still running after the VPN dropped")
	}
}

func TestClosedConnectionLeavesTheBooks(t *testing.T) {
	srv := echoServer(t, "tcp4", "127.0.0.1:0")
	g := testGuard(53)
	g.set(loopBinding(t, "127.0.0.2"), true)
	c, err := g.DialContext(context.Background(), "tcp", srv.String())
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	gen, _ := g.current()
	g.mu.Lock()
	n := len(gen.open)
	g.mu.Unlock()
	if n != 0 {
		t.Errorf("%d closed sockets still tracked", n)
	}
}

func TestUpdateFollowsTheAdapterList(t *testing.T) {
	g := New()
	if up, changed := g.Update([]Interface{ethernet()}, IsProton); up || changed {
		t.Errorf("no VPN: up=%v changed=%v", up, changed)
	}
	if up, changed := g.Update([]Interface{ethernet(), wireguard()}, IsProton); !up || !changed {
		t.Errorf("VPN appears: up=%v changed=%v", up, changed)
	}
	if up, changed := g.Update([]Interface{ethernet(), wireguard()}, IsProton); !up || changed {
		t.Errorf("same list: up=%v changed=%v", up, changed)
	}
	w := wireguard()
	w.Addrs = nil
	if up, changed := g.Update([]Interface{ethernet(), w}, IsProton); up || !changed {
		t.Errorf("VPN loses its address: up=%v changed=%v", up, changed)
	}
}

func TestWatchFollowsTheListAndEndsDown(t *testing.T) {
	type answer struct {
		ifs []Interface
		err error
	}
	var now atomic.Pointer[answer]
	now.Store(&answer{ifs: []Interface{ethernet(), wireguard()}})
	list := func() ([]Interface, error) { a := now.Load(); return a.ifs, a.err }
	changes := make(chan bool, 8)
	g := New()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { g.Watch(ctx, time.Millisecond, list, IsProton, func(up bool) { changes <- up }); close(done) }()

	expect := func(want bool) {
		t.Helper()
		select {
		case up := <-changes:
			if up != want {
				t.Fatalf("change to up=%v, want %v", up, want)
			}
		case <-time.After(waitLimit):
			t.Fatalf("no change to up=%v", want)
		}
	}
	expect(true)
	now.Store(&answer{err: errors.New("adapter list failed")})
	expect(false)
	now.Store(&answer{ifs: []Interface{wireguard()}})
	expect(true)
	cancel()
	expect(false)
	<-done
	if _, ok := g.Current(); ok {
		t.Error("guard still up after Watch ended")
	}
}

func TestInterfacesListsTheLoopbackAdapter(t *testing.T) {
	ifs, err := Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	idx := loopbackIndex(t)
	for _, ifc := range ifs {
		if ifc.Index4 == idx {
			if !ifc.Up || !containsAddr(ifc.Addrs, netip.MustParseAddr("127.0.0.1")) {
				t.Errorf("loopback adapter %+v", ifc)
			}
			return
		}
	}
	t.Fatalf("loopback index %d missing from %d adapters", idx, len(ifs))
}

func containsAddr(as []netip.Addr, a netip.Addr) bool {
	for _, x := range as {
		if x == a {
			return true
		}
	}
	return false
}
