package app

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/neko233/markdownx/internal/doc"
)

// blockOverscan is how far outside the viewport blocks still render, in DIPs.
const blockOverscan float32 = 800

// virtualThreshold is the document size from which offscreen blocks are
// skipped. Small documents keep the plain path.
const virtualThreshold = 200

type blockMetric struct {
	height      float32
	width       float32
	fingerprint uint64
}

// blockFingerprint changes when a block's shape may have changed height.
func blockFingerprint(b *doc.Block) uint64 {
	h := fnv.New64a()
	var word [8]byte
	_, _ = h.Write([]byte(fmt.Sprintf("%T", b.Kind)))
	binary.LittleEndian.PutUint64(word[:], uint64(b.Text.Len()))
	_, _ = h.Write(word[:])
	binary.LittleEndian.PutUint64(word[:], uint64(len(b.Children)))
	_, _ = h.Write(word[:])
	if b.Folded {
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64()
}

// estimateBlockHeight is the fallback before a block was measured once.
func estimateBlockHeight(b *doc.Block) float32 {
	if heading, ok := b.Kind.(doc.HeadingKind); ok {
		size, leading := headingMetrics(heading.Level)
		return size*leading + 8
	}
	switch b.Kind.(type) {
	case doc.CodeKind:
		return 120
	case doc.TableKind:
		return 140
	}
	runes := float32(utf8.RuneCountInString(b.Text.Text))
	lines := max(float32(1), float32(math.Ceil(float64(runes/38))))
	return lines*documentFontSize*documentLeading + 10
}

// blockHeight is a block's cached height, or an estimate.
func (a *App) blockHeight(b *doc.Block) float32 {
	if metric, ok := a.blockMetrics[b.ID]; ok && metric.width == a.blockMetricsWidth && metric.fingerprint == blockFingerprint(b) {
		return metric.height
	}
	return estimateBlockHeight(b)
}

// blockSpacingAt is the gap before block i.
func blockSpacingAt(blocks []*doc.Block, i int, a *App) float32 {
	if i > 0 {
		return blockSpacing(blocks[i-1], blocks[i])
	}
	if a.path == "" || *a.title != "" {
		return 16
	}
	return 0
}

// blockSpan is the height one block occupies, spacing included.
func blockSpan(blocks []*doc.Block, i int, a *App) float32 {
	return blockSpacingAt(blocks, i, a) + a.blockHeight(blocks[i])
}

// renderBlocks draws the document's top-level blocks, skipping the ones far
// outside the viewport once the document is large. Heights come from the
// last layout, so the window is exact after the first frames.
func (a *App) renderBlocks(c *ui.Context, blocks []*doc.Block, paperWidth float32) {
	if a.blockMetrics == nil || a.blockMetricsWidth != paperWidth {
		a.blockMetrics = map[doc.BlockID]blockMetric{}
		a.blockMetricsWidth = paperWidth
	}
	large := len(blocks) >= virtualThreshold
	virtual := large && a.editBounds.H > 0 && len(a.blockMetrics) > 0
	top, bottom := float32(math.Inf(-1)), float32(math.Inf(1))
	if virtual {
		top = a.editScroll.Y - blockOverscan
		bottom = a.editScroll.Y + a.editBounds.H + blockOverscan
	}
	offset := float32(43)
	if a.path != "" && *a.title != "" {
		offset += 46
	}
	forced := map[int]bool{}
	if virtual {
		for _, id := range []doc.BlockID{a.focus, a.core.Sel.Anchor.Block, a.core.Sel.Head.Block} {
			if p, ok := a.core.Path(id); ok && len(p) > 0 {
				forced[p[0].Index] = true
			}
		}
	}
	// render draws block i with its spacing and returns the height it took.
	render := func(i int) float32 {
		spacing := blockSpacingAt(blocks, i, a)
		if spacing > 0 {
			ui.Box(c).Height(spacing).Shrink(0)
		}
		index := i
		element := ui.Column(c).Key(blocks[index].ID).Children(func() {
			a.block(c, blocks[index], blocks, index)
		})
		if height := element.Bounds().H; height > 0 {
			a.blockMetrics[blocks[index].ID] = blockMetric{height: height, width: paperWidth, fingerprint: blockFingerprint(blocks[index])}
			return spacing + height
		}
		return spacing + a.blockHeight(blocks[index])
	}
	sumSpans := func(from, to int) float32 {
		total := float32(0)
		for j := from; j < to; j++ {
			total += blockSpan(blocks, j, a)
		}
		return total
	}
	skipped := float32(0)
	i := 0
	if virtual {
		for i < len(blocks) && offset+blockSpan(blocks, i, a) < top && !forced[i] {
			skipped += blockSpan(blocks, i, a)
			offset += blockSpan(blocks, i, a)
			i++
		}
	}
	if skipped > 0 {
		ui.Box(c).Key("virtual-before").Height(skipped).Shrink(0)
	}
	for ; i < len(blocks); i++ {
		if !virtual || offset < bottom || forced[i] {
			if large {
				offset += render(i)
			} else {
				a.block(c, blocks[i], blocks, i)
			}
			continue
		}
		next := -1
		for j := i; j < len(blocks); j++ {
			if forced[j] {
				next = j
				break
			}
		}
		if next >= 0 {
			if gap := sumSpans(i, next); gap > 0 {
				ui.Box(c).Key("virtual-gap").Height(gap).Shrink(0)
			}
			offset += sumSpans(i, next) + render(next)
			if rest := sumSpans(next+1, len(blocks)); rest > 0 {
				ui.Box(c).Key("virtual-after").Height(rest).Shrink(0)
			}
			break
		}
		if rest := sumSpans(i, len(blocks)); rest > 0 {
			ui.Box(c).Key("virtual-after").Height(rest).Shrink(0)
		}
		break
	}
}
