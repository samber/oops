package oops

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWithMergedBuilder(t *testing.T) {
	parent := WithBuilder(context.Background(), In("api").With("request", "r1", "stage", "api"))
	billing := WithMergedBuilder(parent, Tags("billing").With("stage", "billing"))
	retry := WithMergedBuilder(billing, With("attempt", 2))

	combined := FromContext(retry).New("failed").(OopsError)
	require.Equal(t, "api", combined.Domain())
	require.Equal(t, []string{"billing"}, combined.Tags())
	require.Equal(t, map[string]any{"request": "r1", "stage": "billing", "attempt": 2}, combined.Context())

	original := FromContext(parent).New("failed").(OopsError)
	require.Empty(t, original.Tags())
	require.Equal(t, map[string]any{"request": "r1", "stage": "api"}, original.Context())
	middle := FromContext(billing).New("failed").(OopsError)
	require.NotContains(t, middle.Context(), "attempt")

	replacement := FromContext(WithBuilder(parent, In("worker"))).New("failed").(OopsError)
	require.Equal(t, "worker", replacement.Domain())
	require.Empty(t, replacement.Context())
}

func TestWithMergedBuilderWithoutParent(t *testing.T) {
	ctx := WithMergedBuilder(context.Background(), In("worker"))
	require.Equal(t, "worker", FromContext(ctx).New("failed").(OopsError).Domain())
	ctx = WithMergedBuilder(ctx, OopsErrorBuilder{})
	require.Equal(t, "worker", FromContext(ctx).New("failed").(OopsError).Domain())
}
