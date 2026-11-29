//go:build windows && seedertest

package seedertest

import (
	"context"
	"runtime"
	"strings"
	"sync"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

// storageRead is one read of downloaded data from storage.
type storageRead struct {
	Verify bool   // made by hash verification
	Caller string // first library function above the storage layer
	N      int
}

// countingStorage records every read and classifies it by call stack: only
// reads under the library's piece hashing are allowed (never-upload).
type countingStorage struct {
	inner storage.ClientImplCloser
	dir   string
	mu    sync.Mutex
	reads []storageRead
}

func newCountingStorage(dir string) *countingStorage {
	return &countingStorage{dir: dir, inner: storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir:   dir,
		PieceCompletion: storage.NewMapPieceCompletion(),
	})}
}

func (s *countingStorage) OpenTorrent(ctx context.Context, info *metainfo.Info, ih metainfo.Hash) (storage.TorrentImpl, error) {
	ti, err := s.inner.OpenTorrent(ctx, info, ih)
	if err != nil {
		return ti, err
	}
	// NewReader and NewPieceReader stay nil, so every read of the library
	// falls back to PieceImpl.ReadAt, where it is counted.
	out := storage.TorrentImpl{Close: ti.Close, CloseWriters: ti.CloseWriters, Capacity: ti.Capacity}
	// The file backend provides only Piece; PieceWithHash stays nil.
	out.Piece = func(p metainfo.Piece) storage.PieceImpl { return countingPiece{ti.Piece(p), s} }
	return out, nil
}

func (s *countingStorage) Close() error { return s.inner.Close() }

func (s *countingStorage) Reads() []storageRead {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]storageRead(nil), s.reads...)
}

// countingPiece embeds only the PieceImpl interface, which hides the inner
// piece's WriterTo, SelfHashing and PieceReaderer fast paths.
type countingPiece struct {
	storage.PieceImpl
	s *countingStorage
}

func (p countingPiece) ReadAt(b []byte, off int64) (int, error) {
	verify, caller := classifyRead()
	p.s.mu.Lock()
	p.s.reads = append(p.s.reads, storageRead{Verify: verify, Caller: caller, N: len(b)})
	p.s.mu.Unlock()
	return p.PieceImpl.ReadAt(b, off)
}

const hashPieceFunc = "github.com/anacrolix/torrent.(*Torrent).hashPiece"

func classifyRead() (verify bool, caller string) {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	for {
		f, more := frames.Next()
		if caller == "" && strings.HasPrefix(f.Function, "github.com/anacrolix/torrent.") {
			caller = f.Function
		}
		if f.Function == hashPieceFunc {
			return true, caller
		}
		if !more {
			return false, caller
		}
	}
}
