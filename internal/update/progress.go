package update

import (
	"context"
	"io"
)

// Bytes here count only release assets, not the small manifest fetch.
type Progress struct {
	File            string
	Received, Total int64
	Committing      bool
}

func (p Progress) Percent() int {
	if p.Committing {
		return 100
	}
	if p.Total <= 0 || p.Received < 0 {
		return 0
	}
	return min(99, int(100*p.Received/p.Total))
}

type readHook struct{}
type counter struct {
	reader io.Reader
	tick   func(int)
}

func (c counter) Read(b []byte) (int, error) {
	n, e := c.reader.Read(b)
	if n > 0 {
		c.tick(n)
	}
	return n, e
}
func countBody(ctx context.Context, r io.Reader) io.Reader {
	if tick, ok := ctx.Value(readHook{}).(func(int)); ok {
		return counter{r, tick}
	}
	return r
}
