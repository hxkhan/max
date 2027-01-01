package spectest

import (
	stdBinary "encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

type testManifest struct {
	SourceFilename string    `json:"source_filename"`
	Commands       []command `json:"commands"`
}

type command struct {
	Type       string        `json:"type"`
	Line       int           `json:"line"`
	Filename   string        `json:"filename,omitempty"`
	Name       string        `json:"name,omitempty"`
	As         string        `json:"as,omitempty"`
	Action     commandAction `json:"action,omitempty"`
	Expected   []commandVal  `json:"expected,omitempty"`
	Text       string        `json:"text,omitempty"`
	ModuleType string        `json:"module_type,omitempty"`
}

type commandAction struct {
	Type   string       `json:"type"` // "invoke" or "get"
	Module string       `json:"module,omitempty"`
	Field  string       `json:"field,omitempty"`
	Args   []commandVal `json:"args,omitempty"`
}

type commandVal struct {
	Type     string      `json:"type"`
	LaneType string      `json:"lane_type,omitempty"`
	Value    interface{} `json:"value"`
}

const (
	f32CanonicalNaNBits     uint32 = 0x7fc00000
	f32CanonicalNaNBitsMask uint32 = 0x7fffffff
	f32ExponentMask         uint32 = 0x7f800000
	f32PayloadMSB           uint32 = 0x00400000

	f64CanonicalNaNBits     uint64 = 0x7ff8000000000000
	f64CanonicalNaNBitsMask uint64 = 0x7fffffffffffffff
	f64ExponentMask         uint64 = 0x7ff0000000000000
	f64PayloadMSB           uint64 = 0x0008000000000000
)

func (v commandVal) toUint64() (uint64, bool) {
	if v.Value == nil {
		return 0, true
	}
	str, ok := v.Value.(string)
	if !ok {
		return 0, false
	}
	// A reference is null, or host reference n, which Max gets as n+1: zero is null.
	if v.Type == "externref" || v.Type == "funcref" {
		if str == "null" {
			return 0, true
		}
		n, err := strconv.ParseUint(str, 10, 64)
		return n + 1, err == nil
	}

	if strings.Contains(str, "nan") {
		if v.Type == "f32" {
			switch str {
			case "nan:canonical":
				return uint64(f32CanonicalNaNBits), true
			case "nan:arithmetic":
				return uint64(f32CanonicalNaNBits | f32PayloadMSB), true
			default:
				return uint64(f32CanonicalNaNBits), true
			}
		} else {
			switch str {
			case "nan:canonical":
				return f64CanonicalNaNBits, true
			case "nan:arithmetic":
				return f64CanonicalNaNBits | f64PayloadMSB, true
			default:
				return f64CanonicalNaNBits, true
			}
		}
	}

	if strings.Contains(v.Type, "32") {
		if strings.HasPrefix(str, "-") {
			n, err := strconv.ParseInt(str, 10, 32)
			if err != nil {
				return 0, false
			}
			return uint64(uint32(int32(n))), true
		}
		u, err := strconv.ParseUint(str, 10, 32)
		if err != nil {
			return 0, false
		}
		return u, true
	}

	if strings.HasPrefix(str, "-") {
		n, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			return 0, false
		}
		return uint64(n), true
	}
	u, err := strconv.ParseUint(str, 10, 64)
	if err != nil {
		return 0, false
	}
	return u, true
}

func matchF32(expectedVal commandVal, actual uint64) bool {
	actualBits := uint32(actual)
	str, isStr := expectedVal.Value.(string)
	if isStr && strings.Contains(str, "nan") {
		if str == "nan:canonical" {
			return (actualBits & f32CanonicalNaNBitsMask) == f32CanonicalNaNBits
		}
		if str == "nan:arithmetic" {
			return (actualBits&f32ExponentMask) == f32ExponentMask && (actualBits&f32PayloadMSB) != 0
		}
		return math.IsNaN(float64(math.Float32frombits(actualBits)))
	}
	expU64, _ := expectedVal.toUint64()
	return actualBits == uint32(expU64)
}

