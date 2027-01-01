// Package imagebuild builds module images (see package image) from the compiler's
// output. It is on the compile side, so that the runtime, which only places images,
// does not depend on the IR or the compiler.
package imagebuild

import (
	"fmt"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/wasm"
)

// Build returns the image of mod, compiled to irMod with compiler.Options.KeepLayout or
// LayoutOnly set, with or without guard pages as guardPages says. The image shares slices
// with mod and with irMod's layout.
func Build(mod *wasm.Module, irMod *ir.Module, guardPages bool) (*image.Module, error) {
	out := irMod.Out
	if out == nil || out.Layout == nil {
		return nil, fmt.Errorf("imagebuild: module %q was compiled without keeping its layout", mod.Name)
	}
	l := out.Layout
	if l.ExternalCalls > 0 {
		return nil, fmt.Errorf("imagebuild: module %q calls into other modules directly (%d calls)", mod.Name, l.ExternalCalls)
	}
	imported := mod.ImportedFuncs()
	if len(out.Funcs) != len(imported)+len(mod.Functions) {
		return nil, fmt.Errorf("imagebuild: module %q has %d compiled functions for %d declared", mod.Name, len(out.Funcs), len(imported)+len(mod.Functions))
	}

	img := &image.Module{
		Name:        mod.Name,
		Types:       mod.Types,
		Imports:     mod.Imports,
		Exports:     mod.Exports,
		Memories:    mod.Memories,
		Globals:     mod.Globals,
		Tables:      mod.Tables,
		Data:        mod.DataSegments,
		Elements:    mod.ElementSegments,
		Start:       mod.StartFunc,
		Arch:        l.Arch,
		GuardPages:  guardPages,
		CPUFeatures: l.Features,
		Code:        l.Code,
		Fixups:      l.Fixups,
		Patches:     l.Patches,
		Funcs:       make([]image.Func, len(out.Funcs)),
	}
	for i := range out.Funcs {
		f := &out.Funcs[i]
		var typ uint32
		if i < len(imported) {
			typ = imported[i].Desc.TypeIndex
		} else {
			typ = mod.Functions[i-len(imported)]
		}
		img.Funcs[i] = image.Func{
			Name:         f.Name,
			Type:         typ,
			FrameSlots:   f.FrameSlots,
			BackendSlots: f.BackendSlots,
			Offset:       l.FuncOffsets[i],
			Size:         l.FuncSizes[i],
		}
	}
	return img, nil
}

// Compile compiles mod to a module image with c, whose options it sets to opts plus
// what an image needs, generating the IR into st with irgenOpts. The module is in st
// only for the call, so calls that share a state must not overlap.
func Compile(st *ir.State, c *compiler.Compiler, mod *wasm.Module, irgenOpts irgen.Options, opts compiler.Options, guardPages bool) (*image.Module, error) {
	defer st.Release(st.Mark())
	irMod, err := irgen.GenerateModule(st, mod, irgenOpts)
	if err != nil {
		return nil, fmt.Errorf("irgen: %w", err)
	}
	c.Options = opts
	c.Options.GuardPages = guardPages
	c.Options.LayoutOnly = true
	if err := c.Compile(compiler.Context{State: st}, []*ir.Module{irMod}); err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	img, err := Build(mod, irMod, guardPages)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	irMod.Out.Layout = nil // the image holds it now
	return img, nil
}
