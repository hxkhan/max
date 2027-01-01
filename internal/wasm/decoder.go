package wasm

import (
	"bytes"
	encbin "encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

var (
	wasmMagic   = []byte{0x00, 0x61, 0x73, 0x6D}
	wasmVersion = []byte{0x01, 0x00, 0x00, 0x00}
)

// DecodeModule decodes a WASM binary byte slice into a Module AST.
// sectionOrder is the place of each section, by its ID, in the order a module's
// sections come in: the data count comes before the code.
var sectionOrder = [...]int{
	SectionType: 1, SectionImport: 2, SectionFunction: 3, SectionTable: 4, SectionMemory: 5,
	SectionGlobal: 6, SectionExport: 7, SectionStart: 8, SectionElement: 9, SectionDataCount: 10,
	SectionCode: 11, SectionData: 12,
}

func DecodeModule(data []byte, name string) (*Module, error) {
	if len(data) < 8 {
		return nil, errors.New("wasm: file too short")
	}
	if !bytes.Equal(data[:4], wasmMagic) {
		return nil, errors.New("wasm: invalid magic header")
	}
	if !bytes.Equal(data[4:8], wasmVersion) {
		return nil, errors.New("wasm: unsupported version")
	}

	r := bytes.NewReader(data[8:])
	mod := &Module{Name: name}
	lastSection := 0

	for r.Len() > 0 {
		secID, err := r.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}

		secSize, err := ReadVarUint32(r)
		if err != nil {
			return nil, fmt.Errorf("read section size for section %d: %w", secID, err)
		}
		// Every section but a custom one comes at most once, in a fixed order.
		if secID != SectionCustom {
			if int(secID) >= len(sectionOrder) || sectionOrder[secID] == 0 {
				return nil, fmt.Errorf("malformed section id: %d", secID)
			}
			if sectionOrder[secID] <= lastSection {
				return nil, fmt.Errorf("unexpected content after last section: section %d", secID)
			}
			lastSection = sectionOrder[secID]
		}

		if int(secSize) > r.Len() {
			return nil, fmt.Errorf("read section %d data: unexpected EOF", secID)
		}
		curOffset := len(data) - r.Len()
		secData := data[curOffset : curOffset+int(secSize)]
		if _, err := r.Seek(int64(secSize), io.SeekCurrent); err != nil {
			return nil, fmt.Errorf("seek section %d: %w", secID, err)
		}

		secReader := bytes.NewReader(secData)
		switch secID {
		case SectionType:
			if err := decodeTypeSection(secReader, mod); err != nil {
				return nil, fmt.Errorf("type section: %w", err)
			}
		case SectionImport:
			if err := decodeImportSection(secReader, mod); err != nil {
				return nil, fmt.Errorf("import section: %w", err)
			}
		case SectionFunction:
			if err := decodeFunctionSection(secReader, mod); err != nil {
				return nil, fmt.Errorf("function section: %w", err)
			}
		case SectionTable:
			if err := decodeTableSection(secReader, mod); err != nil {
				return nil, fmt.Errorf("table section: %w", err)
			}
		case SectionMemory:
			if err := decodeMemorySection(secReader, mod); err != nil {
				return nil, fmt.Errorf("memory section: %w", err)
			}
		case SectionGlobal:
			if err := decodeGlobalSection(secReader, mod); err != nil {
				return nil, fmt.Errorf("global section: %w", err)
			}
		case SectionExport:
			if err := decodeExportSection(secReader, mod); err != nil {
				return nil, fmt.Errorf("export section: %w", err)
			}
		case SectionElement:
			if err := decodeElementSection(secReader, mod); err != nil {
				return nil, fmt.Errorf("element section: %w", err)
			}
		case SectionCode:
			if err := decodeCodeSection(secReader, secData, mod); err != nil {
				return nil, fmt.Errorf("code section: %w", err)
			}
		case SectionData:
			if err := decodeDataSection(secReader, secData, mod); err != nil {
				return nil, fmt.Errorf("data section: %w", err)
			}
		case SectionStart:
			fnIdx, err := ReadVarUint32(secReader)
			if err != nil {
				return nil, fmt.Errorf("start section: %w", err)
			}
			mod.StartFunc = &fnIdx
		case SectionDataCount:
			count, err := ReadVarUint32(secReader)
			if err != nil {
				return nil, fmt.Errorf("data count section: %w", err)
			}
			mod.DataCount = &count
		case SectionCustom:
			customName, err := readString(secReader)
			if err != nil {
				return nil, fmt.Errorf("unexpected end")
			}
			if customName == "name" {
				_ = decodeNameSection(secReader, mod)
			}
		default:
			// Ignored for now (e.g. Start, other custom sections, etc.)
		}

		if secID != SectionCustom && secReader.Len() > 0 {
			return nil, fmt.Errorf("section size mismatch")
		}
	}
	if mod.DataCount != nil && int(*mod.DataCount) != len(mod.DataSegments) {
		return nil, fmt.Errorf("data count and data section have inconsistent lengths")
	}

	return mod, nil
}