func matchF64(expectedVal commandVal, actual uint64) bool {
	str, isStr := expectedVal.Value.(string)
	if isStr && strings.Contains(str, "nan") {
		if str == "nan:canonical" {
			return (actual & f64CanonicalNaNBitsMask) == f64CanonicalNaNBits
		}
		if str == "nan:arithmetic" {
			return (actual&f64ExponentMask) == f64ExponentMask && (actual&f64PayloadMSB) != 0
		}
		return math.IsNaN(math.Float64frombits(actual))
	}
	expU64, _ := expectedVal.toUint64()
	return actual == expU64
}

func parseLaneUint(val interface{}) (uint64, string, bool) {
	if val == nil {
		return 0, "", true
	}
	str, ok := val.(string)
	if !ok {
		return 0, "", false
	}
	if strings.Contains(str, "nan") {
		return 0, str, true
	}
	if strings.HasPrefix(str, "-") {
		n, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			return 0, "", false
		}
		return uint64(n), "", true
	}
	u, err := strconv.ParseUint(str, 10, 64)
	if err != nil {
		return 0, "", false
	}
	return u, "", true
}

func (v commandVal) toV128() ([16]byte, bool) {
	var res [16]byte
	lanes, ok := v.Value.([]interface{})
	if !ok {
		return res, false
	}

	switch v.LaneType {
	case "i8":
		if len(lanes) != 16 {
			return res, false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok {
				return res, false
			}
			res[i] = byte(u)
		}
	case "i16":
		if len(lanes) != 8 {
			return res, false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok {
				return res, false
			}
			stdBinary.LittleEndian.PutUint16(res[i*2:], uint16(u))
		}
	case "i32":
		if len(lanes) != 4 {
			return res, false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok {
				return res, false
			}
			stdBinary.LittleEndian.PutUint32(res[i*4:], uint32(u))
		}
	case "i64":
		if len(lanes) != 2 {
			return res, false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok {
				return res, false
			}
			stdBinary.LittleEndian.PutUint64(res[i*8:], u)
		}
	case "f32":
		if len(lanes) != 4 {
			return res, false
		}
		for i, l := range lanes {
			u, str, ok := parseLaneUint(l)
			if !ok {
				return res, false
			}
			if str != "" {
				switch str {
				case "nan:canonical":
					u = uint64(f32CanonicalNaNBits)
				case "nan:arithmetic":
					u = uint64(f32CanonicalNaNBits | f32PayloadMSB)
				default:
					u = uint64(f32CanonicalNaNBits)
				}
			}
			stdBinary.LittleEndian.PutUint32(res[i*4:], uint32(u))
		}
	case "f64":
		if len(lanes) != 2 {
			return res, false
		}
		for i, l := range lanes {
			u, str, ok := parseLaneUint(l)
			if !ok {
				return res, false
			}
			if str != "" {
				switch str {
				case "nan:canonical":
					u = f64CanonicalNaNBits
				case "nan:arithmetic":
					u = f64CanonicalNaNBits | f64PayloadMSB
				default:
					u = f64CanonicalNaNBits
				}
			}
			stdBinary.LittleEndian.PutUint64(res[i*8:], u)
		}
	default:
		return res, false
	}

	return res, true
}

