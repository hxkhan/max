package wasi

import (
	"encoding/binary"
	"io"
	"math"
	"time"

	"github.com/hxkhan/max/rt"
)

func (c *Context) clockResGet(caller *rt.Caller, id, resolutionPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	var resNanos uint64
	switch ClockID(id) {
	case ClockRealtime:
		resNanos = 1000 // 1 microsecond resolution
	case ClockMonotonic, ClockProcessCPUTimeID, ClockThreadCPUTimeID:
		resNanos = 1 // 1 nanosecond resolution
	default:
		return uint32(ErrnoInval)
	}

	if err := m.WriteUint64(resolutionPtr, resNanos); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) clockTimeGet(caller *rt.Caller, id uint32, precision uint64, timePtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	var nowNanos uint64
	switch ClockID(id) {
	case ClockRealtime:
		nowNanos = uint64(c.wallClock().UnixNano())
	case ClockMonotonic, ClockProcessCPUTimeID, ClockThreadCPUTimeID:
		nowNanos = uint64(c.monotonicClock())
	default:
		return uint32(ErrnoInval)
	}

	if err := m.WriteUint64(timePtr, nowNanos); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) randomGet(caller *rt.Caller, bufPtr, bufLen uint32) uint32 {
	if bufLen == 0 {
		return uint32(ErrnoSuccess)
	}
	view, err := caller.View(bufPtr, bufLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	if _, err := io.ReadFull(c.randSource, view); err != nil {
		return uint32(ErrnoIo)
	}
	return uint32(ErrnoSuccess)
}

const (
	eventTypeClock   = 0
	eventTypeFDRead  = 1
	eventTypeFDWrite = 2

	subClockAbstime = 1 << 0
	eventHangup     = 1 << 0 // the peer of the descriptor has closed it
)

func (c *Context) pollOneoff(caller *rt.Caller, inPtr, outPtr, nsubscriptions, neventsPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	if nsubscriptions == 0 {
		return uint32(ErrnoInval)
	}

	const subSize = 48
	const eventSize = 32

	// The sizes must fit 32 bits, or their low bits would pass for them.
	if uint64(nsubscriptions)*subSize > math.MaxUint32 {
		return uint32(ErrnoFault)
	}
	totalInBytes := uint64(nsubscriptions) * subSize
	inView, err := caller.View(inPtr, uint32(totalInBytes))
	if err != nil {
		return uint32(ErrnoFault)
	}

	totalOutBytes := uint64(nsubscriptions) * eventSize
	outView, err := caller.View(outPtr, uint32(totalOutBytes))
	if err != nil {
		return uint32(ErrnoFault)
	}

	const (
		subReady = iota // its event is known
		subClock        // waiting for delay to pass
		subInput        // waiting for the standard input
	)
	type subscription struct {
		state     uint8
		eventType uint8
		hangup    bool
		err       Errno
		userdata  uint64
		nbytes    uint64
		delay     time.Duration
		input     *inputStream
	}
	subs := make([]subscription, nsubscriptions)

	for i := range subs {
		in := inView[uint32(i)*subSize : uint32(i+1)*subSize]
		sub := &subs[i]
		sub.userdata = binary.LittleEndian.Uint64(in[0:])
		sub.eventType = in[8]

		switch sub.eventType {
		case eventTypeClock:
			clockID := binary.LittleEndian.Uint32(in[16:])
			timeoutNanos := binary.LittleEndian.Uint64(in[24:])
			flags := binary.LittleEndian.Uint16(in[40:])

			var nowNanos uint64
			switch ClockID(clockID) {
			case ClockRealtime:
				nowNanos = uint64(c.wallClock().UnixNano())
			case ClockMonotonic, ClockProcessCPUTimeID, ClockThreadCPUTimeID:
				nowNanos = uint64(c.monotonicClock())
			default:
				sub.err = ErrnoInval
				continue
			}

			if flags&subClockAbstime != 0 {
				if timeoutNanos > nowNanos {
					timeoutNanos -= nowNanos
				} else {
					timeoutNanos = 0
				}
			}
			// A count past 292 years would read as a negative time, and not wait.
			sub.delay = time.Duration(math.MaxInt64)
			if timeoutNanos < math.MaxInt64 {
				sub.delay = time.Duration(timeoutNanos)
			}
			sub.state = subClock

		case eventTypeFDRead, eventTypeFDWrite:
			need := RightFDRead
			if sub.eventType == eventTypeFDWrite {
				need = RightFDWrite
			}
			fd := binary.LittleEndian.Uint32(in[16:])
			entry, errno := c.table.get(fd)
			switch {
			case errno != ErrnoSuccess:
				sub.err = errno
			case entry.rightsBase&need == 0:
				sub.err = ErrnoNotcapable
			case need == RightFDRead && entry.reader != nil && entry.input != nil:
				// Only the standard input can keep a read waiting.
				sub.state, sub.input = subInput, entry.input
			default:
				// Files, and the writers the host gave for output, do not say
				// whether they would wait: they count as ready.
				sub.nbytes = 4096
			}

		default:
			sub.err = ErrnoInval
		}
	}

	// Wait until something is ready. The guest chose for how long: the host
	// must be able to cut it short. An interrupted call traps once this
	// returns, whatever it returns.
	start := time.Now()
	for {
		elapsed := time.Since(start)
		wait := time.Duration(-1) // for the earliest clock; forever without one
		var input <-chan struct{}
		ready := false
		for i := range subs {
			sub := &subs[i]
			switch sub.state {
			case subClock:
				if sub.delay <= elapsed {
					sub.state = subReady
				} else if left := sub.delay - elapsed; wait < 0 || left < wait {
					wait = left
				}
			case subInput:
				ok, n, ended, changed := sub.input.ready()
				if ok {
					sub.state, sub.nbytes, sub.hangup = subReady, uint64(n), ended
				} else {
					input = changed
				}
			}
			ready = ready || sub.state == subReady
		}
		if ready {
			break
		}
		if caller.Wait(wait, input) {
			return uint32(ErrnoIntr)
		}
	}

	var nevents uint32
	for i := range subs {
		sub := &subs[i]
		if sub.state != subReady {
			continue
		}
		target := outView[nevents*eventSize : (nevents+1)*eventSize]
		clear(target)
		binary.LittleEndian.PutUint64(target[0:], sub.userdata)
		binary.LittleEndian.PutUint16(target[8:], uint16(sub.err))
		target[10] = sub.eventType
		binary.LittleEndian.PutUint64(target[16:], sub.nbytes)
		if sub.hangup {
			binary.LittleEndian.PutUint16(target[24:], eventHangup)
		}
		nevents++
	}

	if err := m.WriteUint32(neventsPtr, nevents); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}
