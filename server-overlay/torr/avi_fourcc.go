package torr

import (
	"encoding/binary"
	"io"
	"strings"
)

// Samsung TVs decode MPEG-4 ASP, but their AVI demuxer may reject the stream
// when it is labelled XviD/DivX. Relabel it as generic MP4V on the fly: the
// replacement has the same length, so offsets, ranges and file size are intact.
const aviHeaderScan = 16 << 10

type aviFourCCReader struct {
	source  io.ReadSeeker
	pos     int64
	scanned bool
	patches []int64 // absolute offsets of FourCC fields to replace
}

func newAVIFourCCReader(source io.ReadSeeker) *aviFourCCReader {
	return &aviFourCCReader{source: source}
}

func (r *aviFourCCReader) Seek(offset int64, whence int) (int64, error) {
	pos, err := r.source.Seek(offset, whence)
	if err == nil {
		r.pos = pos
	}
	return pos, err
}

func (r *aviFourCCReader) Read(p []byte) (int, error) {
	// Seeks into the video body never wait for the header.
	if !r.scanned && r.pos < aviHeaderScan {
		if err := r.scan(); err != nil {
			return 0, err
		}
	}
	n, err := r.source.Read(p)
	for _, field := range r.patches {
		for i := int64(0); i < 4; i++ {
			if at := field + i - r.pos; at >= 0 && at < int64(n) {
				p[at] = "MP4V"[i]
			}
		}
	}
	r.pos += int64(n)
	return n, err
}

func (r *aviFourCCReader) scan() error {
	if _, err := r.source.Seek(0, io.SeekStart); err != nil {
		return err
	}
	head := make([]byte, aviHeaderScan)
	n, err := io.ReadFull(r.source, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	if _, err = r.source.Seek(r.pos, io.SeekStart); err != nil {
		return err
	}
	r.patches = aviFourCCOffsets(head[:n])
	r.scanned = true
	return nil
}

func isMPEG4ASPTag(tag []byte) bool {
	switch strings.ToUpper(string(tag)) {
	case "XVID", "DIVX", "DX50":
		return true
	}
	return false
}

// aviFourCCOffsets walks the RIFF header and returns the codec tag positions of
// MPEG-4 ASP video streams. Other codecs, including DIV3, are left untouched.
func aviFourCCOffsets(b []byte) (found []int64) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "AVI " {
		return nil
	}
	handler := -1 // fccHandler of the current video stream
	for at := 12; at+8 <= len(b); {
		id, size, data := string(b[at:at+4]), int64(binary.LittleEndian.Uint32(b[at+4:])), at+8
		if id == "LIST" && data+4 <= len(b) {
			switch string(b[data : data+4]) {
			case "strl":
				handler = -1
				fallthrough
			case "hdrl":
				at = data + 4 // descend
				continue
			case "movi":
				return found
			}
		}
		if id == "strh" && size >= 8 && data+8 <= len(b) && string(b[data:data+4]) == "vids" {
			handler = data + 4
		}
		if id == "strf" && handler >= 0 && size >= 20 && data+20 <= len(b) && isMPEG4ASPTag(b[data+16:data+20]) {
			if isMPEG4ASPTag(b[handler : handler+4]) {
				found = append(found, int64(handler))
			}
			found = append(found, int64(data+16))
			handler = -1
		}
		next := int64(data) + size + size&1
		if next > int64(len(b)) {
			return found
		}
		at = int(next)
	}
	return found
}
