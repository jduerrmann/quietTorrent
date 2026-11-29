//go:build windows

package seedertest

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anacrolix/torrent"

	"github.com/jduerrmann/quietTorrent/internal/swarm"
)

var phases = []string{"before", "during", "completion"}

// mainRun is everything the main scenario observed, copied out after the
// client and every test endpoint are closed.
type mainRun struct {
	sample       *sample
	seederAddr   netip.AddrPort
	advs         []*adversary
	start        time.Time
	completeAt   time.Time
	closeAt      time.Time
	completed    bool
	fileErr      error
	notes        []string // observations, logged
	setupBad     []string // steps of §5 that did not happen as required
	lastServedAt time.Time
	// Snapshots taken just before the test closes the client; the clock is
	// too coarse to order events around that moment by time.
	openAtClose     []string
	hitsBeforeClose int

	events   []netEvent
	lookups  []lookup
	sockets  []seenSocket
	unknown  []seenSocket
	sockErr  error
	reads    []storageRead
	hits     []trackerHit
	conns    []connRecord
	seederCR []connRecord
	held     []heldDial
	// frames the outgoing filter refused, by message type
	violations []string
	slowCR     []connRecord
}

func (m *mainRun) notef(format string, args ...any) {
	m.notes = append(m.notes, fmt.Sprintf(format, args...))
}

// env is the set of test endpoints one scenario runs against.
type env struct {
	sample   *sample
	seeder   *seeder
	advs     []*adversary
	trackers *testTrackers
	rec      *netRec
	// late is not handed out by the trackers; the scenario adds it while the
	// client holds pieces, so a bitfield or have-all would show. slow is
	// handed out, but its dial is held until after completion.
	late, slow *testPeer
}

// plain returns the test peers without a role of their own.
func (e *env) plain() []*testPeer {
	var out []*testPeer
	for _, p := range []*testPeer{e.late, e.slow} {
		if p != nil {
			out = append(out, p)
		}
	}
	return out
}

func newEnv(t *testing.T, withAdversaries bool) *env {
	s, err := newSample()
	if err != nil {
		t.Fatal(err)
	}
	e := &env{sample: s}
	if e.seeder, err = newSeeder(s.InfoHash, len(s.InfoBytes), s.Data, samplePieceLen); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.seeder.Close)
	peers := []netip.AddrPort{e.seeder.Addr}
	for _, ph := range phases {
		for _, k := range barrageKinds {
			if !withAdversaries {
				break
			}
			p, err := newTestPeer(ph+"/"+k, s.InfoHash, len(s.InfoBytes))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			e.advs = append(e.advs, newAdversary(p, ph, k, sampleSize/samplePieceLen))
			peers = append(peers, p.Addr)
		}
	}
	handedOut := peers
	if withAdversaries {
		plainPeer := func(name string) *testPeer {
			p, err := newTestPeer(name, s.InfoHash, len(s.InfoBytes))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			return p
		}
		e.late, e.slow = plainPeer("late"), plainPeer("slow")
		handedOut = append(append([]netip.AddrPort(nil), peers...), e.slow.Addr)
		peers = append(peers, e.late.Addr, e.slow.Addr)
	}
	e.trackers = startTrackers(t, trackerOpts{InfoHash: s.InfoHash, Peers: append(handedOut, ipv6Peer)})
	e.rec = newNetRec(peers, e.trackers.HTTP, e.trackers.UDP)
	if e.slow != nil {
		e.rec.holdDials(e.slow.Addr)
	}
	return e
}

func (e *env) tcpServerPorts() map[uint16]bool {
	ports := map[uint16]bool{e.seeder.Addr.Port(): true, e.trackers.HTTP.Port(): true}
	for _, a := range e.advs {
		ports[a.Addr.Port()] = true
	}
	for _, p := range e.plain() {
		ports[p.Addr.Port()] = true
	}
	return ports
}

func (e *env) allConns() []*peerConn {
	out := e.seeder.Conns()
	for _, a := range e.advs {
		out = append(out, a.Conns()...)
	}
	for _, p := range e.plain() {
		out = append(out, p.Conns()...)
	}
	return out
}

