package metrics

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
)

type Metrics struct {
	TotalRequests        atomic.Int64
	OriginServed         atomic.Int64
	ShelbyServed         atomic.Int64
	ShelbyFallbacks      atomic.Int64
	ShelbyUploadAttempts atomic.Int64
	ShelbyUploadSuccess  atomic.Int64
	ShelbyUploadFailures atomic.Int64
	BytesFromOrigin      atomic.Int64
	BytesFromShelby      atomic.Int64
	BytesOffloaded       atomic.Int64 // estimated bytes not sent from origin due to Shelby hits
	HotObjectsCount      atomic.Int64
	UploadingCount       atomic.Int64
	LiveCacheEntries     atomic.Int64
}

type snapshot struct {
	TotalRequests        int64 `json:"total_requests"`
	OriginServed         int64 `json:"origin_served"`
	ShelbyServed         int64 `json:"shelby_served"`
	ShelbyFallbacks      int64 `json:"shelby_fallbacks"`
	ShelbyUploadAttempts int64 `json:"shelby_upload_attempts"`
	ShelbyUploadSuccess  int64 `json:"shelby_upload_successes"`
	ShelbyUploadFailures int64 `json:"shelby_upload_failures"`
	BytesFromOrigin      int64 `json:"bytes_from_origin"`
	BytesFromShelby      int64 `json:"bytes_from_shelby"`
	BytesOffloaded       int64 `json:"bytes_offloaded_estimate"`
	HotObjectsCount      int64 `json:"hot_objects_count"`
	UploadingCount       int64 `json:"uploading_count"`
	LiveCacheEntries     int64 `json:"live_cache_entries"`
}

func (m *Metrics) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := snapshot{
			TotalRequests:        m.TotalRequests.Load(),
			OriginServed:         m.OriginServed.Load(),
			ShelbyServed:         m.ShelbyServed.Load(),
			ShelbyFallbacks:      m.ShelbyFallbacks.Load(),
			ShelbyUploadAttempts: m.ShelbyUploadAttempts.Load(),
			ShelbyUploadSuccess:  m.ShelbyUploadSuccess.Load(),
			ShelbyUploadFailures: m.ShelbyUploadFailures.Load(),
			BytesFromOrigin:      m.BytesFromOrigin.Load(),
			BytesFromShelby:      m.BytesFromShelby.Load(),
			BytesOffloaded:       m.BytesOffloaded.Load(),
			HotObjectsCount:      m.HotObjectsCount.Load(),
			UploadingCount:       m.UploadingCount.Load(),
			LiveCacheEntries:     m.LiveCacheEntries.Load(),
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s)
	}
}
