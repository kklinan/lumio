package similarity

import (
	"context"
	"slices"
	"strings"
)

// SimilarItem is one photo inside a visual similarity cluster.
type SimilarItem struct {
	Photo           HashedPhoto
	DistanceToKeep  int
	RecommendedKeep bool
}

// SimilarGroup clusters 2 or more visually similar photos with one recommended original to keep.
type SimilarGroup struct {
	ID    int
	Items []SimilarItem // sorted best-first; Items[0] has RecommendedKeep=true
}

// bkNode implements a Burkhard-Keller tree over 64-bit Hamming distance for fast similarity queries.
type bkNode struct {
	idx      int
	hash     uint64
	children map[int]*bkNode
}

func (n *bkNode) insert(idx int, hash uint64) {
	cur := n
	for {
		d := HammingDistance(cur.hash, hash)
		if cur.children == nil {
			cur.children = map[int]*bkNode{d: {idx: idx, hash: hash}}
			return
		}
		next, ok := cur.children[d]
		if !ok {
			cur.children[d] = &bkNode{idx: idx, hash: hash}
			return
		}
		cur = next
	}
}

func (n *bkNode) search(hash uint64, maxDist int, visit func(idx int, dist int)) {
	if n == nil {
		return
	}
	d := HammingDistance(n.hash, hash)
	if d <= maxDist {
		visit(n.idx, d)
	}
	lo := d - maxDist
	if lo < 0 {
		lo = 0
	}
	hi := d + maxDist
	for edgeDist, child := range n.children {
		if edgeDist >= lo && edgeDist <= hi {
			child.search(hash, maxDist, visit)
		}
	}
}

// ClusterHashes groups visually similar HashedPhotos within maxDistance (inclusive) using a BK-Tree
// and union-find, ranking each cluster so the highest-quality original is recommended to keep.
func ClusterHashes(hashed []HashedPhoto, maxDistance int) []SimilarGroup {
	n := len(hashed)
	if n < 2 {
		return nil
	}
	if maxDistance < 0 {
		maxDistance = 0
	}

	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	root := &bkNode{idx: 0, hash: hashed[0].Hash}
	for i := 1; i < n; i++ {
		h := hashed[i].Hash
		root.search(h, maxDistance, func(matchIdx int, _ int) {
			union(i, matchIdx)
		})
		root.insert(i, h)
	}

	buckets := map[int][]int{}
	for i := 0; i < n; i++ {
		r := find(i)
		buckets[r] = append(buckets[r], i)
	}

	var roots []int
	for r, idxs := range buckets {
		if len(idxs) >= 2 {
			roots = append(roots, r)
		}
	}
	slices.Sort(roots)

	groups := make([]SimilarGroup, 0, len(roots))
	for gi, r := range roots {
		idxs := buckets[r]
		items := make([]SimilarItem, len(idxs))
		for k, idx := range idxs {
			items[k] = SimilarItem{Photo: hashed[idx]}
		}
		// Sort best quality original first.
		slices.SortFunc(items, func(a, b SimilarItem) int {
			sa, sb := scorePhotoQuality(a.Photo), scorePhotoQuality(b.Photo)
			if sa != sb {
				if sa > sb {
					return -1
				}
				return 1
			}
			if a.Photo.Candidate.Size != b.Photo.Candidate.Size {
				if a.Photo.Candidate.Size > b.Photo.Candidate.Size {
					return -1
				}
				return 1
			}
			return strings.Compare(a.Photo.Candidate.Name, b.Photo.Candidate.Name)
		})

		keepHash := items[0].Photo.Hash
		for k := range items {
			items[k].RecommendedKeep = k == 0
			items[k].DistanceToKeep = HammingDistance(keepHash, items[k].Photo.Hash)
		}
		groups = append(groups, SimilarGroup{
			ID:    gi + 1,
			Items: items,
		})
	}
	return groups
}

// FindSimilarGroups computes dHashes for candidates and clusters visually similar photos.
func FindSimilarGroups(
	ctx context.Context,
	candidates []PhotoCandidate,
	maxDistance int,
	onProgress func(done, total int, currentName string),
) ([]SimilarGroup, error) {
	hashed, err := ComputeHashes(ctx, candidates, 0, onProgress)
	if err != nil {
		return nil, err
	}
	return ClusterHashes(hashed, maxDistance), nil
}

func scorePhotoQuality(p HashedPhoto) int64 {
	var score int64
	// 1. Pixel count (strongest signal distinguishing originals from WeChat/thumbnail copies).
	pixels := int64(p.Width) * int64(p.Height)
	score += pixels * 10
	// 2. Original camera metadata bonus (EXIF / HEIC EXIF beats stripped forwarded copies).
	src := strings.ToUpper(p.Candidate.TimeSource)
	if strings.Contains(src, "EXIF") || strings.Contains(src, "HEIC") || strings.Contains(src, "TIFF") {
		score += 50_000_000
	}
	// 3. RAW / HEIC original format bonus.
	ext := strings.ToLower(p.Candidate.OrigExt)
	switch ext {
	case ".dng", ".cr2", ".cr3", ".nef", ".arw", ".raf", ".orf", ".rw2":
		score += 80_000_000
	case ".heic", ".heif":
		score += 20_000_000
	}
	// 4. File size tie-breaker in KB.
	score += p.Candidate.Size / 1024
	return score
}
