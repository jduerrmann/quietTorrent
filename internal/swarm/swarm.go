// Package swarm sets up the fork's client the way quietTorrent runs it:
// download only, honest identity, and leaving each swarm when its download
// is complete. The network hooks come from internal/vpnnet; the fork refuses
// to start without them.
package swarm

import (
	"log/slog"
	"runtime"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/storage"

	// Go's own verifier with embedded roots checks every certificate, so
	// Windows never fetches certificates outside the VPN (go.mod sets
	// x509usefallbackroots=1; knowledge-base/decisions/fallback-roots.md).
	_ "golang.org/x/crypto/x509roots/fallback"
)

// Version is quietTorrent's version as peers and trackers see it.
const Version = "0.1.0"

const (
	// PeerIDPrefix is quietTorrent's Azureus-style prefix: -QU and four
	// version digits (engineering standards §4).
	PeerIDPrefix = "-QU0010-"
	UserAgent    = "quietTorrent/" + Version
)

// NewConfig returns the client config with every download-only switch set.
// The caller adds the VPN-bound hooks (TrackerDialContext, HTTPDialContext,
// TrackerListenPacket) and the peer dialer.
func NewConfig(store storage.ClientImpl) *torrent.ClientConfig {
	cfg := torrent.NewDefaultClientConfig()
	cfg.DefaultStorage = store
	// The fork's logs carry info hashes and peer addresses, which must not be
	// logged by default (AGENTS.md rule 6); a debug switch may replace this.
	cfg.Slogger = slog.New(slog.DiscardHandler)
	cfg.Bep20 = PeerIDPrefix
	cfg.HTTPUserAgent = UserAgent
	cfg.ExtendedHandshakeClientVersion = ""
	cfg.UpnpID = ""
	cfg.NoUpload = true
	cfg.Seed = false
	cfg.NoDHT = true
	cfg.DisableUTP = true
	cfg.DisableTCP = true // peers are dialled only through the added dialer
	cfg.DisablePEX = true
	cfg.DisableWebtorrent = true
	cfg.DisableWebseeds = true
	cfg.NoDefaultPortForwarding = true
	cfg.LocalServiceDiscovery = nil
	cfg.AcceptPeerConnections = false
	// Only the BEP 10 extension bit; the outgoing filter refuses any other.
	cfg.Extensions = [8]byte{5: 0x10}
	// MSE off: the outgoing filter must see plain BitTorrent frames.
	cfg.HeaderObfuscationPolicy = torrent.HeaderObfuscationPolicy{RequirePreferred: true, Preferred: false}
	return cfg
}

// LeaveWhenComplete drops t from cl once every piece is verified, so the
// tracker gets stopped and every peer connection closes. It keeps t
// reachable until cl closes, because the fork's announcer holds dropped
// torrents only weakly and would skip the stopped announce once t is
// collected.
func LeaveWhenComplete(cl *torrent.Client, t *torrent.Torrent) {
	go func() {
		select {
		case <-t.Complete().On():
			t.Drop()
		case <-t.Closed():
		case <-cl.Closed():
		}
		<-cl.Closed()
		runtime.KeepAlive(t)
	}()
}
