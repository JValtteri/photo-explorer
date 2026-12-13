// Package libraw is Photo Explorer's own minimal cgo binding to LibRaw's C
// API. It covers only what the RAW developer and the metadata fallback use:
// open a RAW held in memory, unpack, set the developer's output options,
// dcraw_process, copy out the rendered 8-bit bitmap, and read normalised
// metadata. No C type leaves the package.
//
// The binding is compiled only with cgo and without the ci build tag; other
// builds see this file alone and must not import the package.
package libraw