// DecodeFile reads and decodes a WASM binary file from disk.
func DecodeFile(filename string) (*Module, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	return DecodeModule(data, filename)
}

func decodeTypeSection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Types = make([]FuncType, count)
	for i := uint32(0); i < count; i++ {
		form, err := r.ReadByte()
		if err != nil {
			return err
		}
		if form != 0x60 {
			return fmt.Errorf("type %d: expected func form 0x60, got 0x%02x", i, form)
		}

		paramCount, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if err := checkCount(r, paramCount); err != nil {
			return err
		}
		params := make([]ValType, paramCount)
		for p := uint32(0); p < paramCount; p++ {
			b, err := r.ReadByte()
			if err != nil {
				return err
			}
			if err := checkValType(b); err != nil {
				return err
			}
			params[p] = ValType(b)
		}

		resultCount, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		results := make([]ValType, resultCount)
		for res := uint32(0); res < resultCount; res++ {
			b, err := r.ReadByte()
			if err != nil {
				return err
			}
			if err := checkValType(b); err != nil {
				return err
			}
			results[res] = ValType(b)
		}

		mod.Types[i] = FuncType{
			Params:  params,
			Results: results,
		}
	}
	return nil
}

func decodeImportSection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Imports = make([]Import, count)
	for i := uint32(0); i < count; i++ {
		modLen, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if err := checkCount(r, modLen); err != nil {
			return err
		}
		modBytes := make([]byte, modLen)
		if _, err := io.ReadFull(r, modBytes); err != nil {
			return err
		}

		fieldLen, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if err := checkCount(r, fieldLen); err != nil {
			return err
		}
		fieldBytes := make([]byte, fieldLen)
		if _, err := io.ReadFull(r, fieldBytes); err != nil {
			return err
		}

		kind, err := r.ReadByte()
		if err != nil {
			return err
		}

		desc := ImportDesc{Kind: kind}
		switch kind {
		case ExternalKindFunc: // 0x00
			typeIdx, err := ReadVarUint32(r)
			if err != nil {
				return err
			}
			desc.TypeIndex = typeIdx
		case ExternalKindTable: // 0x01
			elemType, err := r.ReadByte()
			if err != nil {
				return err
			}
			if !ValType(elemType).IsRef() {
				return fmt.Errorf("malformed reference type: 0x%02x", elemType)
			}
			flags, err := readLimitsFlag(r)
			if err != nil {
				return err
			}
			min, err := ReadVarUint32(r)
			if err != nil {
				return err
			}
			var max uint32
			if flags&0x01 != 0 {
				max, err = ReadVarUint32(r)
				if err != nil {
					return err
				}
				if min > max {
					return fmt.Errorf("size minimum must not be greater than maximum")
				}
			}
			desc.Table = TableType{ElemType: elemType, Min: min, Max: max}
		case ExternalKindMemory: // 0x02
			flags, err := readLimitsFlag(r)
			if err != nil {
				return err
			}
			min, err := ReadVarUint32(r)
			if err != nil {
				return err
			}
			if min > 65536 {
				return fmt.Errorf("memory size must be at most 65536 pages (4GiB)")
			}
			var max uint32
			if flags&0x01 != 0 {
				max, err = ReadVarUint32(r)
				if err != nil {
					return err
				}
				if max > 65536 {
					return fmt.Errorf("memory size must be at most 65536 pages (4GiB)")
				}
				if min > max {
					return fmt.Errorf("size minimum must not be greater than maximum")
				}
			}
			desc.Memory = MemoryType{Min: min, Max: max}
		case ExternalKindGlobal: // 0x03
			valType, err := r.ReadByte()
			if err != nil {
				return err
			}
			mut, err := r.ReadByte()
			if err != nil {
				return err
			}
			if mut > 1 {
				return fmt.Errorf("invalid mutability: %d", mut)
			}
			if err := checkValType(valType); err != nil {
				return err
			}
			desc.Global = GlobalType{Type: ValType(valType), Mutable: mut != 0}
		default:
			return fmt.Errorf("unknown import kind 0x%02x", kind)
		}

		mod.Imports[i] = Import{
			Module: string(modBytes),
			Name:   string(fieldBytes),
			Desc:   desc,
		}
	}
	return nil
}

