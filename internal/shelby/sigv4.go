package shelby

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// signV4 signs an HTTP request using AWS Signature Version 4.
// This is required by the Shelby S3 Gateway for request authentication.
//
// The implementation covers the subset needed for Burst Cache:
//   - PUT with body (upload)
//   - GET without body (download)
//   - Path-style S3 URLs only
//   - No query-string signing (presigned URLs not used)
func signV4(req *http.Request, accessKey, secretKey, region, service string, payloadHash string) {
	now := time.Now().UTC()
	datestamp := now.Format("20060102")
	amzdate := now.Format("20060102T150405Z")

	req.Header.Set("x-amz-date", amzdate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	// Build sorted signed headers.
	// Always include host, x-amz-content-sha256, x-amz-date.
	// Also include any x-amz-meta-* headers already set on the request.
	headerKeys := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	headerVals := map[string]string{
		"host":                  req.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzdate,
	}
	for k := range req.Header {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "x-amz-meta-") {
			headerKeys = append(headerKeys, lk)
			headerVals[lk] = req.Header.Get(k)
		}
	}
	sort.Strings(headerKeys)
	signedHeaders := strings.Join(headerKeys, ";")

	var canonicalHeaders strings.Builder
	for _, k := range headerKeys {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteString(":")
		canonicalHeaders.WriteString(headerVals[k])
		canonicalHeaders.WriteString("\n")
	}

	// Canonical request.
	canonicalRequest := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s",
		req.Method,
		req.URL.Path,
		req.URL.RawQuery,
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	)

	// String to sign.
	credentialScope := fmt.Sprintf("%s/%s/%s/aws4_request", datestamp, region, service)
	stringToSign := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s\n%s",
		amzdate, credentialScope, sha256Hex([]byte(canonicalRequest)))

	// Signing key.
	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(datestamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))

	signature := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, credentialScope, signedHeaders, signature)
	req.Header.Set("Authorization", auth)
}

// sha256Hex returns the lowercase hex-encoded SHA-256 hash of data.
func sha256Hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

// emptyPayloadHash is the SHA-256 of an empty string.
var emptyPayloadHash = sha256Hex([]byte(""))
