package security

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// RemoteAddr is deliberate: arbitrary forwarded headers must not bypass limits.
func HTTP(allowedOrigins []string) func(http.Handler) http.Handler {
	var trusted []*net.IPNet
	for _, cidr := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		_, network, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err == nil {
			trusted = append(trusted, network)
		}
	}
	origins := map[string]bool{}
	for _, o := range allowedOrigins {
		origins[o] = true
	}
	type bucket struct {
		start time.Time
		count int
	}
	buckets := map[string]bucket{}
	var mu sync.Mutex
	slots := make(chan struct{}, 32)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Cache-Control", "no-store")
			if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
				origin := r.Header.Get("Origin")
				if (origin != "" && !origins[origin]) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
					http.Error(w, "Origin forbidden", 403)
					return
				}
				// Browsers send Origin on cross-origin unsafe requests; non-browser API clients may omit it.
				if r.Body != nil && r.ContentLength != 0 && !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
					http.Error(w, "JSON required", 415)
					return
				}
			}
			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
			for _, network := range trusted {
				if network.Contains(net.ParseIP(ip)) {
					if forwarded := net.ParseIP(r.Header.Get("X-Real-IP")); forwarded != nil {
						ip = forwarded.String()
					}
					break
				}
			}
			limit := 120
			group := "api"
			if strings.HasPrefix(r.URL.Path, "/api/users/") && r.Method == "POST" {
				limit = 10
				group = "auth"
			}
			if strings.HasPrefix(r.URL.Path, "/api/chat") && r.Method == "POST" {
				limit = 10
				group = "chat"
			}
			now := time.Now()
			key := ip + ":" + group
			mu.Lock()
			if len(buckets) >= 10000 {
				for k, b := range buckets {
					if now.Sub(b.start) >= time.Minute {
						delete(buckets, k)
					}
				}
			}
			b, exists := buckets[key]
			if !exists && len(buckets) >= 10000 {
				mu.Unlock()
				http.Error(w, "Too many requests", 429)
				return
			}
			if now.Sub(b.start) >= time.Minute {
				b = bucket{start: now}
			}
			b.count++
			buckets[key] = b
			mu.Unlock()
			if b.count > limit {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "Too many requests", 429)
				return
			}
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				http.Error(w, "Server busy", 503)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			next.ServeHTTP(w, r)
		})
	}
}
