package capture

import (
	"errors"
	"hash/maphash"
	"image"
	"slices"
)

// Long images must also fit in the annotation canvas and the image decoder.
// Bound the actual pixel count as well as the length on wide monitors.
const (
	maxScrollHeight = 30000
	maxScrollPixels = 24_000_000
	samples         = 120
	blockWidth      = 12
)

func CheckScrollSize(size image.Point) error {
	if size.X < 64 || size.Y < 96 {
		return errors.New("请框选至少 64 × 96 像素的滚动区域")
	}
	if size.Y > maxScrollHeight || size.X > maxScrollPixels/size.Y {
		return errors.New("选区太大，请缩小滚动区域")
	}
	return nil
}

type scrollStatus int

const (
	unchanged scrollStatus = iota
	appended
	unmatched
	reversed
	atLimit
)

// A row keeps a sparse color signature. Ignore the very edges, where
// window shadows, scrollbars and fixed borders usually live.
type scanRow [samples][3]byte

func describe(img *image.RGBA, rows []scanRow) {
	w := img.Rect.Dx()
	edge := min(18, w/12)
	for y := range rows {
		line := img.Pix[y*img.Stride:]
		for x := range samples {
			i := 4 * (edge + (w-2*edge)*x/samples)
			rows[y][x] = [3]byte{line[i], line[i+1], line[i+2]}
		}
	}
}

func distance(a, b [3]byte) int {
	d := 0
	for c := range 3 {
		v := int(a[c]) - int(b[c])
		d += max(v, -v)
	}
	return d
}

// Choose changed vertical edges separately in each band. A fixed sidebar,
// whitespace, or an animated badge must not veto an entire row of text.
type anchor struct{ y, x int }

func anchors(old, cur []scanRow, out []anchor) ([]anchor, int) {
	changed := 0
	for y := 0; y < len(cur)-2; y++ {
		a, b, c := &old[y], &cur[y], &cur[y+2]
		rowChange := 0
		for start := 0; start < samples; start += blockWidth {
			best, index := 30, start
			for x := start; x < start+blockWidth; x++ {
				diff := distance(a[x], b[x])
				// Only use the middle to decide whether an unrecognized
				// frame was idle. All bands still vote for real motion.
				if x >= samples/5 && x < samples-samples/5 {
					rowChange += min(180, diff)
				}
				if diff <= best {
					continue
				}
				score := min(diff, distance(b[x], c[x]))
				if score > best {
					best, index = score, x
				}
			}
			if best > 30 {
				out = append(out, anchor{y, index})
			}
		}
		if rowChange > samples*2 {
			changed++
		}
	}
	return out, changed
}

// Compare two short horizontal strips two pixels apart. Reject by the
// strongest feature before looking at the rest of the block.
func matches(old, cur []scanRow, p anchor, z int) bool {
	a, b := &old[z], &cur[p.y]
	c, d := &old[z+2], &cur[p.y+2]
	if distance(a[p.x], b[p.x]) > 90 || distance(c[p.x], d[p.x]) > 90 {
		return false
	}
	start := p.x / blockWidth * blockWidth
	err := 0
	for x := start; x < start+blockWidth; x++ {
		err += min(160, distance(a[x], b[x])) + min(160, distance(c[x], d[x]))
		if err > blockWidth*14 {
			return false
		}
	}
	return true
}

type candidate struct {
	shift, score int
}

// A session compares many frames of the same height. Keep its scratch
// space local to the stitcher so repeated motion needs no extra garbage.
type rowMatcher struct {
	seed   maphash.Seed
	rows   map[uint64]int
	probes []anchor
	counts []int
	hits   []int
	best   [10]candidate
}

func (m *rowMatcher) resetCounts(h int) {
	if len(m.counts) != 3*h+2 {
		m.counts = make([]int, 3*h+2)
	} else {
		clear(m.counts)
	}
}

