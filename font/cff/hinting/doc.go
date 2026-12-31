// Package hinting applies vertical Type 2 hints to CFF1 outlines.
//
// Use [GlyphOutline] for rasterization at a particular pixel size. Use
// the face's original advances and cluster positions for layout. This
// package is optional and is not imported by the font or shaping packages.
//
// The fixed-point arithmetic and hint maps in edges.go and hint.go adapt
// github.com/dh-kam/freetype-go v0.3.0 (autofit/cff_hinter.go), based in
// part on the work of the FreeType Team. See FTL.TXT for the license.
// This adaptation consumes go-text segments and masks, uses fractional
// ppem, and rounds each synthetic CJK em-box edge independently.
//
// Copyright 2026 by dh-kam (David Kam) and contributors.
// Portions of this software are copyright © 1996-2023 The FreeType Project
// (www.freetype.org). All rights reserved.
package hinting
