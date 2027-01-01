package wasi

import (
	"fmt"
	"io"
	"time"

	"github.com/hxkhan/max/rt"
)

// Context encapsulates runtime state (file descriptors, arguments, environment variables, clocks)
// for an active WASI guest execution.
//
// An instance uses the Context its data (Instance.SetData, InstanceConfig.Data) holds,
// and otherwise the default one Register returned. To keep data of your own on an
// instance as well, store a value with a method WASIContext() *Context, which the WASI
// functions call to find the instance's Context.
type Context struct {
	table          *fdTable
	args           []string
	env            []string
	randSource     io.Reader
	wallClock      func() time.Time
	monotonicClock func() int64
}

// NewContext creates an isolated WASI execution context from cfg.
func NewContext(cfg Config) (*Context, error) {
	tbl, err := newFDTable(cfg)
	if err != nil {
		return nil, err
	}

	wall := cfg.WallClock
	if wall == nil {
		wall = time.Now
	}
	mono := cfg.MonotonicClock
	if mono == nil {
		mono = func() int64 {
			return time.Since(monotonicStart).Nanoseconds()
		}
	}
	randSrc := cfg.RandSource
	if randSrc == nil {
		randSrc = DefaultConfig().RandSource
	}

	return &Context{
		table:          tbl,
		args:           cfg.Args,
		env:            cfg.Env,
		randSource:     randSrc,
		wallClock:      wall,
		monotonicClock: mono,
	}, nil
}

// Reset closes the file descriptors the guest opened, for an instance that is reset
// and used again.
func (c *Context) Reset() error {
	c.table.reset()
	return nil
}

// ResetWithConfig clears dynamic file descriptors and updates args, env, or streams from cfg.
func (c *Context) ResetWithConfig(cfg Config) error {
	c.table.reset()
	c.args = cfg.Args
	c.env = cfg.Env
	if cfg.Stdin != nil {
		c.table.fds[0].reader = cfg.Stdin
		c.table.fds[0].input = &inputStream{r: cfg.Stdin}
	}
	if cfg.Stdout != nil {
		c.table.fds[1].writer = cfg.Stdout
	}
	if cfg.Stderr != nil {
		c.table.fds[2].writer = cfg.Stderr
	}
	return nil
}

// Close closes all open guest file descriptors managed by this context.
func (c *Context) Close() error {
	c.table.closeAll()
	return nil
}

func resolveContext(caller *rt.Caller, defaultCtx *Context) *Context {
	if d := caller.Data(); d != nil {
		if ctx, ok := d.(*Context); ok {
			return ctx
		}
		if holder, ok := d.(interface{ WASIContext() *Context }); ok {
			return holder.WASIContext()
		}
	}
	return defaultCtx
}

// Run executes the module instance's exported "_start" function as a WASI command.
// If the program terminates normally or calls proc_exit(0), it returns (0, nil).
// If it calls proc_exit(n) with n != 0, it returns (n, err).
func Run(inst *rt.Instance) (int, error) {
	startFn := inst.Func("_start")
	if startFn == nil {
		return -1, fmt.Errorf("wasi: exported function \"_start\" not found")
	}

	_, err := startFn.Call0()
	if err == nil {
		return 0, nil
	}

	if code, ok := ExitCode(err); ok {
		if code == 0 {
			return 0, nil
		}
		return code, err
	}
	return -1, err
}

// Host is where Register defines the WASI host module: an *rt.Runtime, or a *max.Engine.
type Host interface {
	NewHostModule(name string) *rt.HostModule
}

