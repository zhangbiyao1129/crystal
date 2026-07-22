package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidSignature = errors.New("invalid stripe signature")

func SignBody(body []byte, secret string, timestamp int64) string {
	message := strconv.FormatInt(timestamp, 10) + "." + string(body)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(message))
	return fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))
}

func VerifySignature(body []byte, header, secret string, now int64) error {
	var timestamp int64
	signatures := make([]string, 0, 1)
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "t":
			timestamp, _ = strconv.ParseInt(value, 10, 64)
		case "v1":
			if value != "" {
				signatures = append(signatures, value)
			}
		}
	}
	if timestamp == 0 || len(signatures) == 0 || abs(now-timestamp) > 300 {
		return ErrInvalidSignature
	}
	expected := SignBody(body, secret, timestamp)
	_, expectedSignature, _ := strings.Cut(expected, "v1=")
	for _, signature := range signatures {
		if hmac.Equal([]byte(signature), []byte(expectedSignature)) {
			return nil
		}
	}
	return ErrInvalidSignature
}

func abs(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}

func CurrentUnix() int64 {
	return time.Now().Unix()
}