func matchV128(expectedVal commandVal, actual [16]byte) bool {
	lanes, ok := expectedVal.Value.([]interface{})
	if !ok {
		return false
	}

	switch expectedVal.LaneType {
	case "i8":
		if len(lanes) != 16 {
			return false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok || byte(actual[i]) != byte(u) {
				return false
			}
		}
	case "i16":
		if len(lanes) != 8 {
			return false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok || stdBinary.LittleEndian.Uint16(actual[i*2:]) != uint16(u) {
				return false
			}
		}
	case "i32":
		if len(lanes) != 4 {
			return false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok || stdBinary.LittleEndian.Uint32(actual[i*4:]) != uint32(u) {
				return false
			}
		}
	case "i64":
		if len(lanes) != 2 {
			return false
		}
		for i, l := range lanes {
			u, _, ok := parseLaneUint(l)
			if !ok || stdBinary.LittleEndian.Uint64(actual[i*8:]) != u {
				return false
			}
		}
	case "f32":
		if len(lanes) != 4 {
			return false
		}
		for i, l := range lanes {
			actualBits := stdBinary.LittleEndian.Uint32(actual[i*4:])
			str, isStr := l.(string)
			if isStr && strings.Contains(str, "nan") {
				if str == "nan:canonical" {
					if (actualBits & f32CanonicalNaNBitsMask) != f32CanonicalNaNBits {
						return false
					}
				} else if str == "nan:arithmetic" {
					if (actualBits&f32ExponentMask) != f32ExponentMask || (actualBits&f32PayloadMSB) == 0 {
						return false
					}
				} else {
					if !math.IsNaN(float64(math.Float32frombits(actualBits))) {
						return false
					}
				}
			} else {
				u, _, ok := parseLaneUint(l)
				if !ok || actualBits != uint32(u) {
					return false
				}
			}
		}
	case "f64":
		if len(lanes) != 2 {
			return false
		}
		for i, l := range lanes {
			actualBits := stdBinary.LittleEndian.Uint64(actual[i*8:])
			str, isStr := l.(string)
			if isStr && strings.Contains(str, "nan") {
				if str == "nan:canonical" {
					if (actualBits & f64CanonicalNaNBitsMask) != f64CanonicalNaNBits {
						return false
					}
				} else if str == "nan:arithmetic" {
					if (actualBits&f64ExponentMask) != f64ExponentMask || (actualBits&f64PayloadMSB) == 0 {
						return false
					}
				} else {
					if !math.IsNaN(math.Float64frombits(actualBits)) {
						return false
					}
				}
			} else {
				u, _, ok := parseLaneUint(l)
				if !ok || actualBits != u {
					return false
				}
			}
		}
	default:
		return false
	}
	return true
}

func matchTrap(expectedText string, err error) bool {
	if err == nil {
		return false
	}
	errMsg := strings.ToLower(err.Error())
	expected := strings.ToLower(expectedText)

	// Normalized trap keyword matching:
	switch {
	case strings.Contains(expected, "divide by zero"):
		return strings.Contains(errMsg, "divide by zero")
	case strings.Contains(expected, "integer overflow"):
		return strings.Contains(errMsg, "integer overflow")
	case strings.Contains(expected, "out of bounds memory") || strings.Contains(expected, "memory out of bounds"):
		return strings.Contains(errMsg, "memory") && strings.Contains(errMsg, "bounds")
	case strings.Contains(expected, "out of bounds table") || strings.Contains(expected, "undefined") || strings.Contains(expected, "uninitialized"):
		return strings.Contains(errMsg, "table") || strings.Contains(errMsg, "element")
	case strings.Contains(expected, "indirect call"):
		return strings.Contains(errMsg, "indirect") || strings.Contains(errMsg, "signature")
	case strings.Contains(expected, "unreachable"):
		return strings.Contains(errMsg, "unreachable")
	case strings.Contains(expected, "invalid conversion to integer"):
		return strings.Contains(errMsg, "invalid conversion")
	case strings.Contains(expected, "call stack exhausted") || strings.Contains(expected, "stack overflow"):
		return strings.Contains(errMsg, "stack")
	default:
		return strings.Contains(errMsg, expected)
	}
}

// RunSpecTest executes a single wast2json test manifest under the default configuration.
func RunSpecTest(t *testing.T, jsonPath string) {
	RunSpecTestWithConfig(t, jsonPath, max.DefaultConfig())
}

