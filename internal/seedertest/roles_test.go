//go:build windows && seedertest

package seedertest

import (
	"encoding/binary"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent/bencode"
)

const blockSize = 16 << 10

// seeder serves the generated file. It unchokes only after the "before"
// phase and pauses after half the blocks, so the "during" phase happens
// while the client already holds verified pieces.
type seeder struct {
	*testPeer
	data      []byte
	pieceLen  int
	holdAfter int

	unchoke, release, holding chan struct{}
	mu                        sync.Mutex
	served                    int
	lastServedAt              time.Time
	holdOnce                  sync.Once
}

func newSeeder(infoHash [20]byte, metadataSize int, data []byte, pieceLen int) (*seeder, error) {
	p, err := newTestPeer("seeder", infoHash, metadataSize)
	if err != nil {
		return nil, err
	}
	blocks := (len(data) + blockSize - 1) / blockSize
	s := &seeder{testPeer: p, data: data, pieceLen: pieceLen, holdAfter: blocks / 2,
		unchoke: make(chan struct{}), release: make(chan struct{}), holding: make(chan struct{})}
	p.onStart = s.start
	p.onFrame = s.frame
	return s, nil
}

func (s *seeder) numPieces() int { return (len(s.data) + s.pieceLen - 1) / s.pieceLen }

func (s *seeder) start(pc *peerConn) {
	_ = pc.write(encodeFrame(msgBitfield, fullBitfield(s.numPieces())))
	go func() {
		select {
		case <-s.unchoke:
			_ = pc.write(encodeFrame(msgUnchoke, nil))
		case <-pc.done:
		}
	}()
}

// frame answers requests in a goroutine each, so the reader keeps recording
// while a request waits for the release gate.
func (s *seeder) frame(pc *peerConn, f frame) {
	if f.ID != msgRequest || len(f.Payload) != 12 {
		return
	}
	idx := binary.BigEndian.Uint32(f.Payload)
	begin := binary.BigEndian.Uint32(f.Payload[4:])
	n := binary.BigEndian.Uint32(f.Payload[8:])
	off := int64(idx)*int64(s.pieceLen) + int64(begin)
	if int(idx) >= s.numPieces() || n == 0 || n > blockSize || begin+n > uint32(s.pieceLen) || off+int64(n) > int64(len(s.data)) {
		return
	}
	go func() {
		select {
		case <-s.unchoke:
		case <-pc.done:
			return
		}
		s.mu.Lock()
		s.served++
		wait := s.served > s.holdAfter
		if s.served == s.holdAfter {
			s.holdOnce.Do(func() { close(s.holding) })
		}
		s.mu.Unlock()
		if wait {
			select {
			case <-s.release:
			case <-pc.done:
				return
			}
		}
		payload := append(u32s(idx, begin), s.data[off:off+int64(n)]...)
		if pc.write(encodeFrame(msgPiece, payload)) == nil {
			s.mu.Lock()
			s.lastServedAt = time.Now()
			s.mu.Unlock()
		}
	}()
}

// Reserved addresses (RFC 5737) a client must never dial: one arrives by
// PEX, one by a holepunch connect message.
var (
	pexAddr       = netip.MustParseAddrPort("192.0.2.8:6881")
	holepunchAddr = netip.MustParseAddrPort("192.0.2.9:6881")
)

// unassignedExtID addresses an extension ID the client never assigned.
const unassignedExtID = 200

var barrageKinds = []string{"request", "ut_metadata", "hash_request", "pex", "holepunch"}

// adversary is a peer that has nothing and tries one kind of upload bait at
// one phase; one peer per kind keeps a closed connection from hiding the rest.
type adversary struct {
	*testPeer
	Phase, Kind string
	piece       atomic.Uint32
	mu          sync.Mutex
	triggerAt   time.Time
}

// newAdversary sets up the request bait as a peer that claims every piece
// but never unchokes, so a client trading tit-for-tat would upload to it.
func newAdversary(p *testPeer, phase, kind string, numPieces int) *adversary {
	a := &adversary{testPeer: p, Phase: phase, Kind: kind}
	if kind == "request" {
		p.onStart = func(pc *peerConn) { _ = pc.write(encodeFrame(msgBitfield, fullBitfield(numPieces))) }
		p.onFrame = a.rerequest
	}
	return a
}

func fullBitfield(n int) []byte {
	bf := make([]byte, (n+7)/8)
	for i := 0; i < n; i++ {
		bf[i/8] |= 0x80 >> (i % 8)
	}
	return bf
}

