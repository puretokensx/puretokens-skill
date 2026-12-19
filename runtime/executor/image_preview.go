package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
)

// Review-only contact sheet. The index always refers to verified originals.
// Decode bounded raster snapshots sequentially, never render SVG or follow URLs.
func previewImages(dir string, list handoffList, out io.Writer) error {
	if validateExistingOutputDir(dir) != nil {
		return localStop(out, "invalid_preview_directory")
	}
	const cell = 384
	cols := min(2, len(list.Items))
	sheet := image.NewRGBA(image.Rect(0, 0, cols*cell, cell*((len(list.Items)+cols-1)/cols)))
	draw.Draw(sheet, sheet.Bounds(), image.White, image.Point{}, draw.Src)
	var idx []map[string]any
	for i, it := range list.Items {
		r, err := loadTaskRecord(it.Record)
		path, proof := r.Downloaded[it.Index], r.DownloadProofs[it.Index]
		if err != nil || r.Kind != "image" || !terminalSuccess(r.Status) || r.ReconciliationRequired || !validDownloadProof(proof, "image") || !taskArtifactFormatMatches(r.request(), it.Index, proof.MediaType) || !matchesDownloadProof(path, proof) {
			return localStop(out, "unverified_original")
		}
		data, err := readBoundedFile(path, proof.Bytes)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != proof.SHA256 {
			return localStop(out, "original_changed")
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || cfg.Width*cfg.Height > 32000000 || "image/"+format != proof.MediaType {
			return localStop(out, "preview_unsupported_use_original")
		}
		src, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return localStop(out, "preview_decode_failed")
		}
		thumb := scaleDownBilinear(src, cell-4)
		b := thumb.Bounds()
		x, y := i%cols*cell+(cell-b.Dx())/2, i/cols*cell+(cell-b.Dy())/2
		draw.Draw(sheet, image.Rect(x, y, x+b.Dx(), y+b.Dy()), thumb, b.Min, draw.Over)
		idx = append(idx, map[string]any{"cell": i, "original": path, "sha256": proof.SHA256, "width": cfg.Width, "height": cfg.Height, "task_id": r.TaskID, "index": it.Index})
	}
	f, err := os.CreateTemp(filepath.Clean(dir), "review-*.jpg")
	if err != nil {
		return localStop(out, "preview_write_failed")
	}
	err = jpeg.Encode(f, sheet, &jpeg.Options{Quality: 88})
	if e := f.Close(); e != nil || err != nil {
		os.Remove(f.Name())
		return localStop(out, "preview_write_failed")
	}
	writeJSON(out, map[string]any{"ok": true, "review_only": f.Name(), "originals": idx})
	return nil
}

// scaleDownBilinear resizes img proportionally so its longest edge equals maxEdge.
func scaleDownBilinear(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= maxEdge && srcH <= maxEdge {
		return src
	}
	var dstW, dstH int
	if srcW >= srcH {
		dstW = maxEdge
		dstH = max(1, (srcH*maxEdge+srcW/2)/srcW)
	} else {
		dstH = maxEdge
		dstW = max(1, (srcW*maxEdge+srcH/2)/srcH)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xRatio := float64(srcW-1) / float64(max(1, dstW-1))
	yRatio := float64(srcH-1) / float64(max(1, dstH-1))
	for dy := 0; dy < dstH; dy++ {
		sy := float64(dy) * yRatio
		y0 := int(sy)
		y1 := min(y0+1, srcH-1)
		wy := sy - float64(y0)
		for dx := 0; dx < dstW; dx++ {
			sx := float64(dx) * xRatio
			x0 := int(sx)
			x1 := min(x0+1, srcW-1)
			wx := sx - float64(x0)

			r00, g00, b00, a00 := src.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r10, g10, b10, a10 := src.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r01, g01, b01, a01 := src.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r11, g11, b11, a11 := src.At(b.Min.X+x1, b.Min.Y+y1).RGBA()

			lerp := func(c00, c10, c01, c11 uint32) uint8 {
				top := float64(c00)*(1-wx) + float64(c10)*wx
				bot := float64(c01)*(1-wx) + float64(c11)*wx
				val := (top*(1-wy) + bot*wy) / 257.0
				if val < 0 {
					return 0
				}
				if val > 255 {
					return 255
				}
				return uint8(val + 0.5)
			}
			dst.SetRGBA(dx, dy, color.RGBA{
				R: lerp(r00, r10, r01, r11),
				G: lerp(g00, g10, g01, g11),
				B: lerp(b00, b10, b01, b11),
				A: lerp(a00, a10, a01, a11),
			})
		}
	}
	return dst
}
