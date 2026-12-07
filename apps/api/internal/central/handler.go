package central

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var safeSegmentRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// TenantEntry maps a store code or admin email to a store backend instance.
type TenantEntry struct {
	StoreCode  string   `json:"store_code"`
	StoreSlug  string   `json:"store_slug"`
	StoreName  string   `json:"store_name"`
	APIBaseURL string   `json:"api_base_url"`
	Emails     []string `json:"emails,omitempty"`
	IsActive   bool     `json:"is_active"`
}

type tenantsFile struct {
	Tenants []TenantEntry `json:"tenants"`
}

// AppVersionInfo describes the latest and minimum required Android APK versions.
type AppVersionInfo struct {
	LatestVersionCode      int    `json:"latest_version_code"`
	LatestVersionName      string `json:"latest_version_name"`
	MinRequiredVersionCode int    `json:"min_required_version_code"`
	ForceUpdate            bool   `json:"force_update"`
	APKURL                 string `json:"apk_url"`
	SHA256                 string `json:"sha256"`
	ReleaseNotes           string `json:"release_notes"`
}

type otaAsset struct {
	Hash          string `json:"hash"`
	Key           string `json:"key"`
	ContentType   string `json:"contentType"`
	FileExtension string `json:"fileExtension,omitempty"`
	URL           string `json:"url"`
}

type otaManifest struct {
	ID             string         `json:"id"`
	CreatedAt      string         `json:"createdAt"`
	RuntimeVersion string         `json:"runtimeVersion"`
	LaunchAsset    otaAsset       `json:"launchAsset"`
	Assets         []otaAsset     `json:"assets"`
	Metadata       map[string]any `json:"metadata"`
	Extra          map[string]any `json:"extra"`
}

// Handler serves global mobile ecosystem endpoints (store resolver, Expo OTA, APK version).
type Handler struct {
	dataDir       string
	publicBaseURL string
}

func NewHandler(dataDir, publicBaseURL string) *Handler {
	return &Handler{
		dataDir:       dataDir,
		publicBaseURL: strings.TrimRight(strings.TrimSpace(publicBaseURL), "/"),
	}
}

func (h *Handler) ResolveStore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StoreCode string `json:"store_code"`
		Email     string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	code := strings.ToLower(strings.TrimSpace(req.StoreCode))
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if code == "" && email == "" {
		writeError(w, http.StatusBadRequest, "store_code or email is required")
		return
	}

	raw, err := os.ReadFile(filepath.Join(h.dataDir, "tenants.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "store not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load tenants registry")
		return
	}

	var registry tenantsFile
	if err := json.Unmarshal(raw, &registry); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid tenants registry format")
		return
	}

	for _, t := range registry.Tenants {
		if !t.IsActive {
			continue
		}
		if code != "" && strings.ToLower(strings.TrimSpace(t.StoreCode)) == code {
			writeJSON(w, http.StatusOK, map[string]string{
				"store_slug":   t.StoreSlug,
				"store_name":   t.StoreName,
				"api_base_url": strings.TrimRight(t.APIBaseURL, "/"),
			})
			return
		}
		if email != "" {
			for _, candidate := range t.Emails {
				if strings.ToLower(strings.TrimSpace(candidate)) == email {
					writeJSON(w, http.StatusOK, map[string]string{
						"store_slug":   t.StoreSlug,
						"store_name":   t.StoreName,
						"api_base_url": strings.TrimRight(t.APIBaseURL, "/"),
					})
					return
				}
			}
		}
	}

	writeError(w, http.StatusNotFound, "store not found")
}

func (h *Handler) GetOTAManifest(w http.ResponseWriter, r *http.Request) {
	channel := strings.TrimSpace(r.Header.Get("expo-channel-name"))
	if channel == "" {
		channel = "production"
	}
	runtimeVersion := strings.TrimSpace(r.Header.Get("expo-runtime-version"))
	if runtimeVersion == "" {
		writeError(w, http.StatusBadRequest, "expo-runtime-version header is required")
		return
	}

	if !safeSegmentRe.MatchString(channel) || !safeSegmentRe.MatchString(runtimeVersion) {
		writeError(w, http.StatusBadRequest, "invalid channel or runtime version")
		return
	}

	manifestPath := filepath.Join(h.dataDir, "ota", channel, runtimeVersion, "manifest.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load ota manifest")
		return
	}

	var manifest otaManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid ota manifest")
		return
	}

	currentID := strings.TrimSpace(r.Header.Get("expo-current-update-id"))
	if currentID != "" && currentID == manifest.ID {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	baseURL := h.resolveBaseURL(r)
	manifest.LaunchAsset.URL = absolutizeURL(baseURL, manifest.LaunchAsset.URL)
	for i := range manifest.Assets {
		manifest.Assets[i].URL = absolutizeURL(baseURL, manifest.Assets[i].URL)
	}
	if manifest.Assets == nil {
		manifest.Assets = []otaAsset{}
	}
	if manifest.Metadata == nil {
		manifest.Metadata = map[string]any{}
	}
	if manifest.Extra == nil {
		manifest.Extra = map[string]any{}
	}

	w.Header().Set("expo-protocol-version", "1")
	w.Header().Set("expo-sfv-version", "0")
	w.Header().Set("Cache-Control", "private, max-age=0")
	writeJSON(w, http.StatusOK, manifest)
}

func (h *Handler) ServeOTAAsset(w http.ResponseWriter, r *http.Request) {
	otaDir := filepath.Join(h.dataDir, "ota")
	fileServer := http.FileServer(http.Dir(otaDir))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.StripPrefix("/ota/assets/", fileServer).ServeHTTP(w, r)
}

func (h *Handler) GetAppVersion(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(filepath.Join(h.dataDir, "app-version.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "app version metadata not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load app version metadata")
		return
	}

	var info AppVersionInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid app version metadata")
		return
	}

	info.APKURL = absolutizeURL(h.resolveBaseURL(r), info.APKURL)
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, info)
}

func (h *Handler) ServeAPK(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("file")
	if !safeSegmentRe.MatchString(filename) || !strings.HasSuffix(strings.ToLower(filename), ".apk") {
		writeError(w, http.StatusBadRequest, "invalid apk filename")
		return
	}

	target := filepath.Join(h.dataDir, "apk", filename)
	if _, err := os.Stat(target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "apk not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to access apk")
		return
	}

	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	http.ServeFile(w, r, target)
}

func (h *Handler) resolveBaseURL(r *http.Request) string {
	if h.publicBaseURL != "" {
		return h.publicBaseURL
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if r.Host == "" {
		return ""
	}
	return scheme + "://" + r.Host
}

func absolutizeURL(baseURL, rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	if baseURL == "" {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "/") {
		return baseURL + trimmed
	}
	return baseURL + "/" + trimmed
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

