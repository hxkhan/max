package wasi

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// Errno represents a WASI Preview 1 error number.
type Errno uint16

const (
	ErrnoSuccess        Errno = 0
	Errno2big           Errno = 1
	ErrnoAcces          Errno = 2
	ErrnoAddrinuse      Errno = 3
	ErrnoAddrnotavail   Errno = 4
	ErrnoAfnosupport    Errno = 5
	ErrnoAgain          Errno = 6
	ErrnoAlready        Errno = 7
	ErrnoBadf           Errno = 8
	ErrnoBadmsg         Errno = 9
	ErrnoBusy           Errno = 10
	ErrnoCanceled       Errno = 11
	ErrnoChild          Errno = 12
	ErrnoConnaborted    Errno = 13
	ErrnoConnrefused    Errno = 14
	ErrnoConnreset      Errno = 15
	ErrnoDeadlk         Errno = 16
	ErrnoDestaddrreq    Errno = 17
	ErrnoDom            Errno = 18
	ErrnoDquot          Errno = 19
	ErrnoExist          Errno = 20
	ErrnoFault          Errno = 21
	ErrnoFbig           Errno = 22
	ErrnoHostunreach    Errno = 23
	ErrnoIdrm           Errno = 24
	ErrnoIlseq          Errno = 25
	ErrnoInprogress     Errno = 26
	ErrnoIntr           Errno = 27
	ErrnoInval          Errno = 28
	ErrnoIo             Errno = 29
	ErrnoIsconn         Errno = 30
	ErrnoIsdir          Errno = 31
	ErrnoLoop           Errno = 32
	ErrnoMfile          Errno = 33
	ErrnoMlink          Errno = 34
	ErrnoMsgsize        Errno = 35
	ErrnoMultihop       Errno = 36
	ErrnoNametoolong    Errno = 37
	ErrnoNetdown        Errno = 38
	ErrnoNetreset       Errno = 39
	ErrnoNetunreach     Errno = 40
	ErrnoNfile          Errno = 41
	ErrnoNobufs         Errno = 42
	ErrnoNodev          Errno = 43
	ErrnoNoent          Errno = 44
	ErrnoNoexec         Errno = 45
	ErrnoNolck          Errno = 46
	ErrnoNolink         Errno = 47
	ErrnoNomem          Errno = 48
	ErrnoNomsg          Errno = 49
	ErrnoNoprotoopt     Errno = 50
	ErrnoNospc          Errno = 51
	ErrnoNosys          Errno = 52
	ErrnoNotconn        Errno = 53
	ErrnoNotdir         Errno = 54
	ErrnoNotempty       Errno = 55
	ErrnoNotrecoverable Errno = 56
	ErrnoNotsock        Errno = 57
	ErrnoNotsup         Errno = 58
	ErrnoNotty          Errno = 59
	ErrnoNxio           Errno = 60
	ErrnoOverflow       Errno = 61
	ErrnoOwnerdead      Errno = 62
	ErrnoPerm           Errno = 63
	ErrnoPipe           Errno = 64
	ErrnoRange          Errno = 65
	ErrnoRofs           Errno = 66
	ErrnoSpipe          Errno = 67
	ErrnoSrch           Errno = 68
	ErrnoStale          Errno = 69
	ErrnoTimedout       Errno = 70
	ErrnoTxtbsy         Errno = 71
	ErrnoXdev           Errno = 72
	ErrnoNotcapable     Errno = 76
)