// For an ordinary page the overlapping content is identical, including
// faint text that our noise-tolerant matcher deliberately ignores. Look
// up unique scanlines once, then check every row across their entire span.
// A hash only finds candidates. Repeated rows never establish a shift.
func (m *rowMatcher) exact(old, cur []scanRow) (shift, seam int, ok bool) {
	h := len(old)
	if m.rows == nil {
		m.seed, m.rows = maphash.MakeSeed(), make(map[uint64]int, h)
	} else {
		clear(m.rows)
	}
	for y := range old {
		key := maphash.Comparable(m.seed, old[y])
		if _, exists := m.rows[key]; exists {
			m.rows[key] = -1
		} else {
			m.rows[key] = y
		}
	}
	// Unique rows just outside the overlap may reappear on the next
	// page. Only accept a clear majority and verify the inferred overlap.
	m.resetCounts(h)
	positions, votes := m.counts[:h], m.counts[h:]
	total, count := 0, 0
	for y := range cur {
		if cur[y] == old[y] {
			continue
		}
		prev, found := m.rows[maphash.Comparable(m.seed, cur[y])]
		if !found || prev < 0 || old[prev] != cur[y] {
			continue
		}
		d := prev - y
		positions[y] = d
		total++
		votes[h+d]++
		if votes[h+d] > count {
			shift, count = d, votes[h+d]
		}
	}
	overlap := h - max(shift, -shift)
	if count < 8 || count*3 < total*2 || overlap < max(28, h/12) {
		return 0, 0, false
	}
	first, last := slices.Index(positions, shift), h-1
	for positions[last] != shift {
		last--
	}
	if last-first < max(24, overlap/3) ||
		!slices.Equal(old[first+shift:last+shift+1], cur[first:last+1]) {
		return 0, 0, false
	}
	return shift, (first + last) / 2, true
}

// Rank by the fraction of agreeing features in the actual overlap. Raw
// vote counts strongly prefer small, incorrect offsets in repeated lists.
func (m *rowMatcher) candidates(old, cur []scanRow, probes []anchor) ([]candidate, []anchor) {
	h := len(cur)
	maxShift := h - max(28, h/12)
	m.resetCounts(h)
	votes, prefix := m.counts[:2*h+1], m.counts[2*h+1:]
	var tested, matched [samples / blockWidth]int
	step := max(1, (len(probes)+255)/256)
	for i := 0; i < len(probes); i += step {
		p := probes[i]
		prefix[p.y+1]++
		found := false
		for z := max(0, p.y-maxShift); z < min(h-2, p.y+maxShift+1); z++ {
			if z != p.y && matches(old, cur, p, z) {
				votes[h+z-p.y]++
				found = true
			}
		}
		tested[p.x/blockWidth]++
		if found {
			matched[p.x/blockWidth]++
		}
	}
	for i := 1; i < len(prefix); i++ {
		prefix[i] += prefix[i-1]
	}
	top := m.best[:0]
	for i, n := range votes {
		if n < 4 {
			continue
		}
		d := i - h
		possible := prefix[min(h-2, h-2-d)] - prefix[max(0, -d)]
		score := n * 1000 / (possible + 3)
		k := len(top)
		if k == cap(top) && score <= top[k-1].score {
			continue
		}
		if k < cap(top) {
			top = append(top, candidate{})
		} else {
			k--
		}
		for k > 0 && top[k-1].score < score {
			top[k] = top[k-1]
			k--
		}
		top[k] = candidate{d, score}
	}
	// A dense, independently animated panel has no corresponding features
	// anywhere in the old frame. Do not count its noise against the article.
	stable := probes[:0]
	for _, p := range probes {
		band := p.x / blockWidth
		if tested[band] >= 12 && matched[band]*30 < tested[band] {
			continue
		}
		stable = append(stable, p)
	}
	return top, stable
}

// Recheck the full overlap. The first and last matching features bound
// the moving content; a fixed header/footer may lie outside this range.
func verify(old, cur []scanRow, probes []anchor, shift int, hits []int) (score, seam int) {
	h := len(cur)
	first, last := -1, -1
	var possible int
	for i, p := range probes {
		z := p.y + shift
		if z < 0 {
			continue
		}
		if z >= h-2 {
			break
		}
		possible++
		if matches(old, cur, p, z) {
			if first < 0 {
				first = i
			}
			last = i
			hits = append(hits, p.y)
		}
	}
	n := len(hits)
	if n < 5 || hits[n-1]-hits[0] < max(7, h/100) || n*3 < possible {
		return 0, 0
	}
	span := last - first + 1
	if n*100 < span*65 {
		return 0, 0
	}
	return n * 1000 / (span + 3), hits[n/2]
}

