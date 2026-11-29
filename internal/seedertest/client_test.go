//go:build windows && seedertest

package seedertest

import (
	"crypto/rand"
	"crypto/sha1"
	"fmt"
	"log/slog"
	"net/netip"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

// newClientConfig is the client under test: the unpatched fork with every
// download-only switch the library already offers, so the red cases show
// what config cannot fix. Peer ID and user agent stay at upstream's values
// because package 04 fixes quietTorrent's identity. Package 04 replaces this
// function with quietTorrent's own client setup.
func newClientConfig(r *netRec, store *countingStorage) *torrent.ClientConfig {
	cfg := torrent.NewDefaultClientConfig()
	cfg.DefaultStorage = store
	cfg.NoDHT = true
	cfg.DisableUTP = true
	cfg.DisableTCP = true
	cfg.DisablePEX = true
	cfg.DisableWebtorrent = true
	cfg.DisableWebseeds = true
	cfg.DisableIPv6 = true // the simulated tunnel has no IPv6
	cfg.NoDefaultPortForwarding = true
	cfg.LocalServiceDiscovery = nil
	cfg.AcceptPeerConnections = false
	cfg.NoUpload = true
	cfg.Seed = false
	cfg.Extensions = [8]byte{5: 0x10}
	cfg.HeaderObfuscationPolicy = torrent.HeaderObfuscationPolicy{RequirePreferred: true, Preferred: false}
	cfg.TrackerDialContext = r.trackerDial
	cfg.HTTPDialContext = r.httpDial
	cfg.TrackerListenPacket = r.listenPacket
	cfg.Slogger = slog.New(slog.DiscardHandler)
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

// sample is a generated file and its torrent; nothing is read from disk.
type sample struct {
	Data      []byte
	InfoBytes []byte
	InfoHash  [20]byte
}

func newSample() (*sample, error) {
	data := make([]byte, sampleSize)
	if _, err := rand.Read(data); err != nil {
		return nil, err
	}
	var pieces []byte
	for off := 0; off < len(data); off += samplePieceLen {
		h := sha1.Sum(data[off:min(off+samplePieceLen, len(data))])
		pieces = append(pieces, h[:]...)
	}
	info := metainfo.Info{Name: sampleName, Length: int64(len(data)), PieceLength: samplePieceLen, Pieces: pieces}
	ib, err := bencode.Marshal(info)
	if err != nil {
		return nil, err
	}
	return &sample{Data: data, InfoBytes: ib, InfoHash: sha1.Sum(ib)}, nil
}

func (s *sample) metaInfo(tr *testTrackers) *metainfo.MetaInfo {
	return &metainfo.MetaInfo{
		InfoBytes: s.InfoBytes,
		AnnounceList: [][]string{
			{fmt.Sprintf("http://%s:%d/announce", trackerHost, tr.HTTP.Port())},
			{fmt.Sprintf("udp://%s:%d/announce", trackerHost, tr.UDP.Port())},
		},
	}
}

// ipv6Peer is handed out by the HTTP tracker; without an IPv6 tunnel the
// client must never dial it (RFC 3849 documentation prefix).
var ipv6Peer = netip.MustParseAddrPort("[2001:db8::1]:6881")
