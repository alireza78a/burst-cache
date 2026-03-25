package testutil

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// FakeOrigin is a configurable test HTTP server simulating an origin.
type FakeOrigin struct {
	Mux *http.ServeMux
}

func NewFakeOrigin() *FakeOrigin {
	f := &FakeOrigin{Mux: http.NewServeMux()}
	f.Mux.HandleFunc("/", f.defaultHandler)
	return f
}

func (f *FakeOrigin) defaultHandler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// /status/{code} — return that status code
	if strings.HasPrefix(path, "/status/") {
		code, err := strconv.Atoi(strings.TrimPrefix(path, "/status/"))
		if err != nil {
			code = 500
		}
		w.WriteHeader(code)
		return
	}

	// /delay/{ms} — delay then return 200
	if strings.HasPrefix(path, "/delay/") {
		ms, err := strconv.Atoi(strings.TrimPrefix(path, "/delay/"))
		if err != nil {
			ms = 0
		}
		time.Sleep(time.Duration(ms) * time.Millisecond)
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "delayed %dms", ms)
		return
	}

	// /size/{bytes} — return a body of that size
	if strings.HasPrefix(path, "/size/") {
		n, err := strconv.Atoi(strings.TrimPrefix(path, "/size/"))
		if err != nil || n < 0 {
			n = 0
		}
		data := make([]byte, n)
		for i := range data {
			data[i] = 'x'
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(n))
		w.WriteHeader(http.StatusOK)
		w.Write(data)
		return
	}

	// /range-test — supports Range header for testing
	if path == "/range-test" {
		data := []byte("0123456789abcdef")
		// Simple range support for testing.
		rangeHdr := r.Header.Get("Range")
		if rangeHdr != "" {
			// Parse "bytes=start-end"
			rangeHdr = strings.TrimPrefix(rangeHdr, "bytes=")
			parts := strings.SplitN(rangeHdr, "-", 2)
			start, _ := strconv.Atoi(parts[0])
			end := len(data) - 1
			if len(parts) > 1 && parts[1] != "" {
				end, _ = strconv.Atoi(parts[1])
			}
			if start >= len(data) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			if end >= len(data) {
				end = len(data) - 1
			}
			slice := data[start : end+1]
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
			w.Header().Set("Content-Length", strconv.Itoa(len(slice)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(slice)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		w.Write(data)
		return
	}

	// Default: return path as body.
	body := fmt.Sprintf("origin:%s", path)
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, body)
}
