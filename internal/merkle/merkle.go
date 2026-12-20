// Package merkle implements concurrent Merkle tree construction,
// proof generation, and proof verification for blockchain state validation.
package merkle

import (
	"crypto/sha256"
	"errors"
	"runtime"
	"sync"
)

var (
	ErrEmptyLeaves   = errors.New("merkle: no leaves provided")
	ErrInvalidProof  = errors.New("merkle: invalid proof")
	ErrLeafNotInTree = errors.New("merkle: leaf not found in tree")
)

// Hash represents a 32-byte Merkle node hash.
type Hash [32]byte

// Tree holds the computed levels of a Merkle tree.
// Level 0 is the leaves; the last level contains a single root.
type Tree struct {
	levels [][]Hash
}

// New builds a Merkle tree from the given leaf hashes concurrently.
// Each leaf is hashed with SHA-256; internal nodes hash(left || right).
// If a level has an odd number of nodes, the last node is duplicated.
func New(leaves []Hash) (*Tree, error) {
	if len(leaves) == 0 {
		return nil, ErrEmptyLeaves
	}

	// Copy leaves so callers cannot mutate internal state.
	level0 := make([]Hash, len(leaves))
	copy(level0, leaves)

	levels := [][]Hash{level0}
	current := level0

	for len(current) > 1 {
		nextLen := (len(current) + 1) / 2
		next := make([]Hash, nextLen)

		// Only spin up goroutines for larger levels to avoid overhead on small trees.
		if nextLen >= 64 {
			workers := runtime.GOMAXPROCS(0)
			if workers > nextLen {
				workers = nextLen
			}
			var wg sync.WaitGroup
			wg.Add(workers)
			jobs := make(chan int, nextLen)

			for w := 0; w < workers; w++ {
				go func() {
					defer wg.Done()
					for outIdx := range jobs {
						i := outIdx * 2
						left := current[i]
						right := left
						if i+1 < len(current) {
							right = current[i+1]
						}
						next[outIdx] = hashPair(left, right)
					}
				}()
			}

			for outIdx := 0; outIdx < nextLen; outIdx++ {
				jobs <- outIdx
			}
			close(jobs)
			wg.Wait()
		} else {
			for i := 0; i < len(current); i += 2 {
				left := current[i]
				right := left
				if i+1 < len(current) {
					right = current[i+1]
				}
				next[i/2] = hashPair(left, right)
			}
		}

		levels = append(levels, next)
		current = next
	}

	return &Tree{levels: levels}, nil
}

// Root returns the Merkle root hash.
func (t *Tree) Root() Hash {
	top := t.levels[len(t.levels)-1]
	return top[0]
}

// Proof represents a Merkle inclusion proof for a single leaf.
type Proof struct {
	Leaf  Hash
	Path  []Hash // sibling hashes from leaf level up to root
	Index int    // original leaf index
}

// Proof generates an inclusion proof for the leaf at index i.
func (t *Tree) Proof(i int) (*Proof, error) {
	if i < 0 || i >= len(t.levels[0]) {
		return nil, ErrLeafNotInTree
	}

	path := make([]Hash, 0, len(t.levels)-1)
	idx := i

	for level := 0; level < len(t.levels)-1; level++ {
		nodes := t.levels[level]
		sibling := idx ^ 1
		if sibling >= len(nodes) {
			// Odd node: sibling is the node itself (duplicated).
			sibling = idx
		}
		path = append(path, nodes[sibling])
		idx /= 2
	}

	return &Proof{
		Leaf:  t.levels[0][i],
		Path:  path,
		Index: i,
	}, nil
}

// Verify checks whether the proof reconstructs the expected root.
func Verify(proof *Proof, root Hash) bool {
	if proof == nil || proof.Index < 0 {
		return false
	}

	// Single-leaf tree: the leaf itself is the root and the path is empty.
	if len(proof.Path) == 0 {
		return proof.Leaf == root
	}

	current := proof.Leaf
	idx := proof.Index

	for _, sibling := range proof.Path {
		var left, right Hash
		if idx%2 == 0 {
			left, right = current, sibling
		} else {
			left, right = sibling, current
		}
		current = hashPair(left, right)
		idx /= 2
	}

	return current == root
}

func hashPair(left, right Hash) Hash {
	var buf [64]byte
	copy(buf[:32], left[:])
	copy(buf[32:], right[:])
	return sha256.Sum256(buf[:])
}
