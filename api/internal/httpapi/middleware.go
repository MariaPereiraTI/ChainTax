package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	requestIDHeader = "X-Request-ID"
	requestIDBytes  = 16
	abbreviateKeep  = 4
)

type contextKey int

const requestIDKey contextKey = iota

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func newRequestID() string {
	var buf [requestIDBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand does not fail in practice; keep serving without an id.
		return ""
	}
	return hex.EncodeToString(buf[:])
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := s.now()
		recorder := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)

		attrs := []any{
			"request_id", requestIDFrom(r.Context()),
			"method", r.Method,
			"route", routeOf(r),
			"status", recorder.statusCode(),
			"duration_ms", s.now().Sub(start).Milliseconds(),
		}
		if address := r.PathValue("address"); address != "" {
			attrs = append(attrs, "wallet", abbreviate(address))
		}
		if ip := s.clientIP(r); ip != "" {
			attrs = append(attrs, "client_ip", ip)
		}
		if recorder.statusCode() >= http.StatusInternalServerError {
			s.logger.Error("request", attrs...)
			return
		}
		s.logger.Info("request", attrs...)
	})
}

func routeOf(r *http.Request) string {
	if r.Pattern == "" {
		return "unmatched"
	}
	return r.Pattern
}

// abbreviate shortens a wallet address so logs never carry it in full.
func abbreviate(address string) string {
	if len(address) <= abbreviateKeep*2+1 {
		return address
	}
	return address[:abbreviateKeep] + "…" + address[len(address)-abbreviateKeep:]
}

func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			value := recover()
			if value == nil {
				return
			}
			s.logger.Error("panic recovered",
				"request_id", requestIDFrom(r.Context()),
				"panic", fmt.Sprint(value),
			)
			w.Header().Set("Connection", "close")
			writeError(w, http.StatusInternalServerError, codeInternal, "internal server error")
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) rateLimit(next http.Handler) http.Handler {
	if s.limiter.disabled() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		retryAfter, allowed := s.limiter.allow(s.clientIP(r))
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retryAfter)))
			writeError(w, http.StatusTooManyRequests, codeRateLimited, "too many requests")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func retryAfterSeconds(d time.Duration) int {
	seconds := int(d / time.Second)
	if d%time.Second != 0 {
		seconds++
	}
	if seconds < 1 {
		return 1
	}
	return seconds
}

// clientIP resolves the caller. A forwarded header is used only when the
// deployment explicitly names it. Proxies that keep the client value append to
// it or add a line of their own, so the last entry of the last line is the one
// the proxy wrote; taking it defeats a forged value. A host that overwrites the
// header is unaffected.
func (s *Server) clientIP(r *http.Request) string {
	if s.proxyHeader != "" {
		if lines := r.Header.Values(s.proxyHeader); len(lines) > 0 {
			value := lines[len(lines)-1]
			if index := strings.LastIndexByte(value, ','); index >= 0 {
				value = value[index+1:]
			}
			if ip := strings.TrimSpace(value); ip != "" {
				return ip
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

type statusRecorder struct {
	http.ResponseWriter
	status  int
	written bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.written {
		return
	}
	r.status = code
	r.written = true
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if !r.written {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}

func (r *statusRecorder) statusCode() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}
