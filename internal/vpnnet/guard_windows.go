package vpnnet

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

var (
	ErrDown      = errors.New("vpnnet: VPN is not connected")
	ErrFamilyOff = errors.New("vpnnet: address family not tunnelled")
	ErrNoDNS     = errors.New("vpnnet: VPN adapter has no DNS server")
	ErrNoRoute   = errors.New("vpnnet: destination cannot be reached through the tunnel")
)

// Guard opens every socket and answers every lookup of the process, bound
// to the current VPN binding. It starts down; a nil *Guard is always down.
type Guard struct {
	mu       sync.Mutex
	gen      *generation // nil while down
	resolver *net.Resolver

	// Test knobs: the DNS port and which destinations count as reachable.
	dnsPort uint16
	reach   func(netip.Addr) bool
}

// generation is one period of an unchanged binding; everything opened in it
// is closed when it ends.
type generation struct {
	b      Binding
	ctx    context.Context
	cancel context.CancelFunc
	open   map[io.Closer]struct{} // nil once ended
}

func New() *Guard {
	g := &Guard{dnsPort: 53, reach: routable}
	g.resolver = &net.Resolver{PreferGo: true, Dial: g.DialDNS}
	return g
}

// InstallDefaultResolver routes every lookup through net.DefaultResolver,
// including the library's own, to g ([[process-wide-resolver]]). Call it
// once at start, before any network code runs; it is never undone.
func InstallDefaultResolver(g *Guard) {
	net.DefaultResolver.PreferGo = true
	net.DefaultResolver.Dial = g.DialDNS
}

// Update applies a new adapter list. It reports whether the VPN is up and
// whether anything changed; an unchanged binding keeps every connection.
func (g *Guard) Update(ifs []Interface, match func(Interface) bool) (up, changed bool) {
	b, err := Pick(ifs, match)
	return err == nil, g.set(b, err == nil)
}

// Watch polls list every interval until ctx ends, then leaves g down. A
// failing list counts as down. onChange, if set, sees every change, the
// final one to down included; it runs in the poll loop, so it must not block.
func (g *Guard) Watch(ctx context.Context, every time.Duration, list func() ([]Interface, error), match func(Interface) bool, onChange func(up bool)) {
	notify := func(up, changed bool) {
		if changed && onChange != nil {
			onChange(up)
		}
	}
	defer func() { notify(false, g.set(Binding{}, false)) }()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if ifs, err := list(); err != nil {
			notify(false, g.set(Binding{}, false))
		} else {
			notify(g.Update(ifs, match))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Current returns the binding in use, if the VPN is up.
func (g *Guard) Current() (Binding, bool) {
	gen, err := g.current()
	if err != nil {
		return Binding{}, false
	}
	b := gen.b
	b.DNS = append([]netip.Addr(nil), b.DNS...)
	return b, true
}

// set starts a new generation for b, or none if !up, and closes everything
// of the old one. It does nothing when the binding is unchanged.
func (g *Guard) set(b Binding, up bool) bool {
	g.mu.Lock()
	old := g.gen
	if up && old != nil && old.b.Equal(b) || !up && old == nil {
		g.mu.Unlock()
		return false
	}
	g.gen = nil
	if up {
		ctx, cancel := context.WithCancel(context.Background())
		b.DNS = append([]netip.Addr(nil), b.DNS...)
		g.gen = &generation{b: b, ctx: ctx, cancel: cancel, open: map[io.Closer]struct{}{}}
	}
	var doomed []io.Closer
	if old != nil {
		for c := range old.open {
			doomed = append(doomed, c)
		}
		old.open = nil
	}
	g.mu.Unlock()
	if old != nil {
		old.cancel()
	}
	for _, c := range doomed {
		c.Close()
	}
	return true
}

func (g *Guard) current() (*generation, error) {
	if g == nil {
		return nil, ErrDown
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.gen == nil {
		return nil, ErrDown
	}
	return g.gen, nil
}

// track registers c under gen; if gen has ended meanwhile, c is closed, so a
// socket that raced the kill switch never survives it.
func (g *Guard) track(gen *generation, c io.Closer) error {
	g.mu.Lock()
	if g.gen != gen || gen.open == nil {
		g.mu.Unlock()
		c.Close()
		return ErrDown
	}
	gen.open[c] = struct{}{}
	g.mu.Unlock()
	return nil
}

func (g *Guard) untrack(gen *generation, c io.Closer) {
	g.mu.Lock()
	if gen.open != nil {
		delete(gen.open, c)
	}
	g.mu.Unlock()
}

// join returns ctx cancelled also when gen ends, so dials in flight stop.
func (gen *generation) join(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(gen.ctx, cancel)
	return ctx, func() { stop(); cancel() }
}

// local returns the binding's address and interface index for one family.
func (gen *generation) local(v6 bool) (netip.Addr, uint32, error) {
	a, idx := gen.b.V4, gen.b.Index4
	if v6 {
		a, idx = gen.b.V6, gen.b.Index6
	}
	if !a.IsValid() {
		return netip.Addr{}, 0, ErrFamilyOff
	}
	return a, idx, nil
}