func decodeFunctionSection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Functions = make([]uint32, count)
	for i := uint32(0); i < count; i++ {
		typeIdx, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		mod.Functions[i] = typeIdx
	}
	return nil
}

func decodeExportSection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Exports = make([]Export, count)
	seen := make(map[string]bool, count)
	for i := uint32(0); i < count; i++ {
		nameLen, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if err := checkCount(r, nameLen); err != nil {
			return err
		}
		nameBytes := make([]byte, nameLen)
		if _, err := io.ReadFull(r, nameBytes); err != nil {
			return err
		}

		name := string(nameBytes)
		if seen[name] {
			return fmt.Errorf("duplicate export name")
		}
		seen[name] = true

		kind, err := r.ReadByte()
		if err != nil {
			return err
		}
		idx, err := ReadVarUint32(r)
		if err != nil {
			return err
		}

		mod.Exports[i] = Export{
			Name:  name,
			Kind:  kind,
			Index: idx,
		}
	}
	return nil
}

// maxLocals is the most locals a function may declare, the limit of browsers'
// engines. Each takes memory in the decoded module and in every compiler pass,
// while a module declares any number of them in five bytes.
const maxLocals = 50000

func decodeCodeSection(r *bytes.Reader, secData []byte, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Codes = make([]FuncCode, count)
	for i := uint32(0); i < count; i++ {
		bodySize, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if int(bodySize) > r.Len() {
			return errors.New("code body size exceeds section length")
		}
		bodyStart := len(secData) - r.Len()
		bodyData := secData[bodyStart : bodyStart+int(bodySize)]
		if _, err := r.Seek(int64(bodySize), io.SeekCurrent); err != nil {
			return err
		}

		bodyReader := bytes.NewReader(bodyData)
		localEntries, err := ReadVarUint32(bodyReader)
		if err != nil {
			return err
		}

		var locals []ValType
		var totalLocals uint64
		for l := uint32(0); l < localEntries; l++ {
			count, err := ReadVarUint32(bodyReader)
			if err != nil {
				return err
			}
			typ, err := bodyReader.ReadByte()
			if err != nil {
				return err
			}
			if err := checkValType(typ); err != nil {
				return err
			}
			totalLocals += uint64(count)
			if totalLocals > maxLocals {
				return fmt.Errorf("too many locals")
			}
			for c := uint32(0); c < count; c++ {
				locals = append(locals, ValType(typ))
			}
		}

		remaining := bodyReader.Len()
		codeStart := len(bodyData) - remaining
		codeBytes := bodyData[codeStart:]

		mod.Codes[i] = FuncCode{
			Locals: locals,
			Body:   codeBytes,
		}
	}
	return nil
}

func decodeMemorySection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Memories = make([]MemoryType, count)
	for i := uint32(0); i < count; i++ {
		flags, err := readLimitsFlag(r)
		if err != nil {
			return err
		}
		min, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if min > 65536 {
			return fmt.Errorf("memory size must be at most 65536 pages (4GiB)")
		}
		var max uint32
		if flags&1 != 0 {
			max, err = ReadVarUint32(r)
			if err != nil {
				return err
			}
			if max > 65536 {
				return fmt.Errorf("memory size must be at most 65536 pages (4GiB)")
			}
			if min > max {
				return fmt.Errorf("size minimum must not be greater than maximum")
			}
		}
		mod.Memories[i] = MemoryType{
			Min: min,
			Max: max,
		}
	}
	return nil
}

