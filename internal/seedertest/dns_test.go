//go:build windows && seedertest

package seedertest

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// trackerHost is the only name the test DNS knows (RFC 6761 reserves .test);
// it resolves to loopback, where both test trackers listen.
const trackerHost = "tracker.test"

type lookup struct {
	At    time.Time
	Name  string
	Type  uint16
	Known bool
}

// dnsLog receives every lookup of the process. The resolver is set once in
// TestMain and never restored, so no goroutine that outlives a scenario can
// reach the Windows resolver.
var dnsLog struct {
	sync.Mutex
	items []lookup
}

func lookupsSince(t0 time.Time) []lookup {
	dnsLog.Lock()
	defer dnsLog.Unlock()
	var out []lookup
	for _, l := range dnsLog.items {
		if !l.At.Before(t0) {
			out = append(out, l)
		}
	}
	return out
}

// dnsDown makes the test DNS refuse, as the VPN's DNS server is unreachable
// once the adapter is gone.
var dnsDown struct {
	sync.Mutex
	down bool
}

func setDNSDown(v bool) {
	dnsDown.Lock()
	dnsDown.down = v
	dnsDown.Unlock()
}

var errVPNDown = errors.New("seedertest: VPN adapter gone")

func TestMain(m *testing.M) {
	net.DefaultResolver.PreferGo = true
	net.DefaultResolver.Dial = func(_ context.Context, _, _ string) (net.Conn, error) {
		// The server address Go passes is the machine's DNS server; it is
		// ignored, like the VPN-bound resolver of process-wide-resolver does.
		dnsDown.Lock()
		down := dnsDown.down
		dnsDown.Unlock()
		if down {
			return nil, errVPNDown
		}
		client, server := net.Pipe()
		go serveDNS(server)
		return client, nil
	}
	os.Exit(m.Run())
}

// serveDNS answers queries in the stream format Go uses for a conn that is
// not a PacketConn (2-byte length prefix, RFC 1035 §4.2.2).
func serveDNS(c net.Conn) {
	defer c.Close()
	for {
		var lb [2]byte
		if _, err := io.ReadFull(c, lb[:]); err != nil {
			return
		}
		q := make([]byte, binary.BigEndian.Uint16(lb[:]))
		if _, err := io.ReadFull(c, q); err != nil {
			return
		}
		resp := answerDNS(q)
		if resp == nil {
			return
		}
		binary.BigEndian.PutUint16(lb[:], uint16(len(resp)))
		if _, err := c.Write(append(lb[:], resp...)); err != nil {
			return
		}
	}
}

const (
	dnsTypeA = 1
	dnsHdr   = 12
)

// answerDNS answers A for trackerHost with 127.0.0.1, any other type for it
// with no records, and every other name with NXDOMAIN.
func answerDNS(q []byte) []byte {
	name, end, ok := parseQName(q)
	if !ok || end+4 > len(q) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(q[end:])
	known := strings.EqualFold(strings.TrimSuffix(name, "."), trackerHost)
	dnsLog.Lock()
	dnsLog.items = append(dnsLog.items, lookup{At: time.Now(), Name: name, Type: qtype, Known: known})
	dnsLog.Unlock()

	resp := append([]byte{}, q[:end+4]...)  // header and the one question
	binary.BigEndian.PutUint16(resp[4:], 1) // QDCOUNT
	binary.BigEndian.PutUint16(resp[8:], 0) // NSCOUNT
	binary.BigEndian.PutUint16(resp[10:], 0)
	flags := uint16(0x8180) // response, recursion desired and available
	var answers uint16
	switch {
	case !known:
		flags |= 3 // NXDOMAIN
	case qtype == dnsTypeA:
		answers = 1
		resp = append(resp, 0xc0, dnsHdr) // pointer to the question name
		resp = binary.BigEndian.AppendUint16(resp, dnsTypeA)
		resp = binary.BigEndian.AppendUint16(resp, 1) // class IN
		resp = binary.BigEndian.AppendUint32(resp, 60)
		resp = binary.BigEndian.AppendUint16(resp, 4)
		resp = append(resp, 127, 0, 0, 1)
	}
	binary.BigEndian.PutUint16(resp[2:], flags)
	binary.BigEndian.PutUint16(resp[6:], answers)
	return resp
}

func parseQName(q []byte) (string, int, bool) {
	if len(q) < dnsHdr+1 {
		return "", 0, false
	}
	var labels []string
	i := dnsHdr
	for i < len(q) {
		n := int(q[i])
		if n == 0 {
			return strings.Join(labels, ".") + ".", i + 1, true
		}
		if n > 63 || i+1+n > len(q) {
			return "", 0, false
		}
		labels = append(labels, string(q[i+1:i+1+n]))
		i += 1 + n
	}
	return "", 0, false
}

func TestTestDNSAnswersOnlyTheTrackerName(t *testing.T) {
	t0 := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", trackerHost)
	if err != nil || len(ips) != 1 || ips[0].String() != "127.0.0.1" {
		t.Fatalf("lookup %s: %v %v", trackerHost, ips, err)
	}
	if _, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", "other.test"); err == nil {
		t.Fatal("other.test resolved")
	}
	var unknown int
	for _, l := range lookupsSince(t0) {
		if !l.Known {
			unknown++
		}
	}
	if unknown == 0 {
		t.Fatal("lookup of other.test not recorded")
	}
}
