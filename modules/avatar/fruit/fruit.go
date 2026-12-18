// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

// Package fruit draws the default avatars: one flat fruit with a leaf, chosen by the input data.
package fruit

import (
	"crypto/sha256"
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/vector"
)

// canvas is the side length of the coordinate system the shapes are defined in
const canvas = 64

// path is a closed outline: the start point followed by cubic Bézier segments (x1 y1 x2 y2 x y)
type path struct {
	x, y     float32
	segments [][6]float32
}

func circle(cx, cy, r float32) path {
	k := r * 0.5523
	return path{cx + r, cy, [][6]float32{
		{cx + r, cy + k, cx + k, cy + r, cx, cy + r},
		{cx - k, cy + r, cx - r, cy + k, cx - r, cy},
		{cx - r, cy - k, cx - k, cy - r, cx, cy - r},
		{cx + k, cy - r, cx + r, cy - k, cx + r, cy},
	}}
}

type shape struct {
	body []path
	stem path // optional
	leaf path
}

var shapes = []shape{
	{ // the paper page of the ourfruit logo
		body: []path{{24, 18, [][6]float32{
			{28, 18, 32, 18, 36, 18},
			{36, 24, 41, 28, 46, 28},
			{46, 32, 46, 36, 46, 40},
			{46, 47.5, 40.5, 53, 33, 53},
			{32, 53, 31, 53, 30, 53},
			{22.5, 53, 17, 47.5, 17, 40},
			{17, 35, 17, 30, 17, 25},
			{17, 21, 20, 18, 24, 18},
		}}},
		leaf: path{39, 24, [][6]float32{{39, 22, 39, 21, 39, 20}, {39, 15, 43, 12, 47, 12}, {49, 12, 50, 12, 51, 12}, {51, 13, 51, 14, 51, 15}, {51, 20, 48, 24, 43, 24}, {42, 24, 40, 24, 39, 24}}},
	},
	{ // apple
		body: []path{{32, 24, [][6]float32{
			{36, 20, 50, 19, 50, 34},
			{50, 44, 43, 54, 37, 54},
			{35, 54, 34, 53, 32, 53},
			{30, 53, 29, 54, 27, 54},
			{21, 54, 14, 44, 14, 34},
			{14, 19, 28, 20, 32, 24},
		}}},
		leaf: path{32, 20, [][6]float32{{32, 12, 37, 9, 44, 9}, {44, 16, 40, 20, 32, 20}}},
	},
	{ // pear
		body: []path{{32, 18, [][6]float32{
			{38, 18, 40, 23, 41, 28},
			{42, 33, 49, 35, 49, 43},
			{49, 51, 41, 55, 32, 55},
			{23, 55, 15, 51, 15, 43},
			{15, 35, 22, 33, 23, 28},
			{24, 23, 26, 18, 32, 18},
		}}},
		leaf: path{33, 16, [][6]float32{{34, 9, 39, 7, 46, 8}, {45, 14, 41, 17, 33, 16}}},
	},
	{ // lemon
		body: []path{{10, 38, [][6]float32{
			{13, 37, 14, 34, 17, 31},
			{24, 23, 40, 23, 47, 31},
			{50, 34, 51, 37, 54, 38},
			{51, 39, 50, 42, 47, 45},
			{40, 53, 24, 53, 17, 45},
			{14, 42, 13, 39, 10, 38},
		}}},
		leaf: path{33, 22, [][6]float32{{33, 14, 38, 11, 46, 11}, {46, 18, 41, 22, 33, 22}}},
	},
	{ // cherries
		body: []path{circle(21, 43, 10.5), circle(44, 41, 10.5)},
		stem: path{20.5, 34, [][6]float32{{21, 24, 26, 16, 33, 12}, {39, 17, 44, 24, 45, 32}, {44, 32, 44, 32, 43.2, 32}, {42, 25, 38, 19, 33, 14.8}, {27, 19, 23, 25, 22.5, 34}}},
		leaf: path{33, 13, [][6]float32{{36, 7, 42, 5, 50, 7}, {48, 14, 42, 17, 33, 13}}},
	},
	{ // grapes
		body: []path{circle(18, 28, 6.6), circle(32, 28, 6.6), circle(46, 28, 6.6), circle(25, 40, 6.6), circle(39, 40, 6.6), circle(32, 52, 6.6)},
		leaf: path{32, 19, [][6]float32{{32, 11, 37, 8, 45, 8}, {45, 15, 40, 19, 32, 19}}},
	},
	{ // fig
		body: []path{{32, 17, [][6]float32{
			{34, 25, 49, 30, 49, 42}, {49, 50, 42, 55, 32, 55}, {22, 55, 15, 50, 15, 42}, {15, 30, 30, 25, 32, 17},
		}}},
		leaf: path{35, 18, [][6]float32{{36, 11, 41, 8, 48, 9}, {47, 15, 43, 19, 35, 18}}},
	},
	{ // plum
		body: []path{circle(32, 38, 17)},
		leaf: path{32, 19, [][6]float32{{32, 11, 37, 8, 45, 8}, {45, 15, 40, 19, 32, 19}}},
	},
}