var errnoNames = map[Errno]string{
	ErrnoSuccess:        "ESUCCESS",
	Errno2big:           "E2BIG",
	ErrnoAcces:          "EACCES",
	ErrnoAddrinuse:      "EADDRINUSE",
	ErrnoAddrnotavail:   "EADDRNOTAVAIL",
	ErrnoAfnosupport:    "EAFNOSUPPORT",
	ErrnoAgain:          "EAGAIN",
	ErrnoAlready:        "EALREADY",
	ErrnoBadf:           "EBADF",
	ErrnoBadmsg:         "EBADMSG",
	ErrnoBusy:           "EBUSY",
	ErrnoCanceled:       "ECANCELED",
	ErrnoChild:          "ECHILD",
	ErrnoConnaborted:    "ECONNABORTED",
	ErrnoConnrefused:    "ECONNREFUSED",
	ErrnoConnreset:      "ECONNRESET",
	ErrnoDeadlk:         "EDEADLK",
	ErrnoDestaddrreq:    "EDESTADDRREQ",
	ErrnoDom:            "EDOM",
	ErrnoDquot:          "EDQUOT",
	ErrnoExist:          "EEXIST",
	ErrnoFault:          "EFAULT",
	ErrnoFbig:           "EFBIG",
	ErrnoHostunreach:    "EHOSTUNREACH",
	ErrnoIdrm:           "EIDRM",
	ErrnoIlseq:          "EILSEQ",
	ErrnoInprogress:     "EINPROGRESS",
	ErrnoIntr:           "EINTR",
	ErrnoInval:          "EINVAL",
	ErrnoIo:             "EIO",
	ErrnoIsconn:         "EISCONN",
	ErrnoIsdir:          "EISDIR",
	ErrnoLoop:           "ELOOP",
	ErrnoMfile:          "EMFILE",
	ErrnoMlink:          "EMLINK",
	ErrnoMsgsize:        "EMSGSIZE",
	ErrnoMultihop:       "EMULTIHOP",
	ErrnoNametoolong:    "ENAMETOOLONG",
	ErrnoNetdown:        "ENETDOWN",
	ErrnoNetreset:       "ENETRESET",
	ErrnoNetunreach:     "ENETUNREACH",
	ErrnoNfile:          "ENFILE",
	ErrnoNobufs:         "ENOBUFS",
	ErrnoNodev:          "ENODEV",
	ErrnoNoent:          "ENOENT",
	ErrnoNoexec:         "ENOEXEC",
	ErrnoNolck:          "ENOLCK",
	ErrnoNolink:         "ENOLINK",
	ErrnoNomem:          "ENOMEM",
	ErrnoNomsg:          "ENOMSG",
	ErrnoNoprotoopt:     "ENOPROTOOPT",
	ErrnoNospc:          "ENOSPC",
	ErrnoNosys:          "ENOSYS",
	ErrnoNotconn:        "ENOTCONN",
	ErrnoNotdir:         "ENOTDIR",
	ErrnoNotempty:       "ENOTEMPTY",
	ErrnoNotrecoverable: "ENOTRECOVERABLE",
	ErrnoNotsock:        "ENOTSOCK",
	ErrnoNotsup:         "ENOTSUP",
	ErrnoNotty:          "ENOTTY",
	ErrnoNxio:           "ENXIO",
	ErrnoOverflow:       "EOVERFLOW",
	ErrnoOwnerdead:      "EOWNERDEAD",
	ErrnoPerm:           "EPERM",
	ErrnoPipe:           "EPIPE",
	ErrnoRange:          "ERANGE",
	ErrnoRofs:           "EROFS",
	ErrnoSpipe:          "ESPIPE",
	ErrnoSrch:           "ESRCH",
	ErrnoStale:          "ESTALE",
	ErrnoTimedout:       "ETIMEDOUT",
	ErrnoTxtbsy:         "ETXTBSY",
	ErrnoXdev:           "EXDEV",
	ErrnoNotcapable:     "ENOTCAPABLE",
}

func (e Errno) String() string {
	if s, ok := errnoNames[e]; ok {
		return s
	}
	return fmt.Sprintf("Errno(%d)", uint16(e))
}

func (e Errno) Error() string {
	return e.String()
}

// errnoFromOS translates standard Go and operating system errors into WASI Errno.
// pathEscapes reports whether err is an [os.Root]'s refusal of a path that
// leaves it. The os package does not export that error, only its text.
func pathEscapes(err error) bool {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		err = le.Err
	}
	return err != nil && err.Error() == "path escapes from parent"
}

func errnoFromOS(err error) Errno {
	if err == nil {
		return ErrnoSuccess
	}
	if errors.Is(err, io.EOF) {
		return ErrnoSuccess
	}
	if pathEscapes(err) {
		return ErrnoNotcapable
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist) {
		return ErrnoNoent
	}
	if errors.Is(err, os.ErrExist) || errors.Is(err, fs.ErrExist) {
		return ErrnoExist
	}
	if errors.Is(err, os.ErrPermission) || errors.Is(err, fs.ErrPermission) {
		return ErrnoPerm
	}
	if errors.Is(err, os.ErrClosed) || errors.Is(err, fs.ErrClosed) {
		return ErrnoBadf
	}
	if errors.Is(err, os.ErrInvalid) || errors.Is(err, fs.ErrInvalid) {
		return ErrnoInval
	}

	if errno, ok := errnoFromSyscall(err); ok {
		return errno
	}
	if errors.Is(err, errors.ErrUnsupported) {
		return ErrnoNotsup
	}

	return ErrnoIo
}

// ClockID represents WASI clock identifiers.
type ClockID uint32

const (
	ClockRealtime         ClockID = 0
	ClockMonotonic        ClockID = 1
	ClockProcessCPUTimeID ClockID = 2
	ClockThreadCPUTimeID  ClockID = 3
)

// Filetype identifies file types in WASI.
type Filetype uint8

const (
	FiletypeUnknown         Filetype = 0
	FiletypeBlockDevice     Filetype = 1
	FiletypeCharacterDevice Filetype = 2
	FiletypeDirectory       Filetype = 3
	FiletypeRegularFile     Filetype = 4
	FiletypeSocketDgram     Filetype = 5
	FiletypeSocketStream    Filetype = 6
	FiletypeSymbolicLink    Filetype = 7
)

// Rights bitmask flags representing capabilities on file descriptors.
type Rights uint64

