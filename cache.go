package max

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/imagebuild"
)

// The module cache keeps the image of every module an engine compiles in a directory
// (Config.CacheDir), and loads a module from there when it is compiled again: by another
// engine, or by another process, hours or months later. See docs/cache.md.
//
// An entry is the module's encoded image (see docs/aot.md) in a file named by its key,
// a hash of everything that decides the image: the module's bytes and name, the
// engine's configuration, and the compiler itself. Nothing else is recorded, so there
// is no index to keep consistent: a file is either a complete, checksummed image under
// the right name or it is ignored and replaced.

// cacheDirFromEnv is the cache directory of every engine whose Config names none.
var cacheDirFromEnv = os.Getenv("MAX_CACHE_DIR")

// CacheStats counts what an engine's module cache did.
type CacheStats struct {
	Hits   uint64 // modules loaded from the cache instead of compiled
	Misses uint64 // modules compiled because the cache did not have them
	Errors uint64 // entries that could not be used or written: corrupt, unreadable, disk full
}

type moduleCache struct {
	dir                  string
	prefix               []byte // what every key of this engine starts from
	limit                int64  // the most bytes of entries to keep; 0 for no limit
	hits, misses, errors atomic.Uint64

	// size is what the directory's entries came to when it was last listed, plus what
	// this engine has stored since: an estimate that says when listing it again is due.
	sizeMu sync.Mutex
	size   int64
	listed bool
}

const (
	// defaultCacheLimit is the limit of a cache whose Config names none.
	defaultCacheLimit = 1 << 30
	// A used entry's time is set to now only if it is older than this, so that a
	// program's starts do not write to the directory every time.
	cacheTouchAfter = time.Hour
	// A temporary file this old belongs to a process that died while writing it.
	cacheStaleTemp = time.Hour
	cacheSuffix    = ".maximg"
	cacheTempGlob  = "tmp-*"
)

// newModuleCache returns the cache in dir for an engine that compiles for arch, creating
// the directory if need be.
func newModuleCache(dir string, e *Engine, arch Arch) (*moduleCache, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("module cache: %w", err)
	}
	// Private to the user: an entry is native code that this process will run.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("module cache: %w", err)
	}

	// Several MAX_ variables change the code the compiler generates (MAX_DISABLE,
	// MAX_GUARD_PAGES, the MAX_DEBUG_ ones), so all of them are part of the key but for
	// the cache's own.
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "MAX_") && !strings.HasPrefix(kv, "MAX_CACHE_DIR=") {
			env = append(env, kv)
		}
	}
	slices.Sort(env)

	h := sha256.New()
	fmt.Fprintf(h, "max module cache 1\nimage %d\nabi %016x\ncompiler %016x\narch %v\nguard pages %v\nirgen %+v\ncompiler %+v\nenv %q\n",
		image.Version, abi.Hash, imagebuild.SourceHash, arch, e.guardPages, e.cfg.irGenOptions(), e.cfg.compilerOptions(), env)
	limit := e.cfg.CacheMaxBytes
	if limit == 0 {
		limit = defaultCacheLimit
	}
	return &moduleCache{dir: dir, prefix: h.Sum(nil), limit: max(limit, 0)}, nil
}

// path returns the file of the entry for the module data compiled under name.
func (c *moduleCache) path(data []byte, name string) string {
	h := sha256.New()
	h.Write(c.prefix)
	fmt.Fprintf(h, "%d %s\n", len(name), name)
	h.Write(data)
	return filepath.Join(c.dir, hex.EncodeToString(h.Sum(nil))+cacheSuffix)
}

// load returns the module in the entry at path, or nil if there is none that loads: a
// missing, truncated or corrupt entry is a miss, and the caller's compile replaces it.
func (c *moduleCache) load(e *Engine, path string) *Module {
	enc, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			c.errors.Add(1)
		}
		c.misses.Add(1)
		return nil
	}
	m, err := e.Load(enc)
	if err != nil {
		// Whatever is wrong with it, compiling the module says so if it is wrong with
		// the module too (a CPU feature this machine lacks, say).
		c.errors.Add(1)
		c.misses.Add(1)
		return nil
	}
	c.hits.Add(1)
	// The entry's time is when it was last used, which is what trimming goes by.
	if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) > cacheTouchAfter {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return m
}

// store writes img's encoding as the entry at path. The file appears under its name
// only once it is complete: readers, in this process or another, see the whole entry or
// none. A failure costs the next start a compile and nothing else.
func (c *moduleCache) store(path string, img *image.Module) {
	f, err := os.CreateTemp(c.dir, cacheTempGlob)
	if err != nil {
		c.errors.Add(1)
		return
	}
	enc := image.Encode(img)
	_, err = f.Write(enc)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		c.errors.Add(1)
		return
	}
	c.trim(int64(len(enc)), path)
}

// trim keeps the cache within its limit after an entry of the given size was stored at
// path: it removes the entries used longest ago until the rest fit in nine tenths of
// the limit, so that the next few stores need no trimming. The entry just stored stays,
// whatever its size. Listing a large directory is slow, so trim lists it only when the
// estimate of its size says the limit may have been passed.
//
// Other processes may store, use and trim at the same time. An entry that one removes
// under another is a miss there, and a file that cannot be removed (on Windows, one that
// is being read) stays until the next trim.
func (c *moduleCache) trim(stored int64, path string) {
	if c.limit == 0 {
		return
	}
	c.sizeMu.Lock()
	defer c.sizeMu.Unlock()
	c.size += stored
	if c.listed && c.size <= c.limit {
		return
	}

	type entry struct {
		path string
		size int64
		used time.Time
	}
	var entries []entry
	var total int64
	files, err := os.ReadDir(c.dir)
	if err != nil {
		c.errors.Add(1)
		return
	}
	for _, f := range files {
		fi, err := f.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue // removed meanwhile, or not ours
		}
		p := filepath.Join(c.dir, f.Name())
		switch {
		case strings.HasSuffix(f.Name(), cacheSuffix):
			entries = append(entries, entry{p, fi.Size(), fi.ModTime()})
			total += fi.Size()
		case strings.HasPrefix(f.Name(), "tmp-") && time.Since(fi.ModTime()) > cacheStaleTemp:
			_ = os.Remove(p)
		}
	}
	if total > c.limit {
		slices.SortFunc(entries, func(a, b entry) int { return a.used.Compare(b.used) })
		for _, e := range entries {
			if total <= c.limit/10*9 {
				break
			}
			if e.path != path && os.Remove(e.path) == nil {
				total -= e.size
			}
		}
	}
	c.size, c.listed = total, true
}

// CacheStats returns what the engine's module cache has done so far; all zero for an
// engine without one.
func (e *Engine) CacheStats() CacheStats {
	if e.cache == nil {
		return CacheStats{}
	}
	return CacheStats{Hits: e.cache.hits.Load(), Misses: e.cache.misses.Load(), Errors: e.cache.errors.Load()}
}
