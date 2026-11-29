//go:build windows

package seedertest

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func checkUploadedZero(t *testing.T, m *mainRun) {
	seen := map[string]bool{}
	for _, h := range m.hits {
		if h.Announce == nil {
			continue
		}
		seen[h.Proto] = true
		if h.Announce.Uploaded != 0 {
			t.Errorf("%s announce (event %q) with uploaded=%d", h.Proto, h.Announce.Event, h.Announce.Uploaded)
		}
	}
	for _, p := range []string{"http", "udp"} {
		if !seen[p] {
			t.Errorf("no %s announce recorded", p)
		}
	}
}

// firstStopped is the index in m.hits of each tracker's first stopped
// announce; order, not time, because the clock is coarse.
func firstStopped(m *mainRun) map[string]int {
	out := map[string]int{}
	for i, h := range m.hits {
		if h.Announce != nil && h.Announce.Event == "stopped" {
			if _, ok := out[h.Proto]; !ok {
				out[h.Proto] = i
			}
		}
	}
	return out
}

// checkStopped wants stopped after completion and before the test closed
// the client: leaving is the client's own act, not a side effect of Close.
// The seeder's last block bounds completion from below, because the test
// notices completion a little after the client does.
func checkStopped(t *testing.T, m *mainRun) {
	st := firstStopped(m)
	for _, p := range []string{"http", "udp"} {
		i, ok := st[p]
		switch {
		case !ok:
			t.Errorf("%s tracker: no stopped announce at all", p)
		case i >= m.hitsBeforeClose:
			t.Errorf("%s tracker: stopped only after the test closed the client, not when the download completed", p)
		case m.hits[i].At.Before(m.lastServedAt):
			t.Errorf("%s tracker: stopped before the last block arrived", p)
		}
	}
}

func checkSilentAfterStopped(t *testing.T, m *mainRun) {
	st := firstStopped(m)
	ta := tally{}
	for i, h := range m.hits {
		if first, ok := st[h.Proto]; ok && i > first {
			ev := ""
			if h.Announce != nil {
				ev = " " + h.Announce.Event
			}
			ta.add(fmt.Sprintf("%s %s%s after stopped", h.Proto, h.Kind, ev))
		}
	}
	for _, p := range []string{"http", "udp"} {
		if _, ok := st[p]; !ok {
			ta.add(p + ": no stopped announce, silence afterwards not checkable")
		}
	}
	ta.report(t, "tracker contacts after stopped")
}

func checkConnsClosed(t *testing.T, m *mainRun) {
	ta := tally{}
	for _, name := range m.openAtClose {
		ta.add(name + " connection still open when the test closed the client")
	}
	ta.report(t, fmt.Sprintf("peer connections not closed within %v after completion", m.closeAt.Sub(m.completeAt).Round(time.Second)))
}
func checkNoNewConnsAfterCompletion(t *testing.T, m *mainRun) {
	for _, ev := range m.events {
		if ev.Hook == "peer-dial" && ev.At.After(m.completeAt) {
			t.Errorf("peer dial to %s after completion", ev.Addr)
		}
	}
	for _, c := range m.conns {
		if c.AcceptedAt.After(m.completeAt) {
			t.Errorf("%s: new connection after completion", c.Peer)
		}
	}
}

// checkDialInFlight: a dial that was still waiting when the download
// completed must not turn into a connection or a handshake afterwards.
func checkDialInFlight(t *testing.T, m *mainRun) {
	inFlight := false
	for _, h := range m.held {
		// A dial the drop cancelled ends with context.Canceled, possibly in the
		// same instant the test notes completion; a dial timeout ends with
		// DeadlineExceeded and does not count.
		if h.Start.Before(m.completeAt) && (!h.End.Before(m.completeAt) || errors.Is(h.Err, context.Canceled)) {
			inFlight = true
		}
	}
	if !inFlight {
		t.Error("setup: no dial to the slow peer was in flight at completion")
	}
	for _, c := range m.slowCR {
		t.Errorf("slow peer: connection opened after completion, %d bytes from the client", c.BytesIn)
	}
}

func checkHooks(t *testing.T, m *mainRun) {
	ta := tally{}
	for _, ev := range m.events {
		if !ev.Allowed && !strings.Contains(ev.Reason, "IPv6") {
			ta.add(fmt.Sprintf("%s refused: %s (%s)", ev.Hook, ev.Reason, ev.Addr))
		}
	}
	for _, l := range m.lookups {
		if !l.Known {
			ta.add(fmt.Sprintf("lookup of a name other than %s (type %d)", trackerHost, l.Type))
		}
	}
	ta.report(t, "network calls outside the test endpoints")
}

func checkIPv6(t *testing.T, m *mainRun) {
	handedOut := false
	for _, h := range m.hits {
		if h.Announce != nil && h.Proto == "http" {
			handedOut = true
		}
	}
	if !handedOut {
		t.Error("the HTTP tracker never answered, so the IPv6 peer was never handed out")
	}
	// The VPN-bound dialer is the IPv6 barrier (vpnnet refuses IPv6 unless it
	// is tunnelled, tested there; the stand-in refuses it by construction).
	// So the fork's IPv6 attempt must reach the hook, the one path to a
	// socket, and no IPv6 socket may exist.
	reached := false
	for _, ev := range m.events {
		if ev.Hook == "peer-dial" && isIPv6(ev.Addr) {
			reached = true
		}
	}
	if !reached {
		t.Error("the IPv6 peer from the tracker never reached the peer-dial hook")
	}
	for _, s := range m.sockets {
		if strings.HasSuffix(s.Proto, "6") {
			t.Errorf("IPv6 socket without an IPv6 tunnel: %s local %v remote %v", s.Proto, s.Local, s.Remote)
		}
	}
}

func isIPv6(addr string) bool {
	ap, err := netip.ParseAddrPort(addr)
	return err == nil && ap.Addr().Unmap().Is6()
}

func checkSockets(t *testing.T, m *mainRun) {
	if m.sockErr != nil {
		t.Errorf("socket list: %v", m.sockErr)
	}
	if len(m.sockets) == 0 {
		t.Error("socket list saw no socket at all: the sampler is not working")
	}
	for _, s := range m.unknown {
		t.Errorf("socket outside the hooks: %s local %v remote %v (state %d)", s.Proto, s.Local, s.Remote, s.State)
	}
}