const (
	RightFDDatasync           Rights = 1 << 0
	RightFDRead               Rights = 1 << 1
	RightFDSeek               Rights = 1 << 2
	RightFDStatSetFlags       Rights = 1 << 3
	RightFDSync               Rights = 1 << 4
	RightFDTell               Rights = 1 << 5
	RightFDWrite              Rights = 1 << 6
	RightFDAdvise             Rights = 1 << 7
	RightFDAllocate           Rights = 1 << 8
	RightPathCreateDirectory  Rights = 1 << 9
	RightPathCreateFile       Rights = 1 << 10
	RightPathLinkSource       Rights = 1 << 11
	RightPathLinkTarget       Rights = 1 << 12
	RightPathOpen             Rights = 1 << 13
	RightFDReaddir            Rights = 1 << 14
	RightPathReadlink         Rights = 1 << 15
	RightPathRenameSource     Rights = 1 << 16
	RightPathRenameTarget     Rights = 1 << 17
	RightPathFilestatGet      Rights = 1 << 18
	RightPathFilestatSetSize  Rights = 1 << 19
	RightPathFilestatSetTimes Rights = 1 << 20
	RightFDFilestatGet        Rights = 1 << 21
	RightFDFilestatSetSize    Rights = 1 << 22
	RightFDFilestatSetTimes   Rights = 1 << 23
	RightPathSymlink          Rights = 1 << 24
	RightPathRemoveDirectory  Rights = 1 << 25
	RightPathUnlinkFile       Rights = 1 << 26
	RightPollFDReadwrite      Rights = 1 << 27
	RightSockShutdown         Rights = 1 << 28
	RightSockAccept           Rights = 1 << 29

	RightsAll Rights = (1 << 30) - 1

	RightsDirectory Rights = RightPathCreateDirectory | RightPathCreateFile |
		RightPathLinkSource | RightPathLinkTarget | RightPathOpen |
		RightFDReaddir | RightPathReadlink | RightPathRenameSource |
		RightPathRenameTarget | RightPathFilestatGet | RightPathFilestatSetTimes |
		RightFDFilestatGet | RightFDFilestatSetTimes |
		RightPathSymlink | RightPathRemoveDirectory | RightPathUnlinkFile |
		RightFDStatSetFlags | RightFDSync

	RightsRegularFile Rights = RightFDDatasync | RightFDRead | RightFDSeek |
		RightFDStatSetFlags | RightFDSync | RightFDTell | RightFDWrite |
		RightFDAdvise | RightFDAllocate | RightPathFilestatGet |
		RightPathFilestatSetSize | RightPathFilestatSetTimes |
		RightFDFilestatGet | RightFDFilestatSetSize | RightFDFilestatSetTimes |
		RightPollFDReadwrite

	RightsTTY Rights = RightFDRead | RightFDWrite | RightFDSync | RightFDDatasync | RightFDFilestatGet
)

// Fdflags bitmask flags for file descriptors.
type Fdflags uint16

const (
	FDAppend   Fdflags = 1 << 0
	FDDsync    Fdflags = 1 << 1
	FDNonblock Fdflags = 1 << 2
	FDRsync    Fdflags = 1 << 3
	FDSync     Fdflags = 1 << 4
)

// Oflags bitmask flags for path_open.
type Oflags uint16

const (
	OCreat     Oflags = 1 << 0
	ODirectory Oflags = 1 << 1
	OExcl      Oflags = 1 << 2
	OTrunc     Oflags = 1 << 3
)

// Fstflags bitmask flags for filestat_set_times.
type Fstflags uint16

const (
	FstflagsAtim    Fstflags = 1 << 0
	FstflagsAtimNow Fstflags = 1 << 1
	FstflagsMtim    Fstflags = 1 << 2
	FstflagsMtimNow Fstflags = 1 << 3
)

// Lookupflags bitmask flags.
type Lookupflags uint32

const (
	LookupSymlinkFollow Lookupflags = 1 << 0
)

// Whence for fd_seek.
type Whence uint8

const (
	WhenceSet Whence = 0
	WhenceCur Whence = 1
	WhenceEnd Whence = 2
)

// Preopentype for fd_prestat_get.
type Preopentype uint8

const (
	PreopenDir Preopentype = 0
)

// ExitError represents process termination invoked via proc_exit(code).
type ExitError struct {
	Code uint32
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("wasi: exit code %d", e.Code)
}

// ExitCode returns the exit code as a signed int (e.g. for os.Exit).
func (e *ExitError) ExitCode() int {
	return int(int32(e.Code))
}

// ExitCode extracts the exit code if err is an *ExitError.
func ExitCode(err error) (int, bool) {
	if err == nil {
		return 0, false
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), true
	}
	return 0, false
}

// IsCleanExit returns true if err is nil or an *ExitError with Code == 0.
func IsCleanExit(err error) bool {
	if err == nil {
		return true
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code == 0
	}
	return false
}
