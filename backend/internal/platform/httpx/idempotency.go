package httpx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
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
	Lookup(context.Context, int64, string, string) (IdempotencyRecord, bool, error)
	Save(context.Context, int64, string, string, IdempotencyRecord) error
}

type UserIDFromContext func(context.Context) (int64, bool)

type IdempotencyRequest struct {
	UserID      int64
	Route       string
	Key         string
	RequestHash string
}

type idempotencyRequestContextKey struct{}

func IdempotencyRequestFromContext(ctx context.Context) (IdempotencyRequest, bool) {
	request, ok := ctx.Value(idempotencyRequestContextKey{}).(IdempotencyRequest)
	return request, ok
}

func WithIdempotencyRequest(ctx context.Context, request IdempotencyRequest) context.Context {
	return context.WithValue(ctx, idempotencyRequestContextKey{}, request)
}

func RequestID(ctx context.Context) string {
	return middleware.GetReqID(ctx)
}

type SQLIdempotencyStore struct {
	pool *pgxpool.Pool
}

func NewSQLIdempotencyStore(pool *pgxpool.Pool) *SQLIdempotencyStore {
	return &SQLIdempotencyStore{pool: pool}
}

func (s *SQLIdempotencyStore) Lookup(ctx context.Context, userID int64, route, key string) (IdempotencyRecord, bool, error) {
	if s == nil || s.pool == nil {
		return IdempotencyRecord{}, false, ErrIdempotencyUnavailable
	}
	var record IdempotencyRecord
	var requestHash []byte
	err := s.pool.QueryRow(
		ctx,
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

func (s *SQLIdempotencyStore) Save(ctx context.Context, userID int64, route, key string, record IdempotencyRecord) error {
	if s == nil || s.pool == nil {
		return ErrIdempotencyUnavailable
	}
	_, err := s.pool.Exec(
		ctx,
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
			requestHash := HashIdempotencyRequest(r, body)
			route := r.Method + " " + r.URL.Path
			record, found, err := store.Lookup(r.Context(), id, route, key)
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

			requestContext := context.WithValue(r.Context(), idempotencyRequestContextKey{}, IdempotencyRequest{
				UserID:      id,
				Route:       route,
				Key:         key,
				RequestHash: requestHash,
			})
			next.ServeHTTP(w, r.WithContext(requestContext))
		})
	}
}

func LockIdempotencyKey(ctx context.Context, tx pgx.Tx, userID int64, route, key string) error {
	_, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 0))
	`, formatIdempotencyLockKey(userID, route, key))
	return err
}

func LookupIdempotencyRecord(ctx context.Context, tx pgx.Tx, userID int64, route, key string) (IdempotencyRecord, bool, error) {
	var record IdempotencyRecord
	var requestHash []byte
	err := tx.QueryRow(ctx, `
		SELECT request_hash, response_status, response_body
		FROM idempotency_records
		WHERE user_id = $1 AND route = $2 AND idempotency_key = $3
	`, userID, route, key).Scan(&requestHash, &record.ResponseCode, &record.ResponseBody)
	if errors.Is(err, pgx.ErrNoRows) {
		return IdempotencyRecord{}, false, nil
	}
	if err != nil {
		return IdempotencyRecord{}, false, err
	}
	record.RequestHash = hex.EncodeToString(requestHash)
	return record, true, nil
}

func SaveIdempotencyRecord(ctx context.Context, tx pgx.Tx, userID int64, route, key string, record IdempotencyRecord) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO idempotency_records (
			user_id, route, idempotency_key, request_hash, response_status, response_body
		)
		VALUES ($1, $2, $3, decode($4, 'hex'), $5, $6)
	`, userID, route, key, record.RequestHash, record.ResponseCode, record.ResponseBody)
	return err
}

func MarshalEnvelope(data any, requestID string) ([]byte, error) {
	return json.Marshal(struct {
		Data      any    `json:"data"`
		RequestID string `json:"request_id"`
	}{Data: data, RequestID: requestID})
}

func DecodeEnvelopeData(body []byte, target any) error {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	return json.Unmarshal(envelope.Data, target)
}

func formatIdempotencyLockKey(userID int64, route, key string) string {
	return strings.Join([]string{strconv.FormatInt(userID, 10), route, key}, ":")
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

func HashIdempotencyRequest(request *http.Request, body []byte) string {
	hash := sha256.New()
	writeHashPart(hash, body)
	for _, header := range []string{
		"X-Native-Build-Id",
		"X-Native-Platform",
		"X-Native-Device-Id-SHA256",
		"X-Native-Is-Physical",
	} {
		writeHashPart(hash, []byte(strings.TrimSpace(request.Header.Get(header))))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func writeHashPart(writer io.Writer, value []byte) {
	_, _ = io.WriteString(writer, strconv.Itoa(len(value)))
	_, _ = io.WriteString(writer, ":")
	_, _ = writer.Write(value)
}

func ReplayOrConflict(record IdempotencyRecord, requestHash string) error {
	if record.RequestHash != requestHash {
		return ErrIdempotencyConflict
	}
	return nil
}

func WriteIdempotencyConflict(response http.ResponseWriter, request *http.Request, err error) bool {
	if !errors.Is(err, ErrIdempotencyConflict) {
		return false
	}
	WriteErrorCode(response, request, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key conflict")
	return true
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
