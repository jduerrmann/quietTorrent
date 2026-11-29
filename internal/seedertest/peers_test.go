//go:build windows && seedertest

package seedertest

import (
	"crypto/sha1"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent/bencode"
)

// The extended IDs a test peer advertises (BEP 10): the client must address
// ut_metadata to peerUtMetadata, and must send nothing to the other two.
const (
	peerUtPex       = 1
	peerUtMetadata  = 3
	peerUtHolepunch = 4
)

// peerReserved offers what real peers offer (extension protocol, fast
// extension, DHT), so a client that enables more than §4 allows shows it.
var peerReserved = [8]byte{5: 0x10, 7: 0x05}

type recFrame struct {
	At         time.Time
	F          frame
	Violations []string
}

// peerConn is one connection the client opened to a test peer; it records
// everything the client sends on it.
type peerConn struct {
	c          net.Conn
	acceptedAt time.Time
	bytesIn    atomic.Int64
	wmu        sync.Mutex

	mu          sync.Mutex
	hs          handshake
	hsBad       []string
	hsErr       error
	parseBad    string
	frames      []recFrame
	clientExt   map[string]int64
	endErr      error
	endAt       time.Time
	triggeredAt time.Time
	barrageErr  error

	ready     chan struct{} // the client's extended handshake arrived, or the conn ended
	readyOnce sync.Once
	done      chan struct{}
}

func (pc *peerConn) Read(b []byte) (int, error) {
	n, err := pc.c.Read(b)
	pc.bytesIn.Add(int64(n))
	return n, err
}

func (pc *peerConn) write(bs ...[]byte) error {
	pc.wmu.Lock()
	defer pc.wmu.Unlock()
	for _, b := range bs {
		if _, err := pc.c.Write(b); err != nil {
			return err
		}
	}
	return nil
}

func (pc *peerConn) markReady() { pc.readyOnce.Do(func() { close(pc.ready) }) }

// snapshot is a copy of the connection's record, safe to read after the run.
type connRecord struct {
	Peer        string
	AcceptedAt  time.Time
	HS          handshake
	HSBad       []string
	HSErr       error
	ParseBad    string
	Frames      []recFrame
	BytesIn     int64
	EndErr      error
	EndAt       time.Time
	TriggeredAt time.Time
	BarrageErr  error
}

func (pc *peerConn) record(peer string) connRecord {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return connRecord{Peer: peer, AcceptedAt: pc.acceptedAt, HS: pc.hs, HSBad: pc.hsBad, HSErr: pc.hsErr, ParseBad: pc.parseBad, Frames: append([]recFrame(nil), pc.frames...),
		BytesIn: pc.bytesIn.Load(), EndErr: pc.endErr, EndAt: pc.endAt,
		TriggeredAt: pc.triggeredAt, BarrageErr: pc.barrageErr}
}

// testPeer listens on loopback; the client finds it through the trackers.
type testPeer struct {
	Name     string
	ln       net.Listener
	Addr     netip.AddrPort
	infoHash [20]byte
	extHS    []byte
	// onStart runs after both handshakes; onFrame sees every client frame.
	onStart func(*peerConn)
	onFrame func(*peerConn, frame)

	mu    sync.Mutex
	conns []*peerConn
}

func newTestPeer(name string, infoHash [20]byte, metadataSize int) (*testPeer, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ext := bencode.MustMarshal(map[string]any{
		"m":             map[string]int{"ut_pex": peerUtPex, "ut_metadata": peerUtMetadata, "ut_holepunch": peerUtHolepunch},
		"metadata_size": metadataSize,
		"v":             "seedertest",
	})
	p := &testPeer{Name: name, ln: ln, Addr: netip.MustParseAddrPort(ln.Addr().String()),
		infoHash: infoHash, extHS: encodeExtended(0, ext)}
	go p.accept()
	return p, nil
}

func (p *testPeer) accept() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		pc := &peerConn{c: c, acceptedAt: time.Now(), ready: make(chan struct{}), done: make(chan struct{})}
		p.mu.Lock()
		p.conns = append(p.conns, pc)
		p.mu.Unlock()
		go p.serve(pc)
	}
}

func (p *testPeer) serve(pc *peerConn) {
	defer close(pc.done)
	defer pc.markReady()
	_ = pc.c.SetReadDeadline(time.Now().Add(10 * time.Second))
	h, err := readHandshake(pc)
	_ = pc.c.SetReadDeadline(time.Time{})
	if err == nil && h.InfoHash != p.infoHash {
		err = errors.New("handshake for another info hash")
	}
	pc.mu.Lock()
	pc.hsErr = err
	if err == nil {
		pc.hs, pc.hsBad = h, checkHandshake(h)
	}
	pc.mu.Unlock()
	if err == nil {
		id := sha1.Sum([]byte(p.Name))
		peerID := [20]byte{'-', 'S', 'T', '0', '0', '0', '1', '-'}
		copy(peerID[8:], id[:])
		err = pc.write(encodeHandshake(peerReserved, p.infoHash, peerID), p.extHS)
	}
	if err == nil && p.onStart != nil {
		p.onStart(pc)
	}
	if err == nil {
		err = p.readFrames(pc)
	}
	pc.mu.Lock()
	pc.endErr, pc.endAt = err, time.Now()
	// A frame cut off or longer than any allowed message ends the parse;
	// that is a finding, unlike a closed or reset connection.
	if pc.hsErr == nil && (errors.Is(err, errOversized) || errors.Is(err, io.ErrUnexpectedEOF)) {
		pc.parseBad = err.Error()
	}
	pc.mu.Unlock()
}

func (p *testPeer) readFrames(pc *peerConn) error {
	ch := checker{UtMetadataID: peerUtMetadata}
	for {
		f, err := readFrame(pc)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.EOF
			}
			return err
		}
		v := ch.check(f)
		pc.mu.Lock()
		pc.frames = append(pc.frames, recFrame{At: time.Now(), F: f, Violations: v})
		if f.ID == msgExtended && len(f.Payload) > 0 && f.Payload[0] == 0 && pc.clientExt == nil {
			var d struct {
				M map[string]int64 `bencode:"m"`
			}
			_ = bencode.Unmarshal(f.Payload[1:], &d)
			pc.clientExt = d.M
			if pc.clientExt == nil {
				pc.clientExt = map[string]int64{}
			}
			pc.mu.Unlock()
			pc.markReady()
		} else {
			pc.mu.Unlock()
		}
		if p.onFrame != nil && !f.KeepAlive {
			p.onFrame(pc, f)
		}
	}
}

func (p *testPeer) Conns() []*peerConn {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*peerConn(nil), p.conns...)
}

// Records copies every connection's record; call after the run.
func (p *testPeer) Records() []connRecord {
	var out []connRecord
	for _, pc := range p.Conns() {
		out = append(out, pc.record(p.Name))
	}
	return out
}

// Close stops listening and closes the test side of every connection.
func (p *testPeer) Close() {
	_ = p.ln.Close()
	for _, pc := range p.Conns() {
		_ = pc.c.Close()
		<-pc.done
	}
}

// waitReady waits until a connection has exchanged extended handshakes.
func (p *testPeer) waitReady(deadline time.Time) *peerConn {
	for time.Now().Before(deadline) {
		for _, pc := range p.Conns() {
			select {
			case <-pc.ready:
				pc.mu.Lock()
				ok := pc.clientExt != nil
				pc.mu.Unlock()
				if ok {
					return pc
				}
			default:
			}
		}
		time.Sleep(10 * time.Millisecond) // polling an observable condition
	}
	return nil
}
