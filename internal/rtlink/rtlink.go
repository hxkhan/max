// Package rtlink holds what package rt gives package max and no one else: package max
// compiles to an image (package image) and has rt load it without encoding it, but
// image's types are internal, so a method of rt.Runtime that took one would be API no
// one outside Max could call.
package rtlink

import "github.com/hxkhan/max/internal/image"

// LoadImage is rt's (*Runtime).loadImage, set by rt's init: r is an *rt.Runtime, and
// the result an *rt.Module.
var LoadImage func(r any, img *image.Module) (any, error)

// CloseWithInstances tells m, an *rt.Module that no caller holds (max.Engine.Instantiate
// compiled it), to close itself with its last instance, where that is safe.
var CloseWithInstances func(m any)
