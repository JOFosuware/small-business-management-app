package helpers

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"mime/multipart"
	"testing"
)

type testMultipartFile struct {
	*bytes.Reader
}

func (testMultipartFile) Close() error { return nil }

func TestProcessImageResizesValidPNG(t *testing.T) {
	var input bytes.Buffer
	if err := png.Encode(&input, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}

	output, err := ProcessImage(testMultipartFile{Reader: bytes.NewReader(input.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Bounds().Size(); got.X != 100 || got.Y != 100 {
		t.Fatalf("got image size %dx%d, want 100x100", got.X, got.Y)
	}
}

func TestProcessImageRejectsOversizedDimensionsBeforeDecode(t *testing.T) {
	input := oversizedPNGHeader(5000, 5000)
	if _, err := ProcessImage(testMultipartFile{Reader: bytes.NewReader(input)}); err == nil {
		t.Fatal("expected oversized image dimensions to be rejected")
	}
}

func oversizedPNGHeader(width, height uint32) []byte {
	const signature = "\x89PNG\r\n\x1a\n"
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header[0:4], width)
	binary.BigEndian.PutUint32(header[4:8], height)
	header[8] = 8
	header[9] = 2

	var data bytes.Buffer
	data.WriteString(signature)
	_ = binary.Write(&data, binary.BigEndian, uint32(len(header)))
	data.WriteString("IHDR")
	data.Write(header)
	checksum := crc32.ChecksumIEEE(append([]byte("IHDR"), header...))
	_ = binary.Write(&data, binary.BigEndian, checksum)
	return data.Bytes()
}

var _ multipart.File = testMultipartFile{}
