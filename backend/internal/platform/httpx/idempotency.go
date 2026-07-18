package httpx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrIdempotencyConflict = errors.New("idempotency conflict")
var ErrIdempotencyRequired = errors.New("idempotency key is required")
var ErrIdempotencyUnavailable = errors.New("idempotency store unavailable")

type IdempotencyRecord struct {
	RequestHash  string
	ResponseCode int
	ResponseBody []byte
}

type IdempotencyStore interface {
	Lookup(userID int64, route, key string) (IdempotencyRecord, bool, error)
	Save(userID int64, route, key string, record IdempotencyRecord) error
}

type UserIDFromContext func(context.Context) (int64, bool)

type SQLIdempotencyStore struct {
	pool *pgxpool.Pool
}

func NewSQLIdempotencyStore(pool *pgxpool.Pool) *SQLIdempotencyStore {
	return &SQLIdempotencyStore{pool: pool}
}

func (s *SQLIdempotencyStore) Lookup(userID int64, route, key string) (IdempotencyRecord, bool, error) {
	if s == nil || s.pool == nil {
		return IdempotencyRecord{}, false, ErrIdempotencyUnavailable
	}
	var record IdempotencyRecord
	var requestHash []byte
	err := s.pool.QueryRow(
		context.Background(),
		`SELECT request_hash, response_status, response_body
		 FROM idempotency_records
		 WHERE user_id = $1 AND route = $2 AND idempotency_key = $3`,
		userID, route, key,
	).Scan(&requestHash, &record.ResponseCode, &record.ResponseBody)
	if errors.Is(err, pgx.ErrNoRows) {
		return IdempotencyRecord{}, false, nil
	}
	if err != nil {
		return IdempotencyRecord{}, false, err
	}
	record.RequestHash = hex.EncodeToString(requestHash)
	return record, true, nil
}

func (s *SQLIdempotencyStore) Save(userID int64, route, key string, record IdempotencyRecord) error {
	if s == nil || s.pool == nil {
		return ErrIdempotencyUnavailable
	}
	_, err := s.pool.Exec(
		context.Background(),
		`INSERT INTO idempotency_records (
			user_id, route, idempotency_key, request_hash, response_status, response_body
		)
		VALUES ($1, $2, $3, decode($4, 'hex'), $5, $6)
		ON CONFLICT (user_id, route, idempotency_key) DO NOTHING`,
		userID, route, key, record.RequestHash, record.ResponseCode, record.ResponseBody,
	)
	return err
}

func ReadIdempotencyKey(request *http.Request) (string, error) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if len(key) < 16 || len(key) > 128 {
		return "", ErrIdempotencyRequired
	}
	return key, nil
}

func IdempotencyMiddleware(store IdempotencyStore, userID UserIDFromContext) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil || userID == nil || r.Method == http.MethodGet || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			key, err := ReadIdempotencyKey(r)
			if err != nil {
				WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
				return
			}
			id, ok := userID(r.Context())
			if !ok || id <= 0 {
				next.ServeHTTP(w, r)
				return
			}
			body, err := ReadAndRestoreBody(r)
			if err != nil {
				WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid request body")
				return
			}
			requestHash := HashRequestBody(body)
			route := r.Method + " " + r.URL.Path
			record, found, err := store.Lookup(id, route, key)
			if err != nil {
				WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "idempotency unavailable")
				return
			}
			if found {
				if err := ReplayOrConflict(record, requestHash); err != nil {
					WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key conflict")
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(record.ResponseCode)
				_, _ = w.Write(record.ResponseBody)
				return
			}

			recorder := NewResponseRecorder()
			next.ServeHTTP(recorder, r)
			status, responseBody := recorder.Result()
			for name, values := range recorder.Header() {
				for _, value := range values {
					w.Header().Add(name, value)
				}
			}
			w.WriteHeader(status)
			_, _ = w.Write(responseBody)
			if status >= http.StatusOK && status < http.StatusMultipleChoices {
				_ = store.Save(id, route, key, IdempotencyRecord{
					RequestHash:  requestHash,
					ResponseCode: status,
					ResponseBody: responseBody,
				})
			}
		})
	}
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
