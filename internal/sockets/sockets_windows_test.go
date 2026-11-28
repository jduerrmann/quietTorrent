package sockets

import (
	"net"
	"net/netip"
	"os"
	"testing"
)

const tcpStateEstablished = 5 // MIB_TCP_STATE_ESTAB

// Loopback only: this test never leaves the machine. It checks every field
// against the real OS tables, so a wrong row offset cannot pass unnoticed.
func TestForProcessListsOwnLoopbackSockets(t *testing.T) {
	pid := uint32(os.Getpid())
	want := []Socket{}

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	want = append(want, Socket{
		Proto:  "tcp4",
		Local:  conn.LocalAddr().(*net.TCPAddr).AddrPort(),
		Remote: conn.RemoteAddr().(*net.TCPAddr).AddrPort(),
		State:  tcpStateEstablished,
		PID:    pid,
	})

	if ln6, err := net.Listen("tcp6", "[::1]:0"); err == nil {
		defer ln6.Close()
		c6, err := net.Dial("tcp6", ln6.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c6.Close()
		want = append(want, Socket{
			Proto:  "tcp6",
			Local:  c6.LocalAddr().(*net.TCPAddr).AddrPort(),
			Remote: c6.RemoteAddr().(*net.TCPAddr).AddrPort(),
			State:  tcpStateEstablished,
			PID:    pid,
		})
		u6, err := net.ListenPacket("udp6", "[::1]:0")
		if err != nil {
			t.Fatal(err)
		}
		defer u6.Close()
		want = append(want, Socket{Proto: "udp6", Local: u6.LocalAddr().(*net.UDPAddr).AddrPort(), PID: pid})
	}

	u4, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer u4.Close()
	want = append(want, Socket{Proto: "udp4", Local: u4.LocalAddr().(*net.UDPAddr).AddrPort(), PID: pid})

	got, err := ForProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range want {
		if !contains(got, w) {
			t.Errorf("missing %+v in %+v", w, got)
		}
	}
	for _, s := range got {
		if s.PID != pid {
			t.Errorf("socket of another process: %+v", s)
		}
	}
}

func contains(ss []Socket, want Socket) bool {
	for _, s := range ss {
		if s.Proto == want.Proto && same(s.Local, want.Local) && same(s.Remote, want.Remote) &&
			s.State == want.State && s.PID == want.PID {
			return true
		}
	}
	return false
}

// same ignores the 4-in-6 form Go's net package may report for IPv4 addresses.
func same(a, b netip.AddrPort) bool {
	return a.Addr().Unmap() == b.Addr().Unmap() && a.Port() == b.Port()
}
