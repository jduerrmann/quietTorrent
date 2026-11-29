//go:build windows && seedertest

package seedertest

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
)

// announce is what a client reported in one announce request.
type announce struct {
	Proto      string // "http" or "udp"
	Event      string // "", "started", "completed", "stopped"
	Uploaded   int64
	Downloaded int64
	Left       int64
	PeerID     [20]byte
	UserAgent  string // HTTP User-Agent header; empty for UDP
}

// trackerHit is one contact with a test tracker.
type trackerHit struct {
	Proto    string // "http" or "udp"
	Kind     string // "tcp-accept", "announce", "scrape", "udp-connect", "other"
	Detail   string // for "other": short reason, never peer addresses
	At       time.Time
	Announce *announce // set when Kind == "announce"
}

type trackerOpts struct {
	InfoHash [20]byte
	// Peers are returned on every valid announce. IPv6 entries go only into
	// the HTTP compact `peers6` list, because the UDP response is IPv4-only.
	Peers []netip.AddrPort
}

// testTrackers is an HTTP and a UDP tracker on loopback.
type testTrackers struct {
	HTTP, UDP netip.AddrPort

	o        trackerOpts
	srv      *http.Server
	udpConn  *net.UDPConn
	wg       sync.WaitGroup
	closeOne sync.Once

	mu      sync.Mutex
	hits    []trackerHit
	connIDs map[uint64]struct{}
}

const (
	udpProtocolID = 0x41727101980
	trackerWait   = 1800
)

func startTrackers(t testing.TB, o trackerOpts) *testTrackers {
	t.Helper()
	tr := &testTrackers{o: o, connIDs: map[uint64]struct{}{}}

	hl, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("http tracker listen: %v", err)
	}
	uc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		hl.Close()
		t.Fatalf("udp tracker listen: %v", err)
	}
	tr.udpConn = uc
	tr.HTTP = hl.Addr().(*net.TCPAddr).AddrPort()
	tr.UDP = uc.LocalAddr().(*net.UDPAddr).AddrPort()

	mux := http.NewServeMux()
	mux.HandleFunc("/", tr.handleHTTP)
	tr.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ConnState: func(_ net.Conn, s http.ConnState) {
			if s == http.StateNew {
				tr.record(trackerHit{Proto: "http", Kind: "tcp-accept"})
			}
		},
	}
	tr.wg.Add(2)
	go func() { defer tr.wg.Done(); _ = tr.srv.Serve(hl) }()
	go func() { defer tr.wg.Done(); tr.serveUDP() }()
	t.Cleanup(tr.Close)
	return tr
}

// Hits returns a copy of all recorded contacts in arrival order.
func (tr *testTrackers) Hits() []trackerHit {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]trackerHit(nil), tr.hits...)
}

// Close stops both trackers and closes open HTTP connections; it is idempotent.
func (tr *testTrackers) Close() {
	tr.closeOne.Do(func() {
		_ = tr.srv.Close()
		_ = tr.udpConn.Close()
		tr.wg.Wait()
	})
}

func (tr *testTrackers) record(h trackerHit) {
	h.At = time.Now()
	tr.mu.Lock()
	tr.hits = append(tr.hits, h)
	tr.mu.Unlock()
}

func (tr *testTrackers) other(proto, detail string) {
	tr.record(trackerHit{Proto: proto, Kind: "other", Detail: detail})
}

// compactPeers encodes the peers of one address family in BEP 23 compact form.
func (tr *testTrackers) compactPeers(v6 bool) []byte {
	var b []byte
	for _, ap := range tr.o.Peers {
		a := ap.Addr().Unmap()
		if a.Is6() != v6 {
			continue
		}
		b = append(b, a.AsSlice()...)
		b = binary.BigEndian.AppendUint16(b, ap.Port())
	}
	return b
}

func failure(w http.ResponseWriter, reason string) {
	body, _ := bencode.Marshal(map[string]any{"failure reason": reason})
	_, _ = w.Write(body)
}

func (tr *testTrackers) handleHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/announce":
		tr.httpAnnounce(w, r)
	case "/scrape":
		tr.record(trackerHit{Proto: "http", Kind: "scrape"})
		body, _ := bencode.Marshal(map[string]any{"files": map[string]any{}})
		_, _ = w.Write(body)
	default:
		tr.other("http", "wrong path")
		failure(w, "unknown path")
	}
}