// waitFor polls an observable condition until the deadline.
func waitFor(d time.Duration, cond func() bool) bool {
	end := time.Now().Add(d)
	for !cond() {
		if time.Now().After(end) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
	return true
}

func completePiece(tor *torrent.Torrent) (int, bool) {
	for i := 0; i < tor.NumPieces(); i++ {
		if tor.PieceState(i).Complete {
			return i, true
		}
	}
	return 0, false
}

func (e *env) trigger(phase string, piece uint32) {
	for _, a := range e.advs {
		if a.Phase == phase {
			a.trigger(piece, e.seeder.Addr)
		}
	}
}

func runMain(t *testing.T) *mainRun {
	e := newEnv(t, true)
	m := &mainRun{sample: e.sample, seederAddr: e.seeder.Addr, advs: e.advs}
	smp, err := startSampler()
	if err != nil {
		t.Fatal(err)
	}
	store := newCountingStorage(t.TempDir())
	cl, err := newTestClient(e.rec, store)
	if err != nil {
		t.Fatal(err)
	}
	m.start = time.Now()
	tor, err := cl.AddTorrent(e.sample.metaInfo(e.trackers))
	if err != nil {
		t.Fatal(err)
	}
	tor.DownloadAll()
	swarm.LeaveWhenComplete(cl, tor)
	m.drive(e, tor)

	m.snapshotBeforeClose(e)
	cl.Close()
	if !waitFor(5*time.Second, func() bool { return allEnded(e.allConns()) }) {
		m.notef("peer connections still open 5 s after closing the client")
	}
	e.trackers.Close()
	m.sockets, m.sockErr = smp.Stop()
	m.unknown = unexpectedSockets(m.sockets, e.tcpServerPorts(), e.trackers.UDP.Port(), e.rec)
	_ = store.Close()
	m.fileErr = checkFile(store, e.sample.Data)
	m.collect(e, store)
	return m
}

// drive runs the phases: bait before any piece, bait while the client holds
// pieces, bait at completion, then the window in which it must leave.
func (m *mainRun) drive(e *env, tor *torrent.Torrent) {
	deadline := time.Now().Add(20 * time.Second)
	for _, p := range append([]*testPeer{e.seeder.testPeer}, advPeers(e.advs)...) {
		if p.waitReady(deadline) == nil {
			m.setupBad = append(m.setupBad, p.Name+": no connection with extended handshakes within 20 s")
		}
	}
	e.trigger("before", 0)
	time.Sleep(500 * time.Millisecond) // fixed wait: shows no answer to the "before" bait
	close(e.seeder.unchoke)

	piece, ok := 0, false
	select {
	case <-e.seeder.holding:
		ok = waitFor(20*time.Second, func() bool { piece, ok = completePiece(tor); return ok })
	case <-time.After(30 * time.Second):
	}
	if !ok {
		m.setupBad = append(m.setupBad, "during: client held no verified piece while the seeder paused")
	}
	e.trigger("during", uint32(piece))
	// A peer that arrives while the client holds pieces is where a bitfield
	// or have-all would go; the trackers never named it.
	tor.AddPeers([]torrent.PeerInfo{{Addr: e.late.Addr, Source: torrent.PeerSourceTracker}})
	if e.late.waitReady(time.Now().Add(10*time.Second)) == nil {
		m.setupBad = append(m.setupBad, "late: no connection with extended handshakes while the client held pieces")
	}
	time.Sleep(time.Second) // fixed wait: shows no answer to the "during" bait
	close(e.seeder.release)

	select {
	case <-tor.Complete().On():
		m.completed, m.completeAt = true, time.Now()
	case <-time.After(60 * time.Second):
		m.notef("download not complete within 60 s")
		m.completeAt = time.Now()
	}
	e.trigger("completion", 0)
	left := waitFor(5*time.Second, func() bool {
		return stoppedBoth(e.trackers.Hits()) && allEnded(e.allConns())
	})
	if !left {
		m.notef("client had not left the swarm (stopped to both trackers, all connections closed) 5 s after completion")
	}
	// A dial that was still in flight at completion may finish only now.
	m.held = e.rec.releaseHeld()
	time.Sleep(2 * time.Second) // fixed wait: shows silence after leaving
}

// snapshotBeforeClose records what is still open and how many tracker
// contacts happened before the test closes the client.
func (m *mainRun) snapshotBeforeClose(e *env) {
	for _, p := range append(append([]*testPeer{e.seeder.testPeer}, advPeers(e.advs)...), e.plain()...) {
		for _, pc := range p.Conns() {
			select {
			case <-pc.done:
			default:
				m.openAtClose = append(m.openAtClose, p.Name)
			}
		}
	}
	m.hitsBeforeClose = len(e.trackers.Hits())
	m.closeAt = time.Now()
}

func advPeers(as []*adversary) []*testPeer {
	out := make([]*testPeer, len(as))
	for i, a := range as {
		out[i] = a.testPeer
	}
	return out
}

func allEnded(cs []*peerConn) bool {
	for _, pc := range cs {
		select {
		case <-pc.done:
		default:
			return false
		}
	}
	return true
}

func stoppedBoth(hs []trackerHit) bool {
	seen := map[string]bool{}
	for _, h := range hs {
		if h.Kind == "announce" && h.Announce.Event == "stopped" {
			seen[h.Proto] = true
		}
	}
	return seen["http"] && seen["udp"]
}

func (m *mainRun) collect(e *env, store *countingStorage) {
	m.events = e.rec.Events()
	m.violations = e.rec.Violations()
	m.lookups = lookupsSince(m.start)
	m.reads = store.Reads()
	m.hits = e.trackers.Hits()
	m.lastServedAt = e.seeder.LastServedAt()
	m.seederCR = e.seeder.Records()
	m.conns = append(m.conns, m.seederCR...)
	for _, a := range e.advs {
		m.conns = append(m.conns, a.Records()...)
	}
	for _, p := range e.plain() {
		m.conns = append(m.conns, p.Records()...)
	}
	if e.slow != nil {
		m.slowCR = e.slow.Records()
	}
}

// checkFile compares the downloaded file with the generated data, reading
// it from disk directly so the read is not counted as a storage read.
func checkFile(store *countingStorage, want []byte) error {
	path := filepath.Join(store.dir, sampleName)
	// The fork lays out a hybrid torrent by its v2 file tree, which puts the
	// single file inside a folder named after the torrent.
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		path = filepath.Join(path, sampleName)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return errors.New("downloaded file differs from the generated data")
	}
	return nil
}
