package worker

import (
	"context"

	"github.com/vaultvult/go-merkle-service/internal/merkle"
)

// BatchRoot computes the Merkle root for each leaf set using the bounded pool.
func BatchRoot(ctx context.Context, p *Pool, batches [][]merkle.Hash) ([][32]byte, error) {
	res, err := Run(ctx, p, batches, func(ctx context.Context, _ int, leaves []merkle.Hash) ([32]byte, error) {
		tree, err := merkle.New(leaves)
		if err != nil {
			return [32]byte{}, err
		}
		return tree.Root(), nil
	})
	if err != nil {
		return nil, err
	}

	roots := make([][32]byte, len(res))
	for i, r := range res {
		if r.Err != nil {
			return nil, r.Err
		}
		roots[i] = r.Value
	}
	return roots, nil
}
