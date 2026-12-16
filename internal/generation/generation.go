// Package generation counts finished jobs that can change what a module
// decodes to (metadata, provider schemas, module calls, registry data), so
// caches built from that state know when they are stale.
package generation

import "sync/atomic"

var n atomic.Uint64

// Bump marks every cache built before now as stale.
func Bump() { n.Add(1) }

// Current is the value a cache entry records when it is built.
func Current() uint64 { return n.Load() }