// Register registers all WASI Preview 1 host functions into eng under the module name "wasi_snapshot_preview1".
// The Context it returns, made from cfg, serves every instance whose data holds no
// Context of its own (see Context).
func Register(eng Host, cfg Config) (*Context, error) {
	defaultCtx, err := NewContext(cfg)
	if err != nil {
		return nil, fmt.Errorf("wasi context: %w", err)
	}

	hm := eng.NewHostModule(ModuleName)

	i32 := rt.ValTypeI32
	i64 := rt.ValTypeI64

	// Helper for registering host funcs
	reg := func(name string, params, results []rt.ValType, fn rt.HostFunc) {
		hm.ExportFunc(name, params, results, fn)
	}

	// Process & Environment
	reg("args_sizes_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.argsSizesGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("args_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.argsGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("environ_sizes_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.environSizesGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("environ_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.environGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("proc_exit", []rt.ValType{i32}, nil, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.procExit(caller, uint32(args[0])))
	})
	reg("proc_raise", []rt.ValType{i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.procRaise(caller, uint32(args[0])))
	})
	reg("sched_yield", nil, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.schedYield(caller))
	})

	// Clocks, Random & Polling
	reg("clock_res_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.clockResGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("clock_time_get", []rt.ValType{i32, i64, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.clockTimeGet(caller, uint32(args[0]), args[1], uint32(args[2])))
	})
	reg("random_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.randomGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("poll_oneoff", []rt.ValType{i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pollOneoff(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3])))
	})

	// File Descriptors (fd_*)
	reg("fd_write", []rt.ValType{i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdWrite(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3])))
	})
	reg("fd_read", []rt.ValType{i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdRead(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3])))
	})
	reg("fd_pwrite", []rt.ValType{i32, i32, i32, i64, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdPwrite(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), args[3], uint32(args[4])))
	})
	reg("fd_pread", []rt.ValType{i32, i32, i32, i64, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdPread(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), args[3], uint32(args[4])))
	})
	reg("fd_seek", []rt.ValType{i32, i64, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdSeek(caller, uint32(args[0]), int64(args[1]), uint32(args[2]), uint32(args[3])))
	})
	reg("fd_tell", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdTell(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("fd_close", []rt.ValType{i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdClose(caller, uint32(args[0])))
	})
	reg("fd_sync", []rt.ValType{i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdSync(caller, uint32(args[0])))
	})
	reg("fd_datasync", []rt.ValType{i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdDatasync(caller, uint32(args[0])))
	})
	reg("fd_advise", []rt.ValType{i32, i64, i64, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdAdvise(caller, uint32(args[0]), args[1], args[2], uint32(args[3])))
	})
	reg("fd_allocate", []rt.ValType{i32, i64, i64}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdAllocate(caller, uint32(args[0]), args[1], args[2]))
	})
	reg("fd_renumber", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdRenumber(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("fd_fdstat_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdFdstatGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("fd_fdstat_set_flags", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdFdstatSetFlags(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("fd_fdstat_set_rights", []rt.ValType{i32, i64, i64}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdFdstatSetRights(caller, uint32(args[0]), args[1], args[2]))
	})
	reg("fd_filestat_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdFilestatGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("fd_filestat_set_size", []rt.ValType{i32, i64}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdFilestatSetSize(caller, uint32(args[0]), args[1]))
	})
	reg("fd_filestat_set_times", []rt.ValType{i32, i64, i64, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdFilestatSetTimes(caller, uint32(args[0]), args[1], args[2], uint32(args[3])))
	})
	reg("fd_prestat_get", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdPrestatGet(caller, uint32(args[0]), uint32(args[1])))
	})
	reg("fd_prestat_dir_name", []rt.ValType{i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdPrestatDirName(caller, uint32(args[0]), uint32(args[1]), uint32(args[2])))
	})
	reg("fd_readdir", []rt.ValType{i32, i32, i32, i64, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.fdReaddir(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), args[3], uint32(args[4])))
	})

	// Path Operations (path_*)
	reg("path_open", []rt.ValType{i32, i32, i32, i32, i32, i64, i64, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathOpen(caller,
			uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]),
			uint32(args[4]), args[5], args[6], uint32(args[7]), uint32(args[8]),
		))
	})
	reg("path_filestat_get", []rt.ValType{i32, i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathFilestatGet(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), uint32(args[4])))
	})
	reg("path_filestat_set_times", []rt.ValType{i32, i32, i32, i32, i64, i64, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathFilestatSetTimes(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), args[4], args[5], uint32(args[6])))
	})
	reg("path_create_directory", []rt.ValType{i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathCreateDirectory(caller, uint32(args[0]), uint32(args[1]), uint32(args[2])))
	})
	reg("path_remove_directory", []rt.ValType{i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathRemoveDirectory(caller, uint32(args[0]), uint32(args[1]), uint32(args[2])))
	})
	reg("path_unlink_file", []rt.ValType{i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathUnlinkFile(caller, uint32(args[0]), uint32(args[1]), uint32(args[2])))
	})
	reg("path_rename", []rt.ValType{i32, i32, i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathRename(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), uint32(args[4]), uint32(args[5])))
	})
	reg("path_readlink", []rt.ValType{i32, i32, i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathReadlink(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), uint32(args[4]), uint32(args[5])))
	})
	reg("path_link", []rt.ValType{i32, i32, i32, i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathLink(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), uint32(args[4]), uint32(args[5]), uint32(args[6])))
	})
	reg("path_symlink", []rt.ValType{i32, i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.pathSymlink(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), uint32(args[4])))
	})

	// Socket Operations (sock_*)
	reg("sock_accept", []rt.ValType{i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.sockAccept(caller, uint32(args[0]), uint32(args[1]), uint32(args[2])))
	})
	reg("sock_recv", []rt.ValType{i32, i32, i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.sockRecv(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), uint32(args[4]), uint32(args[5])))
	})
	reg("sock_send", []rt.ValType{i32, i32, i32, i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.sockSend(caller, uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3]), uint32(args[4])))
	})
	reg("sock_shutdown", []rt.ValType{i32, i32}, []rt.ValType{i32}, func(caller *rt.Caller, args []uint64) uint64 {
		ctx := resolveContext(caller, defaultCtx)
		return uint64(ctx.sockShutdown(caller, uint32(args[0]), uint32(args[1])))
	})

	return defaultCtx, nil
}
