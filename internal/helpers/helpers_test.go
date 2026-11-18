package helpers

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/jofosuware/small-business-management-app/internal/config"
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

func TestIsAuthenticatedReflectsSessionState(t *testing.T) {
	session := scs.New()
	NewHandlers(&config.AppConfig{Session: session})
	handler := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsAuthenticated(r) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))

	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want %d", anonymous.Code, http.StatusUnauthorized)
	}

	authenticatedHandler := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session.Put(r.Context(), "user_id", 1)
		if !IsAuthenticated(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	authenticated := httptest.NewRecorder()
	authenticatedHandler.ServeHTTP(authenticated, httptest.NewRequest(http.MethodGet, "/", nil))
	if authenticated.Code != http.StatusNoContent {
		t.Fatalf("authenticated status = %d, want %d", authenticated.Code, http.StatusNoContent)
	}
}

func TestClientAndServerErrorWriteExpectedStatuses(t *testing.T) {
	NewHandlers(&config.AppConfig{
		InfoLog:  log.New(io.Discard, "", 0),
		ErrorLog: log.New(io.Discard, "", 0),
	})
	clientResponse := httptest.NewRecorder()
	ClientError(clientResponse, http.StatusBadRequest)
	if clientResponse.Code != http.StatusBadRequest {
		t.Fatalf("client error status = %d", clientResponse.Code)
	}

	serverResponse := httptest.NewRecorder()
	ServerError(serverResponse, io.ErrUnexpectedEOF)
	if serverResponse.Code != http.StatusInternalServerError {
		t.Fatalf("server error status = %d", serverResponse.Code)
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
