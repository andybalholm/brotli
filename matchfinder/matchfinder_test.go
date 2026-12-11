package matchfinder

import (
	"bytes"
	"errors"
	"testing"
)

type echoEncoder struct{}

func (echoEncoder) Encode(dst, src []byte, _ []Match, lastBlock bool) []byte {
	dst = append(dst, src...)
	if lastBlock {
		dst = append(dst, '!')
	}
	return dst
}

func (echoEncoder) Reset() {}

type failOnceWriter struct {
	writes int
	failAt int
	err    error
}

func (w *failOnceWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes == w.failAt {
		return 0, w.err
	}
	return len(p), nil
}

func TestWriterCloseAndStickyError(t *testing.T) {
	for _, blockSize := range []int{0, 4} {
		t.Run("after_close", func(t *testing.T) {
			var buf bytes.Buffer
			w := &Writer{
				Dest:        &buf,
				MatchFinder: NoMatchFinder{},
				Encoder:     echoEncoder{},
				BlockSize:   blockSize,
			}
			if _, err := w.Write([]byte("abc")); err != nil {
				t.Fatalf("Write: %v", err)
			}
			if err := w.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			want := buf.String()

			if n, err := w.Write([]byte("def")); err == nil || n != 0 {
				t.Fatalf("Write after Close (blockSize=%d): n=%d err=%v, want 0 and error", blockSize, n, err)
			}
			if err := w.Close(); err == nil {
				t.Fatalf("second Close (blockSize=%d): got nil, want error", blockSize)
			}
			if got := buf.String(); got != want {
				t.Fatalf("closed writer mutated output: got %q, want %q", got, want)
			}

			buf.Reset()
			w.Reset(&buf)
			if _, err := w.Write([]byte("xyz")); err != nil {
				t.Fatalf("Write after Reset: %v", err)
			}
			if err := w.Close(); err != nil {
				t.Fatalf("Close after Reset: %v", err)
			}
			if got := buf.String(); got != "xyz!" {
				t.Fatalf("after Reset: got %q, want %q", got, "xyz!")
			}
		})

		t.Run("sticky_error", func(t *testing.T) {
			errBoom := errors.New("boom")
			dst := &failOnceWriter{failAt: 1, err: errBoom}
			w := &Writer{
				Dest:        dst,
				MatchFinder: NoMatchFinder{},
				Encoder:     echoEncoder{},
				BlockSize:   blockSize,
			}
			if _, err := w.Write([]byte("abcdef")); err != errBoom {
				t.Fatalf("Write (blockSize=%d): got %v, want %v", blockSize, err, errBoom)
			}
			writesAfterFail := dst.writes
			if err := w.Close(); err != errBoom {
				t.Fatalf("Close after failed Write (blockSize=%d): got %v, want %v", blockSize, err, errBoom)
			}
			if dst.writes != writesAfterFail {
				t.Fatalf("Close called Dest.Write %d extra times after error", dst.writes-writesAfterFail)
			}
			if err := w.Close(); err == nil {
				t.Fatalf("second Close after error (blockSize=%d): got nil, want error", blockSize)
			}
		})
	}
}

func TestWriterFlush(t *testing.T) {
	for _, blockSize := range []int{0, 4} {
		var buf bytes.Buffer
		w := &Writer{
			Dest:        &buf,
			MatchFinder: NoMatchFinder{},
			Encoder:     TextEncoder{},
			BlockSize:   blockSize,
		}
		if _, err := w.Write([]byte("abcdef")); err != nil {
			t.Fatalf("Write (blockSize=%d): %v", blockSize, err)
		}
		if err := w.Flush(); err != nil {
			t.Fatalf("Flush (blockSize=%d): %v", blockSize, err)
		}
		if got := buf.String(); got != "abcdef" {
			t.Fatalf("after Flush (blockSize=%d): got %q, want %q", blockSize, got, "abcdef")
		}
		if err := w.Close(); err != nil {
			t.Fatalf("Close (blockSize=%d): %v", blockSize, err)
		}
		if err := w.Flush(); err != errWriterClosed {
			t.Fatalf("Flush after Close (blockSize=%d): got %v, want %v", blockSize, err, errWriterClosed)
		}
	}

	t.Run("not_a_flusher", func(t *testing.T) {
		var buf bytes.Buffer
		w := &Writer{Dest: &buf, MatchFinder: NoMatchFinder{}, Encoder: echoEncoder{}, BlockSize: 4}
		if _, err := w.Write([]byte("ab")); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != errFlushNotSupported {
			t.Fatalf("got %v, want %v", err, errFlushNotSupported)
		}
		if buf.Len() != 0 {
			t.Fatalf("Flush wrote %q", buf.String())
		}
	})

	// failAt 1 fails the write of the buffered block, 2 the write of what
	// the Encoder's Flush returns.
	for _, failAt := range []int{1, 2} {
		t.Run("sticky_error", func(t *testing.T) {
			errBoom := errors.New("boom")
			w := &Writer{
				Dest:        &failOnceWriter{failAt: failAt, err: errBoom},
				MatchFinder: NoMatchFinder{},
				Encoder:     TextEncoder{},
				BlockSize:   4,
			}
			if _, err := w.Write([]byte("ab")); err != nil {
				t.Fatal(err)
			}
			if err := w.Flush(); err != errBoom {
				t.Fatalf("Flush (failAt=%d): got %v, want %v", failAt, err, errBoom)
			}
			if err := w.Flush(); err != errBoom {
				t.Fatalf("second Flush (failAt=%d): got %v, want %v", failAt, err, errBoom)
			}
		})
	}
}
