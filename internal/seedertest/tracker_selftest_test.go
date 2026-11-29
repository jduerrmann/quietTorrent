//go:build windows && seedertest

package seedertest

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
)

// httpReply is the tracker answer as the self-test decodes it.
type httpReply struct {
	Interval int    `bencode:"interval"`
	Peers    string `bencode:"peers"`
	Peers6   string `bencode:"peers6"`
	Failure  string `bencode:"failure reason"`
}

func httpGet(t *testing.T, rawURL string) httpReply {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", selfUA)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("http get: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var rep httpReply
	if err := bencode.Unmarshal(body, &rep); err != nil {
		t.Fatalf("decode reply: %v", err)
	}
	return rep
}

func udpExchange(t *testing.T, c *net.UDPConn, req []byte) []byte {
	t.Helper()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(req); err != nil {
		t.Fatalf("udp write: %v", err)
	}
	buf := make([]byte, 2048)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("udp read: %v", err)
	}
	return buf[:n]
}

const (
	selfPeerID = "-ZZ0001-abcdefghijkl"
	selfUA     = "selftest/1.0"
)

var selfInfoHash = [20]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}

// selfHTTP sends a valid announce, one with a wrong info hash, and a scrape.
func selfHTTP(t *testing.T, tr *testTrackers) (compactV4 string) {
	t.Helper()
	base := "http://" + tr.HTTP.String()
	esc := url.QueryEscape
	rep := httpGet(t, base+"/announce?info_hash="+esc(string(selfInfoHash[:]))+"&peer_id="+esc(selfPeerID)+
		"&uploaded=0&downloaded=5&left=7&event=started")
	if rep.Interval != trackerWait || len(rep.Peers) != 6 || len(rep.Peers6) != 18 {
		t.Fatalf("http reply: interval=%d peers=%d peers6=%d", rep.Interval, len(rep.Peers), len(rep.Peers6))
	}
	if rep.Peers != string([]byte{192, 0, 2, 7, 0x1a, 0xe1}) {
		t.Errorf("http compact peer = %x", rep.Peers)
	}
	if bad := httpGet(t, base+"/announce?info_hash="+esc(string(make([]byte, 20)))+"&peer_id="+esc(selfPeerID)); bad.Failure == "" {
		t.Error("wrong info hash got no failure reason")
	}
	httpGet(t, base+"/scrape?info_hash="+esc(string(selfInfoHash[:])))
	return rep.Peers
}

// selfUDP connects, announces with event=stopped, then sends an unknown connection id.
func selfUDP(t *testing.T, tr *testTrackers, wantPeers string) {
	t.Helper()
	c, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(tr.UDP))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	conn := binary.BigEndian.AppendUint64(nil, udpProtocolID)
	conn = binary.BigEndian.AppendUint32(conn, 0)
	conn = binary.BigEndian.AppendUint32(conn, 0xaabbccdd)
	rc := udpExchange(t, c, conn)
	if len(rc) != 16 || binary.BigEndian.Uint32(rc[0:4]) != 0 || binary.BigEndian.Uint32(rc[4:8]) != 0xaabbccdd {
		t.Fatalf("connect reply = %x", rc)
	}
	req := append(append([]byte(nil), rc[8:16]...), 0, 0, 0, 1, 0, 0, 0, 9)
	req = append(req, selfInfoHash[:]...)
	req = append(req, selfPeerID...)
	req = binary.BigEndian.AppendUint64(req, 11) // downloaded
	req = binary.BigEndian.AppendUint64(req, 0)  // left
	req = binary.BigEndian.AppendUint64(req, 0)  // uploaded
	req = binary.BigEndian.AppendUint32(req, 3)  // event stopped
	req = append(req, make([]byte, 14)...)       // ip, key, num_want, port
	ra := udpExchange(t, c, req)
	if len(ra) != 26 || binary.BigEndian.Uint32(ra[0:4]) != 1 || binary.BigEndian.Uint32(ra[4:8]) != 9 ||
		binary.BigEndian.Uint32(ra[8:12]) != trackerWait || string(ra[20:]) != wantPeers {
		t.Fatalf("udp announce reply = %x", ra)
	}
	bad := append([]byte{9, 9, 9, 9, 9, 9, 9, 9}, req[8:]...)
	_, _ = c.Write(bad) // no reply is expected for an unknown connection id
}

func checkSelfHits(t *testing.T, tr *testTrackers) {
	t.Helper()
	byKind := map[string][]trackerHit{}
	for _, h := range tr.Hits() {
		byKind[h.Proto+"/"+h.Kind] = append(byKind[h.Proto+"/"+h.Kind], h)
	}
	want := []struct{ key, detail string }{
		{"http/announce", ""}, {"http/other", "wrong info hash"}, {"http/scrape", ""},
		{"udp/udp-connect", ""}, {"udp/announce", ""}, {"udp/other", "bad connection id"},
	}
	for _, w := range want {
		hs := byKind[w.key]
		if len(hs) != 1 || hs[0].Detail != w.detail || hs[0].At.IsZero() {
			t.Errorf("%s: hits = %+v", w.key, hs)
		}
	}
	if len(byKind["http/tcp-accept"]) < 1 {
		t.Error("no tcp-accept recorded")
	}
	ha, ua := byKind["http/announce"][0].Announce, byKind["udp/announce"][0].Announce
	if ha.Event != "started" || ha.Downloaded != 5 || ha.Left != 7 || ha.Uploaded != 0 ||
		ha.UserAgent != selfUA || string(ha.PeerID[:]) != selfPeerID {
		t.Errorf("http announce = %+v", ha)
	}
	if ua.Event != "stopped" || ua.Downloaded != 11 || ua.Left != 0 || ua.Uploaded != 0 ||
		ua.UserAgent != "" || string(ua.PeerID[:]) != selfPeerID {
		t.Errorf("udp announce = %+v", ua)
	}
}

func TestTestTrackersRecordAnnounces(t *testing.T) {
	peers := []netip.AddrPort{netip.MustParseAddrPort("192.0.2.7:6881"), netip.MustParseAddrPort("[2001:db8::7]:6882")}
	tr := startTrackers(t, trackerOpts{InfoHash: selfInfoHash, Peers: peers})
	v4 := selfHTTP(t, tr)
	selfUDP(t, tr, v4)
	waitForUDPOther(t, tr) // the datagram without reply is the last contact
	checkSelfHits(t, tr)
	tr.Close()
	tr.Close() // idempotent
}

// waitForUDPOther polls until the unknown-connection-id datagram is recorded,
// since the UDP side is asynchronous to the client's last write.
func waitForUDPOther(t *testing.T, tr *testTrackers) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, h := range tr.Hits() {
			if h.Proto == "udp" && h.Kind == "other" {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("udp datagram with unknown connection id was not recorded")
		}
		time.Sleep(time.Millisecond)
	}
}