func decodeDataSection(r *bytes.Reader, secData []byte, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.DataSegments = make([]DataSegment, count)
	for i := uint32(0); i < count; i++ {
		segHeader, err := ReadVarUint32(r)
		if err != nil {
			return err
		}

		var memIdx uint32
		var offset int32
		var offsetGlobal *uint32
		var passive bool

		switch segHeader {
		case 0:
			// Active segment for memory 0
			memIdx = 0
			if mod.NumMemories() == 0 {
				return fmt.Errorf("unknown memory 0")
			}
			initVal, initType, gIdx, _, err := decodeInitExpr(r, mod)
			if err != nil {
				return fmt.Errorf("data segment %d init expr: %w", i, err)
			}
			if initType != ValTypeI32 {
				return fmt.Errorf("type mismatch: data segment offset must be i32")
			}
			offset = int32(initVal)
			offsetGlobal = gIdx
		case 1:
			// Passive segment: no memory index, no offset expression
			memIdx = 0
			offset = 0
			passive = true
		case 2:
			// Active segment with explicit memidx
			mIdx, err := ReadVarUint32(r)
			if err != nil {
				return err
			}
			memIdx = mIdx
			if int(memIdx) >= mod.NumMemories() {
				return fmt.Errorf("unknown memory %d", memIdx)
			}
			initVal, initType, gIdx, _, err := decodeInitExpr(r, mod)
			if err != nil {
				return fmt.Errorf("data segment %d init expr: %w", i, err)
			}
			if initType != ValTypeI32 {
				return fmt.Errorf("type mismatch: data segment offset must be i32")
			}
			offset = int32(initVal)
			offsetGlobal = gIdx
		default:
			return fmt.Errorf("unsupported data segment header: %d", segHeader)
		}

		dataLen, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if int(dataLen) > r.Len() {
			return errors.New("data segment length exceeds section length")
		}
		dStart := len(secData) - r.Len()
		data := secData[dStart : dStart+int(dataLen)]
		if _, err := r.Seek(int64(dataLen), io.SeekCurrent); err != nil {
			return err
		}

		mod.DataSegments[i] = DataSegment{
			MemIndex:     memIdx,
			Offset:       offset,
			OffsetGlobal: offsetGlobal,
			Data:         data,
			Passive:      passive,
		}
	}
	return nil
}

func decodeGlobalSection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Globals = make([]GlobalType, count)
	for i := uint32(0); i < count; i++ {
		typ, err := r.ReadByte()
		if err != nil {
			return err
		}
		mut, err := r.ReadByte()
		if err != nil {
			return err
		}
		if mut > 1 {
			return fmt.Errorf("invalid mutability: %d", mut)
		}
		if err := checkValType(typ); err != nil {
			return err
		}
		initVal, initType, initGlobal, initV128, refFunc, err := decodeConstExpr(r, mod)
		if err != nil {
			return fmt.Errorf("global %d init expr: %w", i, err)
		}
		if initType != ValType(typ) {
			return fmt.Errorf("type mismatch: global declared type %v does not match init expr %v", typ, initType)
		}
		mod.Globals[i] = GlobalType{
			Type:       ValType(typ),
			Mutable:    mut == 1,
			Init:       initVal,
			InitGlobal: initGlobal,
			InitV128:   initV128,
		}
		if refFunc {
			fIdx := uint32(initVal)
			mod.Globals[i].Init, mod.Globals[i].InitFunc = 0, &fIdx
		}
	}
	return nil
}

func decodeInitExpr(r *bytes.Reader, mod *Module) (val uint64, vType ValType, globalIdx *uint32, v128 [16]byte, err error) {
	val, vType, globalIdx, v128, refFunc, err := decodeConstExpr(r, mod)
	if err == nil && refFunc {
		err = fmt.Errorf("type mismatch: a function reference where a number is expected")
	}
	return val, vType, globalIdx, v128, err
}