type palette struct{ bg, body, leaf color.RGBA } // equally dark grounds and equally light bodies, so any two combine

var palettes = []palette{
	{color.RGBA{0x66, 0x39, 0x39, 0xff}, color.RGBA{0xf7, 0xc7, 0xc5, 0xff}, color.RGBA{0x76, 0xaf, 0x77, 0xff}},
	{color.RGBA{0x64, 0x3c, 0x27, 0xff}, color.RGBA{0xf4, 0xca, 0xb5, 0xff}, color.RGBA{0x76, 0xaf, 0x77, 0xff}},
	{color.RGBA{0x5b, 0x43, 0x1b, 0xff}, color.RGBA{0xe9, 0xd0, 0xac, 0xff}, color.RGBA{0x76, 0xaf, 0x77, 0xff}},
	{color.RGBA{0x4a, 0x4b, 0x1e, 0xff}, color.RGBA{0xd6, 0xd8, 0xaf, 0xff}, color.RGBA{0xbf, 0x97, 0x52, 0xff}},
	{color.RGBA{0x30, 0x51, 0x31, 0xff}, color.RGBA{0xbf, 0xde, 0xbe, 0xff}, color.RGBA{0xbf, 0x97, 0x52, 0xff}},
	{color.RGBA{0x13, 0x53, 0x49, 0xff}, color.RGBA{0xad, 0xe1, 0xd5, 0xff}, color.RGBA{0xbf, 0x97, 0x52, 0xff}},
	{color.RGBA{0x0f, 0x50, 0x5d, 0xff}, color.RGBA{0xac, 0xde, 0xeb, 0xff}, color.RGBA{0x76, 0xaf, 0x77, 0xff}},
	{color.RGBA{0x2b, 0x4a, 0x69, 0xff}, color.RGBA{0xba, 0xd8, 0xf8, 0xff}, color.RGBA{0x76, 0xaf, 0x77, 0xff}},
	{color.RGBA{0x44, 0x42, 0x69, 0xff}, color.RGBA{0xd0, 0xd0, 0xf8, 0xff}, color.RGBA{0x76, 0xaf, 0x77, 0xff}},
	{color.RGBA{0x5b, 0x3a, 0x58, 0xff}, color.RGBA{0xea, 0xc8, 0xe6, 0xff}, color.RGBA{0x76, 0xaf, 0x77, 0xff}},
}

type drawer struct {
	size   int
	mirror bool
}

func (d drawer) mask(p path, dx, dy float32) *image.Alpha {
	r := vector.NewRasterizer(d.size, d.size)
	scale := float32(d.size) / canvas
	pt := func(x, y float32) (float32, float32) {
		if d.mirror {
			x = canvas - x
		}
		return (x + dx) * scale, (y + dy) * scale
	}
	r.MoveTo(pt(p.x, p.y))
	for _, s := range p.segments {
		x1, y1 := pt(s[0], s[1])
		x2, y2 := pt(s[2], s[3])
		x, y := pt(s[4], s[5])
		r.CubeTo(x1, y1, x2, y2, x, y)
	}
	r.ClosePath()
	m := image.NewAlpha(image.Rect(0, 0, d.size, d.size))
	r.Draw(m, m.Rect, image.Opaque, image.Point{})
	return m
}

// Make draws the avatar for data as a size x size image.
func Make(size int, data []byte) image.Image {
	sum := sha256.Sum256(data)
	s, p := shapes[int(sum[0])%len(shapes)], palettes[int(sum[1])%len(palettes)]
	flesh := palettes[int(sum[2])%len(palettes)].body
	d := drawer{size: size, mirror: sum[3]%2 == 1}

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fill := func(c color.Color, m image.Image) {
		draw.DrawMask(img, img.Rect, image.NewUniform(c), image.Point{}, m, image.Point{}, draw.Over)
	}
	fill(p.bg, image.Opaque)
	for _, part := range s.body {
		body := d.mask(part, 0, 0)
		fill(flesh, body)
		// the side turned away from the light
		lit := d.mask(part, -4, -3)
		for i, a := range body.Pix {
			body.Pix[i] = uint8(int(a) * (255 - int(lit.Pix[i])) / 255)
		}
		fill(color.NRGBA{p.bg.R, p.bg.G, p.bg.B, 0x50}, body)
	}
	fill(p.leaf, d.mask(s.stem, 0, 0))
	fill(p.leaf, d.mask(s.leaf, 0, 0))
	return img
}
