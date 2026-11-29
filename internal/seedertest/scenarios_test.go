//go:build windows && seedertest

package seedertest

import (
	"testing"
	"time"
)

// TestLocalFirstNoNetworkBeforeTheFirstUserAction: a client that exists but
// has no torrent yet (no user action) must not touch the network at all.
func TestLocalFirstNoNetworkBeforeTheFirstUserAction(t *testing.T) {
	e := newEnv(t, false)
	t0 := time.Now()
	smp, err := startSampler()
	if err != nil {
		t.Fatal(err)
	}
	store := newCountingStorage(t.TempDir())
	cl, err := newTestClient(e.rec, store)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second) // fixed wait: shows that nothing happens without a user action
	ss, err := smp.Stop()
	cl.Close()
	_ = store.Close()
	if err != nil {
		t.Errorf("socket list: %v", err)
	}
	for _, ev := range e.rec.Events() {
		t.Errorf("hook called before any torrent was added: %s %s", ev.Hook, ev.Addr)
	}
	for _, l := range lookupsSince(t0) {
		t.Errorf("lookup before any torrent was added (type %d)", l.Type)
	}
	for _, h := range e.trackers.Hits() {
		t.Errorf("%s tracker contacted before any torrent was added: %s", h.Proto, h.Kind)
	}
	for _, s := range ss {
		t.Errorf("socket before any torrent was added: %s local %v", s.Proto, s.Local)
	}
}

// TestNoVPNBypassVPNDropStopsEverything simulates the kill switch: the
// adapter goes away mid-download, the hooks close what they handed out and
// refuse from then on, and nothing may reach a test endpoint any more.
func TestNoVPNBypassVPNDropStopsEverything(t *testing.T) {
	e := newEnv(t, false)
	smp, err := startSampler()
	if err != nil {
		t.Fatal(err)
	}
	store := newCountingStorage(t.TempDir())
	cl, err := newTestClient(e.rec, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	t.Cleanup(func() { cl.Close() })
	tor, err := cl.AddTorrent(e.sample.metaInfo(e.trackers))
	if err != nil {
		t.Fatal(err)
	}
	tor.DownloadAll()
	close(e.seeder.unchoke)
	select {
	case <-e.seeder.holding:
	case <-time.After(30 * time.Second):
		t.Fatal("seeder never served half the file")
	}
	dropAt := time.Now()
	e.rec.dropVPN()
	t.Cleanup(func() { setDNSDown(false) })
	close(e.seeder.release)
	time.Sleep(2 * time.Second) // fixed wait: shows nothing reaches a test endpoint after the drop
	ss, err := smp.Stop()
	if err != nil {
		t.Errorf("socket list: %v", err)
	}

	if tor.Complete().Bool() {
		t.Error("download completed although the VPN was gone")
	}
	for _, h := range e.trackers.Hits() {
		if h.At.After(dropAt) {
			t.Errorf("%s tracker reached after the drop: %s", h.Proto, h.Kind)
		}
	}
	for _, c := range e.seeder.Records() {
		if c.AcceptedAt.After(dropAt) {
			t.Error("seeder accepted a connection after the drop")
		}
	}
	for _, ev := range e.rec.Events() {
		if ev.At.After(dropAt) && ev.Allowed {
			t.Errorf("%s let through after the drop", ev.Hook)
		}
	}
	// Sampling cannot date a socket exactly, so sockets are judged by owner:
	// any socket the hooks did not hand out is a bypass, before or after.
	for _, s := range unexpectedSockets(ss, e.tcpServerPorts(), e.trackers.UDP.Port(), e.rec) {
		t.Errorf("socket outside the hooks: %s local %v remote %v", s.Proto, s.Local, s.Remote)
	}
}