// decodeConstExpr reads a constant expression. For ref.func, refFunc is set and val is
// the function index; for ref.null, val is zero and vType the reference type.
func decodeConstExpr(r *bytes.Reader, mod *Module) (val uint64, vType ValType, globalIdx *uint32, v128 [16]byte, refFunc bool, err error) {
	op, err := r.ReadByte()
	if err != nil {
		return 0, 0, nil, v128, false, err
	}
	switch Opcode(op) {
	case OpI32Const:
		v, err := ReadVarInt32(r)
		if err != nil {
			return 0, 0, nil, v128, false, err
		}
		val = uint64(uint32(v))
		vType = ValTypeI32
	case OpI64Const:
		v, err := ReadVarInt64(r)
		if err != nil {
			return 0, 0, nil, v128, false, err
		}
		val = uint64(v)
		vType = ValTypeI64
	case OpF32Const:
		var buf [4]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return 0, 0, nil, v128, false, err
		}
		val = uint64(encbin.LittleEndian.Uint32(buf[:]))
		vType = ValTypeF32
	case OpF64Const:
		var buf [8]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return 0, 0, nil, v128, false, err
		}
		val = encbin.LittleEndian.Uint64(buf[:])
		vType = ValTypeF64
	case OpPrefixFD:
		subOp, err := ReadVarUint32(r)
		if err != nil {
			return 0, 0, nil, v128, false, err
		}
		if Opcode(subOp) != OpV128Const {
			return 0, 0, nil, v128, false, fmt.Errorf("constant expression required: unsupported 0xFD sub-opcode 0x%02x", subOp)
		}
		if _, err := io.ReadFull(r, v128[:]); err != nil {
			return 0, 0, nil, v128, false, err
		}
		vType = ValTypeV128
	case OpGlobalGet: // 0x23
		gIdx, err := ReadVarUint32(r)
		if err != nil {
			return 0, 0, nil, v128, false, err
		}
		if mod == nil {
			return 0, 0, nil, v128, false, fmt.Errorf("constant expression required: global.get without module")
		}
		numImportedGlobals := 0
		for _, imp := range mod.Imports {
			if imp.Desc.Kind == ExternalKindGlobal {
				numImportedGlobals++
			}
		}
		if int(gIdx) >= numImportedGlobals {
			return 0, 0, nil, v128, false, fmt.Errorf("constant expression required: global %d is not imported", gIdx)
		}
		gType, err := mod.GlobalType(gIdx)
		if err != nil {
			return 0, 0, nil, v128, false, fmt.Errorf("unknown global %d: %w", gIdx, err)
		}
		if gType.Mutable {
			return 0, 0, nil, v128, false, fmt.Errorf("constant expression required: global %d is mutable", gIdx)
		}
		vType = gType.Type
		globalIdx = &gIdx
	case OpRefNull:
		t, err := r.ReadByte()
		if err != nil {
			return 0, 0, nil, v128, false, err
		}
		if !ValType(t).IsRef() {
			return 0, 0, nil, v128, false, fmt.Errorf("malformed reference type: 0x%02x", t)
		}
		vType = ValType(t)
	case OpRefFunc:
		fIdx, err := ReadVarUint32(r)
		if err != nil {
			return 0, 0, nil, v128, false, err
		}
		val, vType, refFunc = uint64(fIdx), ValTypeFuncRef, true
	default:
		return 0, 0, nil, v128, false, fmt.Errorf("constant expression required: unsupported opcode 0x%02x", op)
	}

	endOp, err := r.ReadByte()
	if err != nil {
		return 0, 0, nil, v128, false, err
	}
	if Opcode(endOp) != OpEnd {
		return 0, 0, nil, v128, false, fmt.Errorf("constant expression required: expected end opcode 0x0b, got 0x%02x", endOp)
	}
	return val, vType, globalIdx, v128, refFunc, nil
}

func decodeTableSection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.Tables = make([]TableType, count)
	for i := uint32(0); i < count; i++ {
		elemType, err := r.ReadByte()
		if err != nil {
			return err
		}
		if !ValType(elemType).IsRef() {
			return fmt.Errorf("malformed reference type: 0x%02x", elemType)
		}
		flags, err := readLimitsFlag(r)
		if err != nil {
			return err
		}
		min, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		var max uint32
		if flags&1 != 0 {
			max, err = ReadVarUint32(r)
			if err != nil {
				return err
			}
			if min > max {
				return fmt.Errorf("size minimum must not be greater than maximum")
			}
		}
		mod.Tables[i] = TableType{
			ElemType: elemType,
			Min:      min,
			Max:      max,
		}
	}
	return nil
}

