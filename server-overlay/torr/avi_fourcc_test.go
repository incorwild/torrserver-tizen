package torr

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func aviChunk(id string, data []byte) []byte {
	b := append([]byte(id), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(data)))
	b = append(b, data...)
	if len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func aviStream(kind, handler, tag string) []byte {
	strh := make([]byte, 56)
	copy(strh, kind+handler)
	strf := make([]byte, 40)
	copy(strf[16:], tag)
	return aviChunk("LIST", append([]byte("strl"), append(aviChunk("strh", strh), aviChunk("strf", strf)...)...))
}

func testAVI(streams ...[]byte) []byte {
	hdrl := append([]byte("hdrl"), aviChunk("avih", make([]byte, 56))...)
	for _, s := range streams {
		hdrl = append(hdrl, s...)
	}
	body := append([]byte("AVI "), aviChunk("LIST", hdrl)...)
	body = append(body, aviChunk("LIST", append([]byte("movi"), bytes.Repeat([]byte("XVIDdata"), 8192)...))...)
	return aviChunk("RIFF", body)
}

func TestAVIFourCCRelabelsOnlyASP(t *testing.T) {
	video := testAVI(aviStream("vids", "xvid", "XVID"))
	if got := aviFourCCOffsets(video); len(got) != 2 || got[0] != 112 || got[1] != 188 {
		t.Fatalf("standard layout: %v", got)
	}
	if got := aviFourCCOffsets(testAVI(aviStream("auds", "xvid", "XVID"), aviStream("vids", "\x00\x00\x00\x00", "DX50"))); len(got) != 1 {
		t.Fatalf("audio first: %v", got)
	}
	for _, tag := range []string{"H264", "DIV3", "MP4V"} {
		if got := aviFourCCOffsets(testAVI(aviStream("vids", tag, tag))); got != nil {
			t.Fatalf("%s changed: %v", tag, got)
		}
	}
	for n := 0; n < 400; n++ {
		aviFourCCOffsets(video[:n]) // truncated input must not panic
	}
	if aviFourCCOffsets([]byte("\x1aE\xdf\xa3 not an avi file")) != nil {
		t.Fatal("non-AVI changed")
	}
}

func TestAVIFourCCRangesAreConsistent(t *testing.T) {
	src := testAVI(aviStream("vids", "xvid", "XVID"))
	want := append([]byte(nil), src...)
	copy(want[112:], "MP4V")
	copy(want[188:], "MP4V")
	for _, rng := range []string{"", "bytes=0-", "bytes=0-113", "bytes=114-189", "bytes=190-400", "bytes=40000-50000", "bytes=-100"} {
		req := httptest.NewRequest("GET", "/x.avi", nil)
		expected := want
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		rec := httptest.NewRecorder()
		http.ServeContent(rec, req, "x.avi", time.Time{}, newBufferedStreamReader(newAVIFourCCReader(bytes.NewReader(src)), 4096))
		switch rng {
		case "bytes=0-113":
			expected = want[:114]
		case "bytes=114-189":
			expected = want[114:190]
		case "bytes=190-400":
			expected = want[190:401]
		case "bytes=40000-50000":
			expected = want[40000:50001]
		case "bytes=-100":
			expected = want[len(want)-100:]
		}
		if !bytes.Equal(rec.Body.Bytes(), expected) {
			t.Fatalf("range %q differs", rng)
		}
	}
	// One byte at a time: a tag split between reads is still replaced.
	r, got := newAVIFourCCReader(bytes.NewReader(src)), []byte{}
	for p := make([]byte, 1); ; {
		n, err := r.Read(p)
		got = append(got, p[:n]...)
		if err == io.EOF {
			break
		}
	}
	if !bytes.Equal(got, want) {
		t.Fatal("byte reads differ")
	}
}
