//go:build windows

package forkgate

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/jduerrmann/quietTorrent/internal/sockets"
)

// Every name and address below is reserved (RFC 2606, RFC 5737) and every
// recorder refuses. Limits: a path the recorders miss would still send a real
// DNS query or SYN, and the socket list samples every 100 ms and cannot see
// lookups the Windows DNS service makes for us.
const (
	httpTracker  = "http://tracker.invalid/announce"
	udpTracker   = "udp://udp-tracker.invalid:6969/announce"
	udpTrackerIP = "udp://192.0.2.2:6969/announce" // an IP literal skips DNS and reaches ListenPacket
	webSeed      = "http://seed.invalid/files/"
	peerAddr     = "192.0.2.1:6881"
)

var errRefused = errors.New("forkgate: refused by recorder")

// dnsRec receives every lookup of the process. The resolver is set once and
// never restored, so no goroutine that outlives a test can reach Windows DNS.
var dnsRec = &recorder{events: map[string]int{}}

func TestMain(m *testing.M) {
	net.DefaultResolver.PreferGo = true
	net.DefaultResolver.Dial = func(_ context.Context, network, _ string) (net.Conn, error) {
		dnsRec.add("dns " + network) // the server address is the machine's DNS; never logged
		return nil, errRefused
	}
	os.Exit(m.Run())
}

type recorder struct {
	mu     sync.Mutex
	events map[string]int
}

func (r *recorder) add(kind string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events[kind]++
}

func (r *recorder) seen() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]int{}
	for k, v := range r.events {
		out[k] = v
	}
	return out
}

func (r *recorder) dialContext(kind string) func(context.Context, string, string) (net.Conn, error) {
	return func(_ context.Context, _, addr string) (net.Conn, error) {
		r.add(kind + " " + addr)
		return nil, errRefused
	}
}

type peerDialer struct{ r *recorder }

func (d peerDialer) Dial(_ context.Context, addr string) (net.Conn, error) {
	d.r.add("peer " + addr)
	return nil, errRefused
}

func (peerDialer) DialerNetwork() string { return "tcp4" }

// TestEveryNetworkPathGoesThroughInjectedFunctions is the dialer half of the
// fork gate: with the built-in sockets, DHT, uTP, PEX, port mapping, LSD and
// WebTorrent off, every tracker, web seed, peer and DNS path must reach a
// recorder, and Windows must report no socket for this process.
func TestEveryNetworkPathGoesThroughInjectedFunctions(t *testing.T) {
	rec := &recorder{events: map[string]int{}}

	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = t.TempDir()
	cfg.NoDHT = true
	cfg.DisableUTP = true
	cfg.DisableTCP = true
	cfg.DisablePEX = true
	cfg.DisableWebtorrent = true
	cfg.NoDefaultPortForwarding = true
	cfg.LocalServiceDiscovery = nil
	cfg.AcceptPeerConnections = false
	cfg.NoUpload = true
	cfg.Seed = false
	cfg.HeaderObfuscationPolicy = torrent.HeaderObfuscationPolicy{RequirePreferred: true, Preferred: false}
	cfg.TrackerDialContext = rec.dialContext("tracker-http")
	cfg.HTTPDialContext = rec.dialContext("http")
	cfg.TrackerListenPacket = func(network, _ string) (net.PacketConn, error) {
		rec.add("tracker-udp-listen " + network)
		return nil, errRefused
	}

	before := ownSockets(t)
	cl, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	cl.AddDialer(peerDialer{rec})

	tor, err := cl.AddTorrent(generatedTorrent(t))
	if err != nil {
		t.Fatal(err)
	}
	tor.DownloadAll()
	peer, err := net.ResolveTCPAddr("tcp4", peerAddr) // an IP literal: no lookup
	if err != nil {
		t.Fatal(err)
	}
	tor.AddPeers([]torrent.PeerInfo{{Addr: peer}})

	want := []string{
		"tracker-http tracker.invalid:80",
		"dns udp",
		"http seed.invalid:80",
		"peer " + peerAddr,
		"tracker-udp-listen udp4",
	}
	seenAll := func() bool {
		seen := rec.seen()
		for k, v := range dnsRec.seen() {
			seen[k] += v
		}
		for _, w := range want {
			if seen[w] == 0 {
				return false
			}
		}
		return true
	}
	// Sample sockets until every path has shown up, then one more second,
	// a fixed wait only to show that no socket appears afterwards.
	var extra []sockets.Socket
	deadline := time.Now().Add(20 * time.Second)
	for !seenAll() && time.Now().Before(deadline) {
		extra = append(extra, newSockets(before, ownSockets(t))...)
		time.Sleep(100 * time.Millisecond)
	}
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		extra = append(extra, newSockets(before, ownSockets(t))...)
	}

	seen := rec.seen()
	for k, v := range dnsRec.seen() {
		seen[k] += v
	}
	t.Logf("recorded: %v", sortedKeys(seen))
	if len(extra) > 0 {
		t.Errorf("sockets outside the recorders: %+v", extra)
	}
	for _, w := range want {
		if seen[w] == 0 {
			t.Errorf("path %q never reached its recorder", w)
		}
	}
}

// TestSocketListSeesABuiltInListener is the control: with TCP left on and
// bound to loopback, the socket list must see the library's own listener,
// so the empty list above means something.
func TestSocketListSeesABuiltInListener(t *testing.T) {
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = t.TempDir()
	cfg.NoDHT = true
	cfg.DisableUTP = true
	cfg.DisablePEX = true
	cfg.DisableWebtorrent = true
	cfg.NoDefaultPortForwarding = true
	cfg.DisableIPv6 = true
	cfg.ListenPort = 0
	cfg.ListenHost = func(string) string { return "127.0.0.1" }
	// The fork refuses to start without its network hooks (package 04).
	rec := &recorder{events: map[string]int{}}
	cfg.TrackerDialContext = rec.dialContext("tracker-http")
	cfg.HTTPDialContext = rec.dialContext("http")
	cfg.TrackerListenPacket = func(string, string) (net.PacketConn, error) { return nil, errRefused }

	before := ownSockets(t)
	cl, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	extra := newSockets(before, ownSockets(t))
	for _, s := range extra {
		if s.Proto == "tcp4" && s.Local.Port() == uint16(cl.LocalPort()) {
			return
		}
	}
	t.Fatalf("listener on port %d not in socket list %+v", cl.LocalPort(), extra)
}

func generatedTorrent(t *testing.T) *metainfo.MetaInfo {
	dir := t.TempDir()
	path := filepath.Join(dir, "gate-sample.bin")
	data := make([]byte, 1<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	info := metainfo.Info{PieceLength: 256 << 10}
	if err := info.BuildFromFilePath(path); err != nil {
		t.Fatal(err)
	}
	ib, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	return &metainfo.MetaInfo{
		InfoBytes:    ib,
		AnnounceList: [][]string{{httpTracker}, {udpTracker}, {udpTrackerIP}},
		UrlList:      []string{webSeed},
	}
}

func ownSockets(t *testing.T) []sockets.Socket {
	ss, err := sockets.ForProcess(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	return ss
}

func newSockets(before, now []sockets.Socket) []sockets.Socket {
	known := map[sockets.Socket]bool{}
	for _, s := range before {
		known[s] = true
	}
	var out []sockets.Socket
	for _, s := range now {
		if !known[s] {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}
