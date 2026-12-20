package merkle

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"testing"
)

func leafFromUint(i uint64) Hash {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], i)
	return sha256.Sum256(b[:])
}

func leaves(n int) []Hash {
	out := make([]Hash, n)
	for i := range out {
		out[i] = leafFromUint(uint64(i))
	}
	return out
}

func TestNew_EmptyReturnsError(t *testing.T) {
	_, err := New(nil)
	if !errors.Is(err, ErrEmptyLeaves) {
		t.Fatalf("expected ErrEmptyLeaves, got %v", err)
	}
}

func TestTree_SingleLeafRootEqualsLeaf(t *testing.T) {
	l := leaves(1)
	tree, err := New(l)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Root() != l[0] {
		t.Fatal("single-leaf tree root should equal the leaf")
	}
}

func TestTree_DeterministicRoot(t *testing.T) {
	t1, _ := New(leaves(5))
	t2, _ := New(leaves(5))
	if t1.Root() != t2.Root() {
		t.Fatal("same leaves must produce same root")
	}
}

func TestTree_ProofAndVerify(t *testing.T) {
	tests := []struct {
		name   string
		n      int
		target int
	}{
		{"single leaf", 1, 0},
		{"two leaves first", 2, 0},
		{"two leaves second", 2, 1},
		{"odd tree first", 5, 0},
		{"odd tree last", 5, 4},
		{"even tree middle", 8, 3},
		{"large tree", 257, 256},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree, err := New(leaves(tc.n))
			if err != nil {
				t.Fatal(err)
			}

			proof, err := tree.Proof(tc.target)
			if err != nil {
				t.Fatal(err)
			}

			if !Verify(proof, tree.Root()) {
				t.Fatalf("proof for index %d failed verification", tc.target)
			}

			// Tampered leaf must fail.
			tampered := *proof
			tampered.Leaf[0] ^= 0xFF
			if Verify(&tampered, tree.Root()) {
				t.Fatal("tampered proof unexpectedly verified")
			}
		})
	}
}

func TestTree_ProofOutOfRange(t *testing.T) {
	tree, _ := New(leaves(3))
	if _, err := tree.Proof(-1); !errors.Is(err, ErrLeafNotInTree) {
		t.Fatalf("expected ErrLeafNotInTree, got %v", err)
	}
	if _, err := tree.Proof(3); !errors.Is(err, ErrLeafNotInTree) {
		t.Fatalf("expected ErrLeafNotInTree, got %v", err)
	}
}

func TestVerify_NilProof(t *testing.T) {
	var root Hash
	if Verify(nil, root) {
		t.Fatal("nil proof must not verify")
	}
}

func BenchmarkNew_1024(b *testing.B) {
	l := leaves(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = New(l)
	}
}
