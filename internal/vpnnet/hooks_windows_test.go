package vpnnet

import (
	"context"
	"errors"
	"net"
	"os"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/anacrolix/torrent"
)

// The guard's methods fit the hooks package 06 wires into the library
// ([[02-fork-gate]] Results); this fails to compile if a signature drifts.
var _ torrent.Dialer = PeerDialer{}

func TestGuardFitsTheLibraryHooks(t *testing.T) {
	var g *Guard // nil: the hooks must refuse, not fall back
	cfg := torrent.NewDefaultClientConfig()
	cfg.TrackerDialContext = g.DialContext
	cfg.HTTPDialContext = g.DialContext
	cfg.TrackerListenPacket = g.ListenPacket
	if _, err := cfg.TrackerDialContext(context.Background(), "tcp", "192.0.2.1:80"); !errors.Is(err, ErrDown) {
		t.Errorf("TrackerDialContext on a nil guard: %v", err)
	}
	if _, err := cfg.TrackerListenPacket("udp4", ":0"); !errors.Is(err, ErrDown) {
		t.Errorf("TrackerListenPacket on a nil guard: %v", err)
	}
}

// TestEveryResolverUsesGoDNS checks the go.mod line `godebug netdns=go`: a
// resolver built without PreferGo, as a dependency might, must still call
// its Dial instead of asking Windows DNS out of process.
func TestEveryResolverUsesGoDNS(t *testing.T) {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("no build info")
	}
	var def string
	for _, s := range bi.Settings {
		if s.Key == "DefaultGODEBUG" {
			def = s.Value
		}
	}
	// Both are checked first so the lookup below can never reach Windows DNS.
	if !strings.Contains(","+def+",", ",netdns=go,") {
		t.Fatalf("DefaultGODEBUG = %q, want netdns=go from go.mod", def)
	}
	if strings.Contains(os.Getenv("GODEBUG"), "netdns") {
		t.Skip("GODEBUG in the environment overrides netdns")
	}
	var dialed atomic.Bool
	r := &net.Resolver{Dial: func(context.Context, string, string) (net.Conn, error) {
		dialed.Store(true)
		return nil, errRefused
	}}
	if _, err := r.LookupNetIP(context.Background(), "ip", "foreign-resolver.invalid"); err == nil {
		t.Error("lookup succeeded")
	}
	if !dialed.Load() {
		t.Error("a resolver without PreferGo bypassed its Dial")
	}
}

var errRefused = errors.New("refused by test")
