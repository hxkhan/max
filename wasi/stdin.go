package wasi

import (
	"errors"
	"io"
	"sync"

	"github.com/hxkhan/max/rt"
)

// errInterrupted is what a read returns when the instance was interrupted
// while it waited for input.
var errInterrupted = errors.New("wasi: interrupted")

// readAhead is how much a poll reads from the standard input to learn
// whether there is any.
const readAhead = 4096

// inputStream is the standard input, which is any io.Reader: one that says
// nothing about whether a Read would wait. poll_oneoff has to know, so the
// first poll that asks starts reading ahead: a goroutine reads one chunk, and
// the stream is ready once that Read returns. From then on fd_read takes from
// the chunk, and waits for the next one where an interrupt can reach it.
//
// Until a guest polls the stream, fd_read calls the reader directly, and
// nothing is read that the guest did not ask for. After that, up to
// readAhead bytes may have been taken from the reader that no guest has read
// yet. They stay here, for the next read through the same Context.
type inputStream struct {
	r io.Reader

	mu      sync.Mutex
	ahead   bool          // reads go through buf
	reading bool          // a goroutine is in r.Read
	buf     []byte        // read and not yet taken
	err     error         // what the last Read returned, once buf is empty
	changed chan struct{} // closed when a Read returns
	space   []byte
}

// ready reports whether a read would return without waiting, how many bytes
// it would find, and whether the input has ended. If it is not ready, a Read
// is under way and changed is closed when it returns.
func (s *inputStream) ready() (ok bool, n int, ended bool, changed <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ahead = true
	if len(s.buf) > 0 || s.err != nil {
		return true, len(s.buf), len(s.buf) == 0 && s.err == io.EOF, nil
	}
	s.fill(readAhead)
	return false, 0, false, s.changed
}

// fill starts a Read of at most n bytes, unless one is under way. The caller
// holds mu and has found buf empty.
func (s *inputStream) fill(n int) {
	if s.reading {
		return
	}
	s.reading = true
	if s.changed == nil {
		s.changed = make(chan struct{})
	}
	if s.space == nil {
		s.space = make([]byte, readAhead)
	}
	space := s.space[:min(n, readAhead)]
	go func() {
		n, err := s.r.Read(space)
		s.mu.Lock()
		s.buf, s.err, s.reading = space[:n], err, false
		close(s.changed)
		s.changed = make(chan struct{})
		s.mu.Unlock()
	}()
}

// read is the stream's Read for a guest: it waits for input where an
// interrupt of the instance ends the wait.
func (s *inputStream) read(caller *rt.Caller, p []byte) (int, error) {
	s.mu.Lock()
	if !s.ahead {
		s.mu.Unlock()
		return s.r.Read(p)
	}
	for {
		if len(s.buf) > 0 {
			n := copy(p, s.buf)
			s.buf = s.buf[n:]
			s.mu.Unlock()
			return n, nil
		}
		if err := s.err; err != nil {
			// The end stays the end; any other error is reported once.
			if err != io.EOF {
				s.err = nil
			}
			s.mu.Unlock()
			return 0, err
		}
		s.fill(len(p))
		changed := s.changed
		s.mu.Unlock()
		if caller.Wait(-1, changed) {
			return 0, errInterrupted
		}
		s.mu.Lock()
	}
}