func (tr *testTrackers) httpAnnounce(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		tr.other("http", "malformed query")
		failure(w, "malformed query")
		return
	}
	ih, pid := q.Get("info_hash"), q.Get("peer_id")
	if len(ih) != 20 || len(pid) != 20 {
		tr.other("http", "missing fields")
		failure(w, "missing fields")
		return
	}
	if ih != string(tr.o.InfoHash[:]) {
		tr.other("http", "wrong info hash")
		failure(w, "unknown torrent")
		return
	}
	a := &announce{Proto: "http", Event: q.Get("event"), UserAgent: r.UserAgent()}
	copy(a.PeerID[:], pid)
	a.Uploaded = queryInt(q, "uploaded")
	a.Downloaded = queryInt(q, "downloaded")
	a.Left = queryInt(q, "left")
	tr.record(trackerHit{Proto: "http", Kind: "announce", Announce: a})

	body, _ := bencode.Marshal(map[string]any{
		"interval":     trackerWait,
		"min interval": trackerWait,
		"complete":     1,
		"incomplete":   0,
		"peers":        tr.compactPeers(false),
		"peers6":       tr.compactPeers(true),
	})
	_, _ = w.Write(body)
}

// queryInt returns -1 for a missing or non-numeric field, so a client that
// omits uploaded never counts as reporting uploaded=0.
func queryInt(q url.Values, key string) int64 {
	v := q.Get(key)
	if v == "" {
		return -1
	}
	var n int64
	for _, c := range v {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int64(c-'0')
	}
	return n
}

func (tr *testTrackers) serveUDP() {
	buf := make([]byte, 2048)
	for {
		n, from, err := tr.udpConn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if resp := tr.handleUDP(buf[:n]); resp != nil {
			_, _ = tr.udpConn.WriteToUDPAddrPort(resp, from)
		}
	}
}

// handleUDP parses one BEP 15 datagram and returns the reply, or nil.
func (tr *testTrackers) handleUDP(p []byte) []byte {
	if len(p) < 16 {
		tr.other("udp", "malformed")
		return nil
	}
	connID := binary.BigEndian.Uint64(p[0:8])
	action := binary.BigEndian.Uint32(p[8:12])
	tid := binary.BigEndian.Uint32(p[12:16])

	if action == 0 {
		if len(p) != 16 || connID != udpProtocolID {
			tr.other("udp", "malformed")
			return nil
		}
		return tr.udpConnect(tid)
	}
	tr.mu.Lock()
	_, known := tr.connIDs[connID]
	tr.mu.Unlock()
	if !known {
		tr.other("udp", "bad connection id")
		return nil
	}
	switch action {
	case 1:
		return tr.udpAnnounce(p, tid)
	case 2:
		tr.record(trackerHit{Proto: "udp", Kind: "scrape"})
		return binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 2), tid)
	}
	tr.other("udp", "unknown action")
	return nil
}

func (tr *testTrackers) udpConnect(tid uint32) []byte {
	var id [8]byte
	_, _ = io.ReadFull(rand.Reader, id[:])
	cid := binary.BigEndian.Uint64(id[:])
	tr.mu.Lock()
	tr.connIDs[cid] = struct{}{}
	tr.mu.Unlock()
	tr.record(trackerHit{Proto: "udp", Kind: "udp-connect"})

	resp := binary.BigEndian.AppendUint32(nil, 0)
	resp = binary.BigEndian.AppendUint32(resp, tid)
	return binary.BigEndian.AppendUint64(resp, cid)
}

func (tr *testTrackers) udpAnnounce(p []byte, tid uint32) []byte {
	if len(p) < 98 {
		tr.other("udp", "malformed")
		return nil
	}
	if string(p[16:36]) != string(tr.o.InfoHash[:]) {
		tr.other("udp", "wrong info hash")
		return nil
	}
	ev := binary.BigEndian.Uint32(p[80:84])
	if ev > 3 {
		tr.other("udp", "unknown event")
		return nil
	}
	a := &announce{
		Proto:      "udp",
		Downloaded: int64(binary.BigEndian.Uint64(p[56:64])),
		Left:       int64(binary.BigEndian.Uint64(p[64:72])),
		Uploaded:   int64(binary.BigEndian.Uint64(p[72:80])),
		Event:      []string{"", "completed", "started", "stopped"}[ev],
	}
	copy(a.PeerID[:], p[36:56])
	tr.record(trackerHit{Proto: "udp", Kind: "announce", Announce: a})

	resp := binary.BigEndian.AppendUint32(nil, 1)
	resp = binary.BigEndian.AppendUint32(resp, tid)
	resp = binary.BigEndian.AppendUint32(resp, trackerWait)
	resp = binary.BigEndian.AppendUint32(resp, 0) // leechers
	resp = binary.BigEndian.AppendUint32(resp, 1) // seeders
	return append(resp, tr.compactPeers(false)...)
}