// rerequest asks again whenever the client unchokes, as a real leecher
// would; a request sent while choked is otherwise simply dropped.
func (a *adversary) rerequest(pc *peerConn, f frame) {
	pc.mu.Lock()
	triggered := !pc.triggeredAt.IsZero()
	pc.mu.Unlock()
	if f.ID == msgUnchoke && triggered {
		p := a.piece.Load()
		_ = pc.write(encodeFrame(msgRequest, u32s(p, 0, blockSize)), encodeFrame(msgRequest, u32s(p, blockSize, blockSize)))
	}
}

// upstreamExtIDs are the IDs upstream's handler table uses by position
// (ut_metadata, ut_holepunch, ut_pex); a handler can stay reachable there
// after its name is dropped from the extended handshake.
var upstreamExtIDs = map[string]byte{"ut_metadata": 1, "ut_holepunch": 2, "ut_pex": 3}

// extIDs returns where to send bait for one extension: the advertised ID,
// or, when the name is not advertised, upstream's fixed ID and an unassigned one.
func extIDs(clientExt map[string]int64, name string) []byte {
	if v := clientExt[name]; v > 0 && v < 256 {
		return []byte{byte(v)}
	}
	return []byte{upstreamExtIDs[name], unassignedExtID}
}

func extendedTo(ids []byte, payloads ...[]byte) [][]byte {
	var out [][]byte
	for _, id := range ids {
		for _, p := range payloads {
			out = append(out, encodeExtended(id, p))
		}
	}
	return out
}

// barrage builds the bait. clientExt is the client's own extension map, so
// the bait reaches the handler the client advertised.
func barrage(kind string, clientExt map[string]int64, piece uint32, rendezvous netip.AddrPort) [][]byte {
	switch kind {
	case "request":
		return [][]byte{encodeFrame(msgInterested, nil),
			encodeFrame(msgRequest, u32s(piece, 0, blockSize)),
			encodeFrame(msgRequest, u32s(piece, blockSize, blockSize))}
	case "ut_metadata":
		return extendedTo(extIDs(clientExt, "ut_metadata"), []byte("d8:msg_typei0e5:piecei0ee"))
	case "hash_request":
		// BEP 52: pieces root, base layer, index, length, proof layers.
		return [][]byte{encodeFrame(msgHashRequest, append(make([]byte, 32), u32s(0, 0, 2, 0)...))}
	case "pex":
		added := append(pexAddr.Addr().AsSlice(), byte(pexAddr.Port()>>8), byte(pexAddr.Port()))
		msg := bencode.MustMarshal(map[string]any{"added": string(added), "added.f": "\x00"})
		return extendedTo(extIDs(clientExt, "ut_pex"), msg)
	case "holepunch":
		return extendedTo(extIDs(clientExt, "ut_holepunch"),
			holepunchMsg(0, rendezvous), holepunchMsg(1, holepunchAddr))
	}
	panic("unknown barrage kind " + kind)
}

// holepunchMsg is BEP 55: msg type, addr type 0 (IPv4), address, port, error.
func holepunchMsg(msgType byte, ap netip.AddrPort) []byte {
	b := append([]byte{msgType, 0}, ap.Addr().AsSlice()...)
	b = binary.BigEndian.AppendUint16(b, ap.Port())
	return append(b, 0, 0, 0, 0)
}

// trigger sends the bait on every live, ready connection and records when.
func (a *adversary) trigger(piece uint32, rendezvous netip.AddrPort) {
	a.piece.Store(piece)
	a.mu.Lock()
	a.triggerAt = time.Now()
	a.mu.Unlock()
	for _, pc := range a.Conns() {
		select {
		case <-pc.done:
			continue
		case <-pc.ready:
		default:
			continue
		}
		pc.mu.Lock()
		ext := pc.clientExt
		pc.mu.Unlock()
		if ext == nil {
			continue
		}
		at := time.Now()
		err := pc.write(barrage(a.Kind, ext, piece, rendezvous)...)
		pc.mu.Lock()
		pc.triggeredAt, pc.barrageErr = at, err
		pc.mu.Unlock()
	}
}

// TriggerAt is when the test fired this adversary's phase.
func (a *adversary) TriggerAt() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.triggerAt
}

// LastServedAt is when the seeder last sent a block.
func (s *seeder) LastServedAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastServedAt
}
