package shelby

import (
	"testing"
	"time"
)

func TestObjectURL(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		bucket   string
		key      string
		want     string
	}{
		{
			name:     "basic",
			endpoint: "http://localhost:9001",
			bucket:   "0xdeadbeef",
			key:      "burst/obj/12345",
			want:     "http://localhost:9001/0xdeadbeef/burst/obj/12345",
		},
		{
			name:     "trailing slash on endpoint",
			endpoint: "http://localhost:9001/",
			bucket:   "0xdeadbeef",
			key:      "burst/obj/12345",
			want:     "http://localhost:9001/0xdeadbeef/burst/obj/12345",
		},
		{
			name:     "leading slash on key stripped",
			endpoint: "http://localhost:9001",
			bucket:   "0xdeadbeef",
			key:      "/burst/obj/12345",
			want:     "http://localhost:9001/0xdeadbeef/burst/obj/12345",
		},
		{
			name:     "multiple trailing slashes on endpoint",
			endpoint: "http://localhost:9001///",
			bucket:   "0xabc",
			key:      "k",
			want:     "http://localhost:9001/0xabc/k",
		},
		{
			name:     "https endpoint",
			endpoint: "https://shelby-gateway.example.com",
			bucket:   "0xfoo",
			key:      "burst/some_host_path/999",
			want:     "https://shelby-gateway.example.com/0xfoo/burst/some_host_path/999",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewS3Client(tt.endpoint, tt.bucket, "shelbyland", "", "", 5*time.Second)
			got := c.objectURL(tt.key)
			if got != tt.want {
				t.Fatalf("objectURL(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}
