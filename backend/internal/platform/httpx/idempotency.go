package httpx

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
)

var ErrIdempotencyConflict = errors.New("idempotency conflict")
var ErrIdempotencyRequired = errors.New("idempotency key is required")

type IdempotencyRecord struct {
	RequestHash  string
	ResponseCode int
	ResponseBody []byte
}

type IdempotencyStore interface {
	Lookup(userID int64, route, key string) (IdempotencyRecord, bool, error)
	Save(userID int64, route, key string, record IdempotencyRecord) error
}

func ReadIdempotencyKey(request *http.Request) (string, error) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if len(key) < 16 || len(key) > 128 {
		return "", ErrIdempotencyRequired
	}
	return key, nil
}

func ReadAndRestoreBody(request *http.Request) ([]byte, error) {
	if request.Body == nil {
		request.Body = io.NopCloser(bytes.NewReader(nil))
		return nil, nil
	}
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	_ = request.Body.Close()
	request.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}

func HashRequestBody(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func ReplayOrConflict(record IdempotencyRecord, requestHash string) error {
	if record.RequestHash != requestHash {
		return ErrIdempotencyConflict
	}
	return nil
}

type ResponseRecorder struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func NewResponseRecorder() *ResponseRecorder {
	return &ResponseRecorder{header: make(http.Header)}
}

func (r *ResponseRecorder) Header() http.Header {
	return r.header
}

func (r *ResponseRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *ResponseRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(body)
}

func (r *ResponseRecorder) Result() (int, []byte) {
	status := r.status
	if status == 0 {
		status = http.StatusOK
	}
	return status, append([]byte(nil), r.body.Bytes()...)
}