func (m *rowMatcher) match(old, cur []scanRow) (shift, seam int, status scrollStatus) {
	if slices.Equal(old, cur) {
		return 0, 0, unchanged
	}
	if d, cut, ok := m.exact(old, cur); ok {
		if d < 0 {
			return 0, 0, reversed
		}
		return d, cut, appended
	}
	if m.probes == nil {
		m.probes = make([]anchor, 0, 3*len(cur))
	}
	probes, changed := anchors(old, cur, m.probes[:0])
	m.probes = probes
	h := len(cur)
	if len(probes) < 5 {
		if changed > h/6 {
			return 0, 0, unmatched
		}
		return 0, 0, unchanged
	}
	top, probes := m.candidates(old, cur, probes)
	m.hits = slices.Grow(m.hits[:0], len(probes))
	best := 0
	for i, c := range top {
		score, cut := verify(old, cur, probes, c.shift, m.hits)
		top[i].score = score
		if score > best {
			best, shift, seam = score, c.shift, cut
		}
	}
	if best == 0 {
		if changed < h/12 && (len(top) == 0 || len(probes) == 0) {
			return 0, 0, unchanged
		}
		return 0, 0, unmatched
	}
	for _, c := range top {
		if d := c.shift - shift; (d > 2 || d < -2) && c.score*100 >= best*95 {
			return 0, 0, unmatched
		}
	}
	if shift < 0 {
		return 0, 0, reversed
	}
	return shift, seam, appended
}

type stitcher struct {
	image      *image.RGBA
	prev, next []scanRow
	matcher    rowMatcher
}

func newStitcher(first *image.RGBA) *stitcher {
	size := first.Bounds().Size()
	s := &stitcher{image: image.NewRGBA(image.Rectangle{Max: size}), prev: make([]scanRow, size.Y), next: make([]scanRow, size.Y)}
	for y := range size.Y {
		copy(s.image.Pix[y*s.image.Stride:][:s.image.Stride], first.Pix[y*first.Stride:])
	}
	describe(first, s.prev)
	return s
}

// add copies only the tail. The input frame can be reused immediately.
func (s *stitcher) add(frame *image.RGBA) scrollStatus {
	limit := min(maxScrollHeight, maxScrollPixels/s.image.Rect.Dx())
	if s.image.Rect.Dy() >= limit {
		return atLimit
	}
	describe(frame, s.next)
	d, y, status := s.matcher.match(s.prev, s.next)
	if status != appended {
		return status
	}
	height := s.image.Rect.Dy() + d
	stride := s.image.Stride
	cut := (height - len(s.next) + y) * stride
	// Append the verified prefix even if the last step straddles the
	// limit. The seam in the previous frame must not move when clamping.
	end := len(s.next) - max(0, height-limit)
	height = min(height, limit)
	size := height * stride
	if size > cap(s.image.Pix) {
		// Go's default append growth repeatedly copies most of the document.
		// Grow in rows, then cap the allocation at the actual pixel limit.
		rows := cap(s.image.Pix) / stride
		rows = min(limit, max(height, rows+max(rows/2, len(s.next))))
		dst := make([]byte, size, rows*stride)
		copy(dst[:cut], s.image.Pix[:cut])
		s.image.Pix = dst
	} else {
		s.image.Pix = s.image.Pix[:size]
	}
	if frame.Stride == stride {
		copy(s.image.Pix[cut:], frame.Pix[y*stride:end*stride])
	} else {
		for i := y; i < end; i++ {
			copy(s.image.Pix[cut:], frame.Pix[i*frame.Stride:][:stride])
			cut += stride
		}
	}
	s.image.Rect.Max.Y = height
	if height == limit {
		return atLimit
	}
	s.prev, s.next = s.next, s.prev
	return appended
}
