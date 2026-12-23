package view

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chuccp/go-view/async"
)

func TestImageListLoaderPreservesOrderAndLimitsWorkers(t *testing.T) {
	pool := async.NewPool(2, 8)
	defer pool.Close()
	loader := NewImageListLoader(NewImageLoaderWithPool(16, pool), 8)
	var active atomic.Int32
	var maximum atomic.Int32
	requests := make([]ImageListRequest, 12)
	for i := range requests {
		index := i
		requests[i] = ImageListRequest{
			Source: ImageSourceFunc{
				Key: fmt.Sprintf("ordered-%d", index),
				LoadFunc: func(ctx context.Context, _, _ int) (*Image, error) {
					current := active.Add(1)
					for {
						previous := maximum.Load()
						if current <= previous || maximum.CompareAndSwap(previous, current) {
							break
						}
					}
					time.Sleep(5 * time.Millisecond)
					active.Add(-1)
					return NewImage(index+1, 1), ctx.Err()
				},
			},
			Width: 20, Height: 10,
		}
	}
	task := loader.Load(context.Background(), requests, nil)
	results := task.Wait()
	if maximum.Load() > 2 {
		t.Fatalf("maximum workers = %d, want <= 2", maximum.Load())
	}
	if len(results) != len(requests) {
		t.Fatalf("results = %d, want %d", len(results), len(requests))
	}
	for index, result := range results {
		if result.Index != index || result.Err != nil || result.Image == nil ||
			result.Image.Width != index+1 {
			t.Fatalf("result[%d] = %+v", index, result)
		}
	}
}

func TestImageListLoaderDeduplicatesSharedSources(t *testing.T) {
	pool := async.NewPool(3, 8)
	defer pool.Close()
	imageLoader := NewImageLoaderWithPool(16, pool)
	loader := NewImageListLoader(imageLoader, 3)
	var loads atomic.Int32
	source := ImageSourceFunc{
		Key: "shared",
		LoadFunc: func(context.Context, int, int) (*Image, error) {
			loads.Add(1)
			return NewImage(32, 18), nil
		},
	}
	requests := make([]ImageListRequest, 20)
	for i := range requests {
		requests[i] = ImageListRequest{Source: source, Width: 64, Height: 36}
	}
	results := loader.Load(context.Background(), requests, nil).Wait()
	if loads.Load() != 1 {
		t.Fatalf("loads = %d, want 1", loads.Load())
	}
	for index, result := range results {
		if result.Err != nil || result.Image == nil || result.Image != results[0].Image {
			t.Fatalf("result[%d] = %+v", index, result)
		}
	}
}

func TestImageListLoaderProgressAndCancellation(t *testing.T) {
	pool := async.NewPool(2, 8)
	defer pool.Close()
	loader := NewImageListLoader(NewImageLoaderWithPool(8, pool), 2)
	started := make(chan struct{}, 1)
	requests := make([]ImageListRequest, 5)
	for i := range requests {
		requests[i] = ImageListRequest{
			Source: ImageSourceFunc{
				Key: "cancel",
				LoadFunc: func(ctx context.Context, _, _ int) (*Image, error) {
					select {
					case started <- struct{}{}:
					default:
					}
					<-ctx.Done()
					return nil, ctx.Err()
				},
			},
			Width: 20, Height: 10,
		}
	}
	var progressEvents atomic.Int32
	task := loader.Load(context.Background(), requests, func(ImageListProgress) {
		progressEvents.Add(1)
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("batch load did not start")
	}
	task.Cancel()
	results := task.Wait()
	if len(results) != len(requests) {
		t.Fatalf("results = %d, want %d", len(results), len(requests))
	}
	for index, result := range results {
		if !errors.Is(result.Err, context.Canceled) {
			t.Fatalf("result[%d] error = %v, want canceled", index, result.Err)
		}
	}
	if progressEvents.Load() > int32(len(requests)) {
		t.Fatalf("progress events = %d", progressEvents.Load())
	}
}

func TestImageListLoaderRequiresContext(t *testing.T) {
	pool := async.NewPool(2, 4)
	defer pool.Close()
	loader := NewImageListLoader(NewImageLoaderWithPool(4, pool), 2)
	results := loader.Load(nil, []ImageListRequest{{
		Source: ImageSourceFunc{Key: "missing-context"},
		Width:  10,
		Height: 10,
	}}, nil).Wait()
	if len(results) != 1 || !errors.Is(results[0].Err, ErrImageListContextRequired) {
		t.Fatalf("results = %+v", results)
	}
}
