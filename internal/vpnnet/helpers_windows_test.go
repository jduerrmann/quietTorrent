package vpnnet

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/jduerrmann/quietTorrent/internal/sockets"
)

// The tests play VPN with the loopback adapter: 127.0.0.2 and ::1 stand in
// for the tunnel's addresses and a fake DNS server answers on 127.0.0.1, so
// nothing leaves the machine (AGENTS.md rule 6).

// processGuard receives every lookup of the test process. It is installed
// once and never restored, like the app does ([[process-wide-resolver]]).
var processGuard = New()

func TestMain(m *testing.M) {
	InstallDefaultResolver(processGuard)
	os.Exit(m.Run())
}

const waitLimit = 5 * time.Second

func loopbackIndex(t *testing.T) uint32 {
	t.Helper()
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagLoopback != 0 {
			return uint32(ifc.Index)
		}
	}
	t.Fatal("no loopback interface")
	return 0
}

// testGuard is a guard that may reach loopback and asks DNS on dnsPort.
func testGuard(dnsPort uint16) *Guard {
	g := New()
	g.reach = func(netip.Addr) bool { return true }
	g.dnsPort = dnsPort
	return g
}

func loopBinding(t *testing.T, v4 string) Binding {
	idx := loopbackIndex(t)
	return Binding{Index4: idx, Index6: idx, V4: netip.MustParseAddr(v4), DNS: addrs("127.0.0.1")}
}

// echoServer answers every TCP connection by echoing what it reads.
func echoServer(t *testing.T, network, addr string) netip.AddrPort {
	t.Helper()
	ln, err := net.Listen(network, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	return netip.MustParseAddrPort(ln.Addr().String())
}

func echoes(t *testing.T, c net.Conn) {
	t.Helper()
	c.SetDeadline(time.Now().Add(waitLimit))
	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("echo = %q, %v", buf, err)
	}
}

type dnsQuery struct {
	name string
	from netip.AddrPort
}

// fakeDNS answers A queries with 127.0.0.1 and AAAA queries with nothing.
func fakeDNS(t *testing.T) (uint16, <-chan dnsQuery) {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	seen := make(chan dnsQuery, 64)
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			name, qend, qtype, ok := parseQuestion(buf[:n])
			if !ok {
				continue
			}
			select {
			case seen <- dnsQuery{name, netip.MustParseAddrPort(from.String())}:
			default:
			}
			resp := append([]byte{buf[0], buf[1], 0x81, 0x80, 0, 1, 0, 0, 0, 0, 0, 0}, buf[12:qend]...)
			if qtype == 1 {
				resp[7] = 1
				resp = append(resp, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
			}
			pc.WriteTo(resp, from)
		}
	}()
	return uint16(pc.LocalAddr().(*net.UDPAddr).Port), seen
}

// parseQuestion reads the single question of a DNS query (RFC 1035 §4.1.2).
func parseQuestion(b []byte) (name string, end int, qtype uint16, ok bool) {
	if len(b) < 12 || binary.BigEndian.Uint16(b[4:]) != 1 {
		return "", 0, 0, false
	}
	var labels []string
	i := 12
	for i < len(b) && b[i] != 0 {
		l := int(b[i])
		if l > 63 || i+1+l > len(b) {
			return "", 0, 0, false
		}
		labels = append(labels, string(b[i+1:i+1+l]))
		i += 1 + l
	}
	if i+5 > len(b) {
		return "", 0, 0, false
	}
	return strings.Join(labels, "."), i + 5, binary.BigEndian.Uint16(b[i+1:]), true
}

func sockopt(t *testing.T, c syscall.Conn, level, opt int) int {
	t.Helper()
	rc, err := c.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var v int
	var serr error
	if err := rc.Control(func(fd uintptr) { v, serr = windows.GetsockoptInt(windows.Handle(fd), level, opt) }); err != nil {
		t.Fatal(err)
	}
	if serr != nil {
		t.Fatal(serr)
	}
	return v
}

func ownSockets(t *testing.T) map[sockets.Socket]bool {
	t.Helper()
	ss, err := sockets.ForProcess(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	out := map[sockets.Socket]bool{}
	for _, s := range ss {
		out[s] = true
	}
	return out
}

// failsFrom checks that err comes from want; Go's resolver flattens the dial
// error into the DNSError text, so a lookup that went elsewhere would show.
func failsFrom(t *testing.T, what string, err, want error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want.Error()) {
		t.Errorf("%s: %v, want an error from %q", what, err, want)
	}
}
