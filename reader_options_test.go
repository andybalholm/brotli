package brotli

import (
	"bytes"
	"encoding/hex"
	"io"
	"testing"
)

func TestReaderLargeWindowOptions(t *testing.T) {
	// Reference Brotli CLI, quality 11, windows 25 and 30. Contains backreferences.
	for _, encoded := range []string{
		"1159fd7f047e67821d3bc54a87d99742506f452497204674a990c656043d56216084fc931cf52200",
		"115efd7f047e67821d3bc54a87d99742506f452497204674a990c656043d56216084fc931cf52200",
	} {
		data, err := hex.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadAll(NewReader(bytes.NewReader(data))); err == nil {
			t.Fatal("ordinary reader accepted a large-window stream")
		}
		r := NewReaderOptions(bytes.NewReader(data), ReaderOptions{LargeWindow: true})
		want := bytes.Repeat([]byte("Brotli PDF stream\n"), 4096)
		for _, input := range []io.Reader{bytes.NewReader(data), &oneByteReader{data: string(data)}} {
			r.Reset(input)
			got, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("decode: len=%d err=%v", len(got), err)
			}
		}
		// Reset must retain options even after an unrecoverable decode error.
		r.Reset(bytes.NewReader([]byte{0x11, 0x9f}))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("invalid window accepted")
		}
		r.Reset(bytes.NewReader(data))
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("reset after error: %v", err)
		}
		for i := 0; i < len(data); i++ {
			r.Reset(bytes.NewReader(data[:i]))
			if _, err := io.ReadAll(r); err == nil {
				t.Fatalf("truncation at %d accepted", i)
			}
		}
	}
}

func TestReaderLargeWindowMinimumAndOrdinaryStreams(t *testing.T) {
	minimum, _ := hex.DecodeString("110a22000242726f746c69205044462073747265616d0a03")
	r := NewReaderOptions(bytes.NewReader(minimum), ReaderOptions{LargeWindow: true})
	got, err := io.ReadAll(r)
	if err != nil || string(got) != "Brotli PDF stream\n" {
		t.Fatalf("minimum window: %q %v", got, err)
	}
	var compressed bytes.Buffer
	w := NewWriter(&compressed)
	if _, err := w.Write([]byte("ordinary")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r.Reset(bytes.NewReader(compressed.Bytes()))
	got, err = io.ReadAll(r)
	if err != nil || string(got) != "ordinary" {
		t.Fatalf("ordinary: %q %v", got, err)
	}
	for _, invalid := range [][]byte{{0x11, 0x09}, {0x11, 0x1f}, {0x91, 0x19}} {
		r.Reset(bytes.NewReader(invalid))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatalf("invalid header accepted: %x", invalid)
		}
	}
}

func TestReaderMaxWindowSize(t *testing.T) {
	data := bytes.Repeat([]byte("Brotli window size\n"), 1000)
	for lgwin := 10; lgwin <= 24; lgwin++ {
		var compressed bytes.Buffer
		w := NewWriterOptions(&compressed, WriterOptions{Quality: 5, LGWin: lgwin})
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		window := 1<<lgwin - 16
		for _, limit := range []int{0, -1, window, window + 1, window - 1} {
			r := NewReaderOptions(bytes.NewReader(compressed.Bytes()), ReaderOptions{MaxWindowSize: limit})
			got, err := io.ReadAll(r)
			if limit == window-1 {
				if err != decodeError(decoderErrorWindowTooLarge) {
					t.Fatalf("lgwin %d, limit %d: got %v, want WINDOW_TOO_LARGE", lgwin, limit, err)
				}
				// Reset must retain the limit after the error.
				r.Reset(bytes.NewReader(compressed.Bytes()))
				if _, err := io.ReadAll(r); err != decodeError(decoderErrorWindowTooLarge) {
					t.Fatalf("lgwin %d, limit %d, after Reset: got %v, want WINDOW_TOO_LARGE", lgwin, limit, err)
				}
				continue
			}
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("lgwin %d, limit %d: len=%d err=%v", lgwin, limit, len(got), err)
			}
		}
	}
}

func TestReaderMaxWindowSizeLargeWindow(t *testing.T) {
	// Reference Brotli CLI, quality 11, windows 25 and 30.
	window25, _ := hex.DecodeString("1159fd7f047e67821d3bc54a87d99742506f452497204674a990c656043d56216084fc931cf52200")
	window30, _ := hex.DecodeString("115efd7f047e67821d3bc54a87d99742506f452497204674a990c656043d56216084fc931cf52200")
	r := NewReaderOptions(bytes.NewReader(window25), ReaderOptions{LargeWindow: true, MaxWindowSize: 1<<25 - 16})
	if _, err := io.ReadAll(r); err != nil {
		t.Fatalf("window 25: %v", err)
	}
	r.Reset(bytes.NewReader(window30))
	if _, err := io.ReadAll(r); err != decodeError(decoderErrorWindowTooLarge) {
		t.Fatalf("window 30: got %v, want WINDOW_TOO_LARGE", err)
	}
}

// The declared window is checked when the header is read, before the window
// is allocated.
func TestReaderMaxWindowSizeBeforeAllocation(t *testing.T) {
	for _, stream := range [][]byte{
		// A window of 16 MiB and an uncompressed meta-block that fills it.
		{0xcf, 0xff, 0xff, 0xff},
		// An empty stream with a window of 16 MiB, as NewWriterV2 writes it.
		{0x3f},
	} {
		r := NewReaderOptions(bytes.NewReader(stream), ReaderOptions{MaxWindowSize: 1 << 20})
		if _, err := io.ReadAll(r); err != decodeError(decoderErrorWindowTooLarge) {
			t.Fatalf("%x: got %v, want WINDOW_TOO_LARGE", stream, err)
		}
		if r.ringbuffer != nil {
			t.Fatalf("%x: allocated a %d-byte ring buffer", stream, len(r.ringbuffer))
		}
	}
}
