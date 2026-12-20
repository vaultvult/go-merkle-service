package worker

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"testing"

	"github.com/vaultvult/go-merkle-service/internal/merkle"
)

func makeLeaves(n, count int) []merkle.Hash {
	out := make([]merkle.Hash, count)
	for i := 0; i < count; i++ {
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n*1000+i))
		out[i] = sha256.Sum256(b[:])
	}
	return out
}

func TestBatchRoot(t *testing.T) {
	p, err := New(4)
	if err != nil {
		t.Fatal(err)
	}

	batches := [][]merkle.Hash{
		makeLeaves(1, 10),
		makeLeaves(2, 20),
		makeLeaves(3, 5),
	}

	roots, err := BatchRoot(context.Background(), p, batches)
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != len(batches) {
		t.Fatalf("expected %d roots, got %d", len(batches), len(roots))
	}

	for i, leaves := range batches {
		tree, err := merkle.New(leaves)
		if err != nil {
			t.Fatal(err)
		}
		if roots[i] != [32]byte(tree.Root()) {
			t.Fatalf("batch %d root mismatch", i)
		}
	}
}