func decodeElementSection(r *bytes.Reader, mod *Module) error {
	count, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if err := checkCount(r, count); err != nil {
		return err
	}
	mod.ElementSegments = make([]ElementSegment, count)
	for i := uint32(0); i < count; i++ {
		// The header's bits: 1 for a segment that is not active, or 2 for an active one
		// that names its table (a declarative one, with bit 1), and 4 for elements
		// written as expressions.
		header, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if header > 7 {
			return fmt.Errorf("malformed elem segment header: %d", header)
		}
		seg := ElementSegment{ElemType: ValTypeFuncRef}
		switch {
		case header&1 == 0:
			if header&2 != 0 {
				if seg.TableIndex, err = ReadVarUint32(r); err != nil {
					return err
				}
			}
			if int(seg.TableIndex) >= mod.NumTables() {
				return fmt.Errorf("unknown table %d", seg.TableIndex)
			}
			initVal, initType, gIdx, _, err := decodeInitExpr(r, mod)
			if err != nil {
				return fmt.Errorf("elem segment %d init expr: %w", i, err)
			}
			if initType != ValTypeI32 {
				return fmt.Errorf("type mismatch: elem segment offset must be i32")
			}
			seg.Offset, seg.OffsetGlobal = int32(initVal), gIdx
		case header&2 != 0:
			seg.Mode = ElemDeclarative
		default:
			seg.Mode = ElemPassive
		}
		// The element kind or type, which the plain active form leaves out.
		if header&3 != 0 {
			kind, err := r.ReadByte()
			if err != nil {
				return err
			}
			if header&4 != 0 {
				if !ValType(kind).IsRef() {
					return fmt.Errorf("malformed reference type: 0x%02x", kind)
				}
				seg.ElemType = ValType(kind)
			} else if kind != 0 {
				return fmt.Errorf("malformed element kind: 0x%02x", kind)
			}
		}

		numElem, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if err := checkCount(r, numElem); err != nil {
			return err
		}
		seg.Elements = make([]uint32, numElem)
		for e := range seg.Elements {
			if header&4 == 0 {
				if seg.Elements[e], err = ReadVarUint32(r); err != nil {
					return err
				}
				if seg.Elements[e] >= ElemGlobal {
					return fmt.Errorf("unknown function %d", seg.Elements[e])
				}
				continue
			}
			val, vType, gIdx, _, refFunc, err := decodeConstExpr(r, mod)
			if err != nil {
				return fmt.Errorf("elem segment %d: %w", i, err)
			}
			if vType != seg.ElemType {
				return fmt.Errorf("type mismatch: elem segment of %v has an element of %v", seg.ElemType, vType)
			}
			switch {
			case gIdx != nil:
				if *gIdx >= ElemGlobal-1 {
					return fmt.Errorf("unknown global %d", *gIdx)
				}
				seg.Elements[e] = ElemGlobal | *gIdx
			case refFunc:
				if val >= uint64(ElemGlobal) {
					return fmt.Errorf("unknown function %d", val)
				}
				seg.Elements[e] = uint32(val)
			default:
				seg.Elements[e] = ElemNull
			}
		}
		mod.ElementSegments[i] = seg
	}
	return nil
}

// readLimitsFlag reads the flag of a table's or memory's limits: one byte, 1 if a
// maximum follows.
func readLimitsFlag(r *bytes.Reader) (uint32, error) {
	b, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	if b&0x80 != 0 {
		return 0, fmt.Errorf("integer representation too long: limits flag 0x%02x", b)
	}
	if b > 1 {
		return 0, fmt.Errorf("integer too large: limits flag 0x%02x", b)
	}
	return uint32(b), nil
}

// checkCount rejects a count of things that the rest of r is too short to hold,
// as each takes a byte at least. It is checked before allocating for the count,
// so that a module's size bounds the memory that decoding it takes.
func checkCount(r *bytes.Reader, count uint32) error {
	if uint64(count) > uint64(r.Len()) {
		return fmt.Errorf("count %d exceeds the %d bytes left", count, r.Len())
	}
	return nil
}

func readString(r *bytes.Reader) (string, error) {
	strLen, err := ReadVarUint32(r)
	if err != nil {
		return "", err
	}
	if err := checkCount(r, strLen); err != nil {
		return "", err
	}
	buf := make([]byte, strLen)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	if !utf8.Valid(buf) {
		return "", errors.New("invalid UTF-8 encoding")
	}
	return string(buf), nil
}

func decodeNameSection(r *bytes.Reader, mod *Module) error {
	for r.Len() > 0 {
		subID, err := r.ReadByte()
		if err != nil {
			return err
		}
		subSize, err := ReadVarUint32(r)
		if err != nil {
			return err
		}
		if int(subSize) > r.Len() {
			return fmt.Errorf("name subsection %d exceeds remaining data", subID)
		}
		subData := make([]byte, subSize)
		if _, err := io.ReadFull(r, subData); err != nil {
			return err
		}

		if subID == 1 { // Function names
			subReader := bytes.NewReader(subData)
			count, err := ReadVarUint32(subReader)
			if err != nil {
				continue
			}
			if mod.FuncNames == nil {
				if checkCount(subReader, count) != nil {
					continue
				}
				mod.FuncNames = make(map[uint32]string, count)
			}
			for i := uint32(0); i < count; i++ {
				funcIdx, err := ReadVarUint32(subReader)
				if err != nil {
					break
				}
				fnName, err := readString(subReader)
				if err != nil {
					break
				}
				mod.FuncNames[funcIdx] = fnName
			}
		}
	}
	return nil
}
