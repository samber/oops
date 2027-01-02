package oops

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrorsIs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(is *assert.Assertions)
	}{
		{
			name: "Errorf",
			run: func(is *assert.Assertions) {
				err := Errorf("Error: %w", fs.ErrExist)
				is.ErrorIs(err, fs.ErrExist)
			},
		},
		{
			name: "Wrap",
			run: func(is *assert.Assertions) {
				err := Wrap(fs.ErrExist)
				is.ErrorIs(err, fs.ErrExist)
			},
		},
		{
			name: "Wrap_reflexive",
			run: func(is *assert.Assertions) {
				err := Wrap(fs.ErrExist)
				is.ErrorIs(err, err) //nolint:testifylint
			},
		},
		{
			name: "Wrapf",
			run: func(is *assert.Assertions) {
				err := Wrapf(fs.ErrExist, "Error: %w", assert.AnError)
				is.ErrorIs(err, fs.ErrExist)
			},
		},
		{
			name: "Join_first",
			run: func(is *assert.Assertions) {
				err := Join(fs.ErrExist, assert.AnError)
				is.ErrorIs(err, fs.ErrExist)
			},
		},
		{
			name: "Join_second",
			run: func(is *assert.Assertions) {
				err := Join(assert.AnError, fs.ErrExist)
				is.ErrorIs(err, fs.ErrExist)
			},
		},
		{
			name: "Recover",
			run: func(is *assert.Assertions) {
				err := Recover(func() { panic(fs.ErrExist) })
				is.ErrorIs(err, fs.ErrExist)
			},
		},
		{
			name: "Recoverf",
			run: func(is *assert.Assertions) {
				err := Recoverf(func() { panic(fs.ErrExist) }, "Error: %w", assert.AnError)
				is.ErrorIs(err, fs.ErrExist)
			},
		},
		{
			// Two independently created OopsErrors must not match each other.
			// Previously, Is() returned true for any OopsError target regardless of identity.
			name: "distinct_oops_errors_not_equal",
			run: func(is *assert.Assertions) {
				err1 := Errorf("error 1")
				err2 := Errorf("error 2")
				is.False(errors.Is(err1, err2)) //nolint:testifylint
				is.False(errors.Is(err2, err1)) //nolint:testifylint
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			tt.run(is)
		})
	}
}

func TestErrorsAs(t *testing.T) {
	t.Parallel()

	var anError error = &fs.PathError{Err: fs.ErrExist}

	tests := []struct {
		name  string
		errFn func() error
	}{
		{
			name:  "Errorf",
			errFn: func() error { return Errorf("Error: %w", anError) },
		},
		{
			name:  "Wrap",
			errFn: func() error { return Wrap(anError) },
		},
		{
			name:  "Wrapf",
			errFn: func() error { return Wrapf(anError, "Error: %w", assert.AnError) },
		},
		{
			name:  "Join_first",
			errFn: func() error { return Join(anError, assert.AnError) },
		},
		{
			name:  "Join_second",
			errFn: func() error { return Join(assert.AnError, anError) },
		},
		{
			name:  "Recover",
			errFn: func() error { return Recover(func() { panic(anError) }) },
		},
		{
			name:  "Recoverf",
			errFn: func() error { return Recoverf(func() { panic(anError) }, "Error: %w", assert.AnError) },
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)
			var target *fs.PathError
			is.ErrorAs(tt.errFn(), &target)
		})
	}
}

func TestOopsLayersDoesNotMutateOrAlias(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	var ctxCalls, userCalls, tenantCalls atomic.Int64
	nested := map[string]any{
		"lazy": func() int64 { return ctxCalls.Add(1) },
	}
	strVal := "initial"

	err := Tags("tag1", "tag2").
		With(
			"lazy", func() int64 { return ctxCalls.Add(1) },
			"ptr", &strVal,
			"nested", nested,
		).
		User("user-1", "lazy", func() int64 { return userCalls.Add(1) }, "role", "admin").
		Tenant("tenant-1", "lazy", func() int64 { return tenantCalls.Add(1) }, "plan", "pro").
		Errorf("boom")

	oopsErr, ok := AsOops(err)
	is.True(ok)

	layers1 := oopsErr.Layers()
	is.Len(layers1, 1)
	is.Equal("initial", layers1[0].Context["ptr"])
	is.Equal(int64(2), ctxCalls.Load())
	is.Equal(int64(1), userCalls.Load())
	is.Equal(int64(1), tenantCalls.Load())

	// Mutating the returned layer must not affect the OopsError.
	layers1[0].Tags[0] = "mutated-tag"
	layers1[0].Context["ptr"] = "mutated-ctx"
	layers1[0].Context["extra"] = "leaked"
	layers1[0].UserData["role"] = "mutated-role"
	layers1[0].TenantData["plan"] = "mutated-plan"
	if gotNested, ok := layers1[0].Context["nested"].(map[string]any); ok {
		gotNested["lazy"] = "mutated-nested"
	}

	// Second call must re-evaluate lazy functions and return uncorrupted values.
	layers2 := oopsErr.Layers()
	is.Len(layers2, 1)
	is.Equal([]string{"tag1", "tag2"}, layers2[0].Tags)
	is.Equal("initial", layers2[0].Context["ptr"])
	is.NotContains(layers2[0].Context, "extra")
	is.Equal("admin", layers2[0].UserData["role"])
	is.Equal("pro", layers2[0].TenantData["plan"])
	is.Equal(int64(4), ctxCalls.Load())
	is.Equal(int64(2), userCalls.Load())
	is.Equal(int64(2), tenantCalls.Load())

	// Caller-owned nested map must remain untouched (still holds the lazy func).
	_, stillFunc := nested["lazy"].(func() int64)
	is.True(stillFunc, "caller-supplied nested map must not be mutated in place")
}

func TestOopsLayersConcurrentReadSafety(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	val := "hello"
	err := Tags("a", "b").
		With(
			"key", "value",
			"ptr", &val,
			"lazy", func() string { return "computed" },
			"nested", map[string]any{
				"inner": func() string { return "nested-computed" },
			},
		).
		User("user-1", "name", "alice", slog.Group("profile", "tier", "gold")).
		Tenant("tenant-1", "org", "acme", slog.Group("billing", "seats", 10)).
		Errorf("concurrent failure")

	oopsErr, ok := AsOops(err)
	is.True(ok)

	const goroutines = 16
	const iterations = 50
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				_ = oopsErr.Layers()
				_ = oopsErr.Context()
				_, _ = oopsErr.User()
				_, _ = oopsErr.Tenant()
				_ = oopsErr.ToMap()
				_ = oopsErr.LogValue()
				_ = fmt.Sprintf("%+v", oopsErr)
			}
		}()
	}

	wg.Wait()
}
