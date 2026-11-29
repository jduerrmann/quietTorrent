//go:build windows

package seedertest

import (
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"net/netip"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/jduerrmann/quietTorrent/internal/swarm"
)

// newClientConfig is the client under test: quietTorrent's own setup with
// the recording hooks in place of the VPN-bound ones.
func newClientConfig(r *netRec, store *countingStorage) *torrent.ClientConfig {
	cfg := swarm.NewConfig(store)
	cfg.TrackerDialContext = r.trackerDial
	cfg.HTTPDialContext = r.httpDial
	cfg.TrackerListenPacket = r.listenPacket
	return cfg
}

func newTestClient(r *netRec, store *countingStorage) (*torrent.Client, error) {
	cl, err := torrent.NewClient(newClientConfig(r, store))
	if err != nil {
		return nil, err
	}
	cl.AddDialer(peerDialer{r})
	return cl, nil
}

const (
	sampleName     = "seedertest-sample.bin"
	sampleSize     = 4 << 20
	samplePieceLen = 256 << 10
)

// sample is a generated file and its torrent; nothing is read from disk. The
// torrent is a BEP 52 hybrid (v1 pieces plus a v2 file tree and piece
// layers), the case where a client could switch to v2 and its hash messages;
// quietTorrent must run it as v1.
type sample struct {
	Data        []byte
	InfoBytes   []byte
	InfoHash    [20]byte // v1: SHA-1 of the info dict, what the client sends
	PieceLayers map[string]string
}

func newSample() (*sample, error) {
	data := make([]byte, sampleSize)
	if _, err := rand.Read(data); err != nil {
		return nil, err
	}
	var pieces []byte
	var layer [][32]byte
	for off := 0; off < len(data); off += samplePieceLen {
		p := data[off:min(off+samplePieceLen, len(data))]
		h := sha1.Sum(p)
		pieces = append(pieces, h[:]...)
		layer = append(layer, pieceRootV2(p))
	}
	root := merkleRoot(layer)
	var layerBytes []byte
	for _, h := range layer {
		layerBytes = append(layerBytes, h[:]...)
	}
	info := metainfo.Info{Name: sampleName, Length: int64(len(data)), PieceLength: samplePieceLen, Pieces: pieces,
		MetaVersion: 2,
		FileTree: metainfo.FileTree{Dir: map[string]metainfo.FileTree{
			sampleName: {File: metainfo.FileTreeFile{Length: int64(len(data)), PiecesRoot: string(root[:])}},
		}}}
	ib, err := bencode.Marshal(&info) // a pointer, so FileTree's pointer-receiver marshaller is used
	if err != nil {
		return nil, err
	}
	return &sample{Data: data, InfoBytes: ib, InfoHash: sha1.Sum(ib),
		PieceLayers: map[string]string{string(root[:]): string(layerBytes)}}, nil
}

// pieceRootV2 is the BEP 52 merkle root over the SHA-256 of each 16 KiB block
// of one piece; the sample's pieces hold a power of two of whole blocks.
func pieceRootV2(p []byte) [32]byte {
	var leaves [][32]byte
	for off := 0; off < len(p); off += blockSize {
		leaves = append(leaves, sha256.Sum256(p[off:off+blockSize]))
	}
	return merkleRoot(leaves)
}

// merkleRoot hashes pairs up to the root; len(hs) is a power of two here.
func merkleRoot(hs [][32]byte) [32]byte {
	for len(hs) > 1 {
		next := make([][32]byte, len(hs)/2)
		for i := range next {
			next[i] = sha256.Sum256(append(hs[2*i][:], hs[2*i+1][:]...))
		}
		hs = next
	}
	return hs[0]
}

func (s *sample) metaInfo(tr *testTrackers) *metainfo.MetaInfo {
	return &metainfo.MetaInfo{
		InfoBytes:   s.InfoBytes,
		PieceLayers: s.PieceLayers,
		AnnounceList: [][]string{
			{fmt.Sprintf("http://%s:%d/announce", trackerHost, tr.HTTP.Port())},
			{fmt.Sprintf("udp://%s:%d/announce", trackerHost, tr.UDP.Port())},
		},
	}
}

// ipv6Peer is handed out by the HTTP tracker; without an IPv6 tunnel the
// client must never dial it (RFC 3849 documentation prefix).
var ipv6Peer = netip.MustParseAddrPort("[2001:db8::1]:6881")
