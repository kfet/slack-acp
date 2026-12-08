package router

import (
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"testing"
)

type flakyMkdir struct {
	fails int
	calls int
}

func (f *flakyMkdir) MkdirAll(string, fs.FileMode) error {
	f.calls++
	if f.calls <= f.fails {
		return &fs.PathError{Op: "mkdirat", Path: "threads/C1", Err: fs.ErrExist}
	}
	return nil
}

func TestMkdirAllRetriesConcurrentCreate(t *testing.T) {
	f := &flakyMkdir{fails: 2}
	if err := mkdirAll(f, "threads/C1/1.0"); err != nil || f.calls != 3 {
		t.Fatalf("err %v after %d calls", err, f.calls)
	}
	f = &flakyMkdir{fails: 99}
	if err := mkdirAll(f, "threads/C1/1.0"); !errors.Is(err, fs.ErrExist) || f.calls != 4 {
		t.Fatalf("err %v after %d calls, want ErrExist after 4", err, f.calls)
	}
}

func TestCwdForConcurrentThreadsInOneChannel(t *testing.T) {
	r := newRouter(t, newFakeAgent())
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.cwdFor(ConvKey{ChannelID: "C1", ThreadTS: fmt.Sprintf("%d.0", i)}); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