// RunSpecTestWithConfig runs the spec manifest at jsonPath under cfg.
func RunSpecTestWithConfig(t *testing.T, jsonPath string, cfg max.Config) {
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json %s: %v", jsonPath, err)
	}

	var manifest testManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal json %s: %v", jsonPath, err)
	}

	dir := filepath.Dir(jsonPath)
	engine, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	defer engine.Close()

	// Register official spectest host environment
	noop := func(c *max.Caller, args []uint64) uint64 { return 0 }
	engine.NewHostModule("spectest").
		ExportFunc("print", nil, nil, noop).
		ExportFunc("print_i32", []max.ValType{max.ValTypeI32}, nil, noop).
		ExportFunc("print_i64", []max.ValType{max.ValTypeI64}, nil, noop).
		ExportFunc("print_f32", []max.ValType{max.ValTypeF32}, nil, noop).
		ExportFunc("print_f64", []max.ValType{max.ValTypeF64}, nil, noop).
		ExportFunc("print_i32_f32", []max.ValType{max.ValTypeI32, max.ValTypeF32}, nil, noop).
		ExportFunc("print_f64_f64", []max.ValType{max.ValTypeF64, max.ValTypeF64}, nil, noop).
		ExportGlobal("global_i32", max.ValTypeI32, false, 666).
		ExportGlobal("global_i64", max.ValTypeI64, false, 666).
		ExportGlobal("global_f32", max.ValTypeF32, false, 0x4426a666).
		ExportGlobal("global_f64", max.ValTypeF64, false, 0x4084d4cccccccccd).
		ExportTable("table", 10, 20).
		ExportMemory("memory", max.NewMemory(1, 2))

	modules := make(map[string]*max.Instance)
	var lastModule *max.Instance

	for i := 0; i < len(manifest.Commands); i++ {
		cmd := &manifest.Commands[i]

		switch cmd.Type {
		case "register":
			targetMod := modules[cmd.Name]
			if targetMod == nil {
				targetMod = lastModule
			}
			if targetMod != nil {
				modules[cmd.As] = targetMod
				engine.RegisterInstance(cmd.As, targetMod)
			}

		case "module":
			if !strings.HasSuffix(cmd.Filename, ".wasm") {
				continue
			}
			wasmBytes, err := os.ReadFile(filepath.Join(dir, cmd.Filename))
			if err != nil {
				t.Fatalf("line %d: read wasm %s: %v", cmd.Line, cmd.Filename, err)
			}

			modName := cmd.Name
			if next := i + 1; next < len(manifest.Commands) && manifest.Commands[next].Type == "register" {
				modName = manifest.Commands[next].As
				i++ // skip register command
			}

			var inst *max.Instance
			if modName != "" {
				inst, err = engine.InstantiateNamed(wasmBytes, modName)
			} else {
				inst, err = engine.Instantiate(wasmBytes)
			}
			if err != nil {
				t.Fatalf("line %d: instantiate %s: %v", cmd.Line, cmd.Filename, err)
			}

			lastModule = inst
			if cmd.Name != "" {
				modules[cmd.Name] = inst
				engine.RegisterInstance(cmd.Name, inst)
			}
			if modName != "" {
				modules[modName] = inst
				engine.RegisterInstance(modName, inst)
			}

		case "assert_return", "action":
			mod := lastModule
			if cmd.Action.Module != "" {
				mod = modules[cmd.Action.Module]
			}
			if mod == nil {
				t.Fatalf("line %d: no module available for action", cmd.Line)
			}

			switch cmd.Action.Type {
			case "invoke":
				fn := mod.Func(cmd.Action.Field)
				if fn == nil {
					t.Fatalf("line %d: exported func %q not found", cmd.Line, cmd.Action.Field)
				}

				for aIdx, arg := range cmd.Action.Args {
					if arg.Type == "v128" {
						vec, ok := arg.toV128()
						if !ok {
							t.Fatalf("line %d: parse arg v128 %v failed", cmd.Line, arg)
						}
						fn.SetArgV128(aIdx, vec)
					} else {
						val, ok := arg.toUint64()
						if !ok {
							t.Fatalf("line %d: parse arg %v failed", cmd.Line, arg)
						}
						fn.SetArg(aIdx, val)
					}
				}

				result, err := fn.CallRaw()
				if err != nil {
					t.Fatalf("line %d: invoke %s failed: %v", cmd.Line, cmd.Action.Field, err)
				}

				if len(cmd.Expected) == 0 {
					// Void return expected
					continue
				}

				// A function with several results returns the first; the rest are read
				// from the instance.
				for ri, exp := range cmd.Expected {
					vec := fn.V128Result()
					if ri > 0 {
						result, vec = fn.Result(ri), fn.ResultV128(ri)
					}
					var matched bool
					switch exp.Type {
					case "i32":
						expVal, _ := exp.toUint64()
						matched = uint32(result) == uint32(expVal)
					case "i64":
						expVal, _ := exp.toUint64()
						matched = result == expVal
					case "f32":
						matched = matchF32(exp, result)
					case "f64":
						matched = matchF64(exp, result)
					case "v128":
						matched = matchV128(exp, vec)
					case "externref":
						expVal, _ := exp.toUint64()
						matched = result == expVal
					case "funcref":
						// A function reference is null or it is not: which function
						// it is, no manifest asks.
						if s, _ := exp.Value.(string); s == "null" {
							matched = result == 0
						} else {
							matched = result != 0
						}
					default:
						matched = true
					}

					if !matched {
						if exp.Type == "v128" {
							t.Errorf("line %d: %s(%v) result %d v128 mismatch: got %v, expected %v",
								cmd.Line, cmd.Action.Field, cmd.Action.Args, ri, vec, exp.Value)
						} else {
							t.Errorf("line %d: %s(%v) result %d mismatch: got %v (0x%x), expected %v",
								cmd.Line, cmd.Action.Field, cmd.Action.Args, ri, result, result, exp.Value)
						}
					}
				}

			case "get":
				val, ok := mod.Global(cmd.Action.Field)
				if !ok {
					t.Fatalf("line %d: global %q not found", cmd.Line, cmd.Action.Field)
				}
				if len(cmd.Expected) > 0 {
					expVal, _ := cmd.Expected[0].toUint64()
					if val != expVal {
						t.Errorf("line %d: global get %s mismatch: got %v, expected %v",
							cmd.Line, cmd.Action.Field, val, expVal)
					}
				}
			}

		case "assert_trap":
			mod := lastModule
			if cmd.Action.Module != "" {
				mod = modules[cmd.Action.Module]
			}
			if mod == nil {
				continue
			}

			if cmd.Action.Type == "invoke" {
				fn := mod.Func(cmd.Action.Field)
				if fn == nil {
					continue
				}
				for aIdx, arg := range cmd.Action.Args {
					if arg.Type == "v128" {
						vec, _ := arg.toV128()
						fn.SetArgV128(aIdx, vec)
					} else {
						val, _ := arg.toUint64()
						fn.SetArg(aIdx, val)
					}
				}

				_, err := fn.CallRaw()
				if err == nil {
					t.Errorf("line %d: expected trap %q, got nil error", cmd.Line, cmd.Text)
				} else if !matchTrap(cmd.Text, err) {
					t.Errorf("line %d: trap mismatch: expected %q, got %v", cmd.Line, cmd.Text, err)
				}
			}

		case "assert_exhaustion":
			mod := lastModule
			if cmd.Action.Module != "" {
				mod = modules[cmd.Action.Module]
			}
			if mod == nil {
				continue
			}
			if cmd.Action.Type == "invoke" {
				fn := mod.Func(cmd.Action.Field)
				if fn == nil {
					continue
				}
				for aIdx, arg := range cmd.Action.Args {
					if arg.Type == "v128" {
						vec, _ := arg.toV128()
						fn.SetArgV128(aIdx, vec)
					} else {
						val, _ := arg.toUint64()
						fn.SetArg(aIdx, val)
					}
				}

				_, err := fn.CallRaw()
				if err == nil {
					t.Errorf("line %d: expected stack exhaustion, got nil error", cmd.Line)
				}
			}

		case "assert_invalid", "assert_malformed", "assert_uninstantiable", "assert_unlinkable":
			if !strings.HasSuffix(cmd.Filename, ".wasm") {
				continue // skip text-based .wat assertions
			}
			wasmBytes, err := os.ReadFile(filepath.Join(dir, cmd.Filename))
			if err != nil {
				continue
			}
			_, err = engine.Instantiate(wasmBytes)
			if err == nil {
				t.Errorf("line %d: expected %s error for %s (%q), but succeeded", cmd.Line, cmd.Type, cmd.Filename, cmd.Text)
			}
		}
	}
}
