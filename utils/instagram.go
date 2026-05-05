package utils

import (
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/xuri/excelize/v2"
)

// Maximum number of retries for API requests
const maxRetries = 10

// Instagram uses a modified base64 encoding for shortcodes
const instagramAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// ExtractShortcodeFromURL extracts the Instagram shortcode from a URL
func ExtractShortcodeFromURL(urlStr string) (string, error) {
	re := regexp.MustCompile(`instagram\.com/(?:p|reel|reels)/([A-Za-z0-9_-]+)`)
	matches := re.FindStringSubmatch(urlStr)
	if len(matches) < 2 {
		return "", fmt.Errorf("no Instagram shortcode found in URL: %s", urlStr)
	}
	return matches[1], nil
}

// ShortcodeToMediaID converts an Instagram shortcode to a media ID
func ShortcodeToMediaID(shortcode string) string {
	n := big.NewInt(0)
	for _, c := range shortcode {
		idx := strings.IndexRune(instagramAlphabet, c)
		if idx == -1 {
			continue
		}
		n.Mul(n, big.NewInt(64))
		n.Add(n, big.NewInt(int64(idx)))
	}
	return n.String()
}

// Response represents the top-level API response
type Response struct {
	Data struct {
		Comments struct {
			Edges []struct {
				Node InstagramComment `json:"node"`
			} `json:"edges"`
			PageInfo struct {
				EndCursor   string `json:"end_cursor"`
				HasNextPage bool   `json:"has_next_page"`
			} `json:"page_info"`
		} `json:"xdt_api__v1__media__media_id__comments__connection"`
	} `json:"data"`
}

// InstagramComment represents a single Instagram comment
type InstagramComment struct {
	ID              string `json:"pk"`
	Text            string `json:"text"`
	CreatedAt       int64  `json:"created_at"`
	LikeCount       int    `json:"comment_like_count"`
	ChildCommentCnt int    `json:"child_comment_count"`
	ParentCommentID string `json:"parent_comment_id"`
	User            struct {
		ID            string `json:"id"`
		Username      string `json:"username"`
		ProfilePicURL string `json:"profile_pic_url"`
		IsVerified    bool   `json:"is_verified"`
	} `json:"user"`
	ChildComments []InstagramComment `json:"child_comments,omitempty"`
}

// RepliesResponse represents the response structure for child comments
type RepliesResponse struct {
	Data struct {
		Replies struct {
			Edges []struct {
				Node InstagramComment `json:"node"`
			} `json:"edges"`
			PageInfo struct {
				EndCursor   string `json:"end_cursor"`
				HasNextPage bool   `json:"has_next_page"`
			} `json:"page_info"`
		} `json:"xdt_api__v1__media__media_id__comments__parent_comment_id__child_comments__connection"`
	} `json:"data"`
}

// InstagramConfig holds only the values that rotate between sessions and must be
// captured fresh from a live browser via HijackInstagramConfig().
// Static headers (accept, sec-fetch-*, content-type, x-ig-app-id, etc.) are
// hardcoded in applyRequestHeaders() and never need to change.
type InstagramConfig struct {
	// ── Auth / identity ──────────────────────────────────────────────────────
	CSRFToken string // csrftoken cookie + x-csrftoken header
	SessionID string // sessionid cookie
	UserID    string // ds_user_id cookie
	Cookies   string // full raw Cookie header

	// ── Rotating body fields shared by all requests ──────────────────────────
	AppID         string // av  (account-specific)
	RequestID     string // __req
	Hash          string // __hs
	Timestamp     string // __spin_t
	Revision      string // __rev
	HashSessionID string // __hsi
	Dynamic       string // __dyn
	CCG           string // __ccg  ("GOOD" / "MODERATE" / etc.)
	FbDtsg        string // fb_dtsg
	Jazoest       string // jazoest
	Lsd           string // lsd + x-fb-lsd header
	SpinR         string // __spin_r  (usually == Revision)

	// ── Per-request rotating fields — main comments ───────────────────────────
	Session string // __s
	CSR     string // __csr
	HSDP    string // __hsdp
	HBLP    string // __hblp
	SJSP    string // __sjsp
	DocID   string // doc_id

	// ── Per-request rotating fields — replies ────────────────────────────────
	RepliesRequestID            string
	RepliesSession              string
	RepliesCSR                  string
	RepliesHSDP                 string
	RepliesHBLP                 string
	RepliesSJSP                 string
	RepliesDocID                string
	RepliesFBFriendlyName       string
	RepliesFBAPIReqFriendlyName string

	// ── Rotating UA / Chrome version (changes with browser updates) ──────────
	UserAgent              string
	SecCHUA                string
	SecCHUAFullVersionList string

	// ── Tracking ─────────────────────────────────────────────────────────────
	LastTokenUpdate time.Time
	RequestCount    int
	TokenRotations  int
	FailureCount    int
}

// buildCommonFormData populates body fields shared by all request types.
// Static fields (__d, __user, __a, __comet_req, fb_api_caller_class, etc.)
// are hardcoded — only the rotating values come from config.
func buildCommonFormData(config *InstagramConfig) url.Values {
	formData := url.Values{}
	// Rotating
	formData.Set("av", config.AppID)
	formData.Set("__hs", config.Hash)
	formData.Set("__ccg", config.CCG)
	formData.Set("__rev", config.Revision)
	formData.Set("__hsi", config.HashSessionID)
	formData.Set("__dyn", config.Dynamic)
	formData.Set("fb_dtsg", config.FbDtsg)
	formData.Set("jazoest", config.Jazoest)
	formData.Set("lsd", config.Lsd)
	formData.Set("__spin_r", config.SpinR)
	formData.Set("__spin_t", config.Timestamp)
	// Static
	formData.Set("__d", "www")
	formData.Set("__user", "0")
	formData.Set("__a", "1")
	formData.Set("dpr", "1")
	formData.Set("__comet_req", "7")
	formData.Set("__spin_b", "trunk")
	formData.Set("__crn", "comet.igweb.PolarisClipsTabDesktopProfiledContentRoute")
	formData.Set("fb_api_caller_class", "RelayModern")
	formData.Set("server_timestamps", "true")
	return formData
}

// applyRequestHeaders sets request headers. Only the three rotating values
// (UA, Sec-Ch-Ua, x-csrftoken, lsd, cookies) come from config — everything
// else is static and never changes between sessions.
func applyRequestHeaders(req *http.Request, config *InstagramConfig) {
	// Static headers
	req.Header.Set("accept", "*/*")
	req.Header.Set("accept-language", "en-US,en;q=0.9")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("content-type", "application/x-www-form-urlencoded")
	req.Header.Set("origin", "https://www.instagram.com")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("priority", "u=1, i")
	req.Header.Set("sec-ch-prefers-color-scheme", "light")
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-model", "\"\"")
	req.Header.Set("sec-ch-ua-platform", "\"Linux\"")
	req.Header.Set("sec-ch-ua-platform-version", "\"\"")
	req.Header.Set("sec-fetch-dest", "empty")
	req.Header.Set("sec-fetch-mode", "cors")
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("x-asbd-id", "359341")
	req.Header.Set("x-ig-app-id", "936619743392459")
	req.Header.Set("x-ig-max-touch-points", "0")
	// Rotating
	req.Header.Set("user-agent", config.UserAgent)
	req.Header.Set("sec-ch-ua", config.SecCHUA)
	req.Header.Set("sec-ch-ua-full-version-list", config.SecCHUAFullVersionList)
	req.Header.Set("x-csrftoken", config.CSRFToken)
	req.Header.Set("x-fb-lsd", config.Lsd)
	req.Header.Set("Cookie", config.Cookies)
}

// updateInstagramConfigFromResponse refreshes rotating tokens from API response headers/body.
func updateInstagramConfigFromResponse(config *InstagramConfig, headers http.Header, responseBody string, isRepliesAPI bool) {
	config.RequestCount++
	wasTokenUpdated := false

	if isHTMLResponse(responseBody) {
		config.FailureCount++
		fmt.Printf("⚠️ Token rotation skipped: Instagram returned HTML (session likely expired)\n")
		return
	}

	var response map[string]interface{}
	if err := json.Unmarshal([]byte(responseBody), &response); err != nil {
		config.FailureCount++
		fmt.Printf("⚠️ Token rotation failed: %v\n", err)
		return
	}

	if extensions, ok := response["extensions"].(map[string]interface{}); ok {
		if serverMeta, ok := extensions["server_metadata"].(map[string]interface{}); ok {
			if flushTime, ok := serverMeta["time_at_flush_ms"]; ok {
				config.Timestamp = fmt.Sprintf("%.0f", flushTime.(float64)/1000)
				wasTokenUpdated = true
			}
		}
	}

	if headers != nil {
		if cookies := headers.Get("Set-Cookie"); cookies != "" {
			if m := regexp.MustCompile(`csrftoken=([^;]+)`).FindStringSubmatch(cookies); len(m) > 1 && m[1] != config.CSRFToken {
				config.CSRFToken = m[1]
				wasTokenUpdated = true
			}
			if m := regexp.MustCompile(`sessionid=([^;]+)`).FindStringSubmatch(cookies); len(m) > 1 && m[1] != config.SessionID {
				config.SessionID = m[1]
				wasTokenUpdated = true
			}
		}
		if v := headers.Get("X-CSRFToken"); v != "" && v != config.CSRFToken {
			config.CSRFToken = v
			wasTokenUpdated = true
		}
		if v := headers.Get("X-FB-LSD"); v != "" && v != config.Lsd {
			config.Lsd = v
			wasTokenUpdated = true
		}
	}

	if m := regexp.MustCompile(`"__rev"\s*:\s*"([^"]+)"`).FindStringSubmatch(responseBody); len(m) > 1 && m[1] != config.Revision {
		config.Revision = m[1]
		config.SpinR = m[1]
		wasTokenUpdated = true
	}
	if m := regexp.MustCompile(`"__s"\s*:\s*"([^"]+)"`).FindStringSubmatch(responseBody); len(m) > 1 {
		if isRepliesAPI && m[1] != config.RepliesSession {
			config.RepliesSession = m[1]
			wasTokenUpdated = true
		} else if !isRepliesAPI && m[1] != config.Session {
			config.Session = m[1]
			wasTokenUpdated = true
		}
	}
	if m := regexp.MustCompile(`"__hsi"\s*:\s*"([^"]+)"`).FindStringSubmatch(responseBody); len(m) > 1 && m[1] != config.HashSessionID {
		config.HashSessionID = m[1]
		wasTokenUpdated = true
	}

	if wasTokenUpdated {
		config.TokenRotations++
		config.LastTokenUpdate = time.Now()
		fmt.Printf("🔄 Config updated (requests: %d, rotations: %d)\n", config.RequestCount, config.TokenRotations)
	}
}

// ExtractInstagramComments is the main entry point. It expects a live config captured
// by HijackInitialCommentsRequest from hijack.go.
func ExtractInstagramComments(inputURL string, config *InstagramConfig) (string, []InstagramComment, error) {
	startTime := time.Now()
	fmt.Printf("🔍 Analyzing Instagram URL: %s\n", inputURL)
	fmt.Printf("⏱️ Extraction started at: %s\n", startTime.Format("15:04:05"))

	var mediaID string
	if strings.HasPrefix(inputURL, "http") {
		shortcode, err := ExtractShortcodeFromURL(inputURL)
		if err != nil {
			return "", nil, fmt.Errorf("extract shortcode: %w", err)
		}
		fmt.Printf("✅ Shortcode: %s\n", shortcode)
		mediaID = ShortcodeToMediaID(shortcode)
		fmt.Printf("🔄 Media ID: %s\n", mediaID)
	} else {
		isShortcode := false
		for _, c := range inputURL {
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '-' {
				isShortcode = true
				break
			}
		}
		if isShortcode {
			mediaID = ShortcodeToMediaID(inputURL)
			fmt.Printf("🔄 Shortcode %s → Media ID: %s\n", inputURL, mediaID)
		} else {
			mediaID = inputURL
			fmt.Printf("📋 Using media ID: %s\n", mediaID)
		}
	}

	fmt.Printf("📥 Scraping comments for media ID: %s\n", mediaID)
	SmartDelay(0, 0, false)

	comments, err := scrapeComments(mediaID, config)
	if err != nil {
		return "", nil, fmt.Errorf("scrape comments: %w", err)
	}

	totalComments := countAllComments(comments)
	totalReplies := countAllReplies(comments)
	fmt.Printf("📊 Main: %d  Replies: %d  Total: %d\n", len(comments), totalReplies, totalComments)

	elapsed := time.Since(startTime)
	fmt.Printf("🎯 Done in %dm %ds\n", int(elapsed.Minutes()), int(elapsed.Seconds())%60)

	allFlattened := flattenAllComments(comments)
	fmt.Printf("📋 Flattened: %d items\n", len(allFlattened))

	excelPath, err := exportInstagramCommentsToExcel(comments, inputURL)
	if err != nil {
		fmt.Printf("⚠️ Excel export failed: %v\n", err)
		return "", allFlattened, err
	}
	fmt.Printf("✅ Excel: %s\n", excelPath)
	return excelPath, allFlattened, nil
}

func scrapeComments(mediaID string, config *InstagramConfig) ([]InstagramComment, error) {
	allComments := []InstagramComment{}
	endCursor := ""
	hasNextPage := true
	pageCount := 0
	seenCommentIDs := make(map[string]bool)
	duplicateCount := 0

	HumanDelay()

	for hasNextPage {
		pageCount++
		fmt.Printf("📄 Page %d...\n", pageCount)
		if pageCount > 1 {
			SmartDelay(0, 0, false)
		}

		comments, cursor, hasMore, err := fetchCommentsPage(mediaID, endCursor, config)
		if err != nil {
			fmt.Printf("⚠️ Page %d error: %v\n", pageCount, err)
			if strings.Contains(err.Error(), "session expired or blocked") {
				return allComments, fmt.Errorf("instagram session expired after %d pages: %w", pageCount-1, err)
			}
			if len(comments) == 0 {
				if pageCount > 1 && len(allComments) > 0 {
					BatchDelay()
					continue
				}
				return allComments, err
			}
		}

		var wg sync.WaitGroup
		commentsChan := make(chan InstagramComment, len(comments))
		semaphore := make(chan struct{}, 10)

		for i := range comments {
			if comments[i].ChildCommentCnt > 0 {
				wg.Add(1)
				comment := comments[i]
				go func() {
					defer wg.Done()
					semaphore <- struct{}{}
					defer func() { <-semaphore }()
					ThinkingDelay()
					SmartDelay(1, 0, false)
					childComments, err := scrapeReplies(comment.ID, mediaID, config, 1, seenCommentIDs)
					if err != nil {
						fmt.Printf("⚠️ Replies error for %s: %v\n", comment.ID, err)
					} else {
						comment.ChildComments = childComments
					}
					commentsChan <- comment
				}()
			} else {
				commentsChan <- comments[i]
			}
		}
		go func() {
			wg.Wait()
			close(commentsChan)
		}()

		processed := make([]InstagramComment, 0, len(comments))
		pageDupes := 0
		for c := range commentsChan {
			if seenCommentIDs[c.ID] {
				pageDupes++
				continue
			}
			seenCommentIDs[c.ID] = true
			processed = append(processed, c)
		}

		duplicateCount += pageDupes
		allComments = append(allComments, processed...)
		endCursor = cursor
		hasNextPage = hasMore
		fmt.Printf("✅ Page %d: %d comments (total: %d, dupes: %d)\n", pageCount, len(processed), len(allComments), pageDupes)
		SmartDelay(0, 0, false)
	}

	fmt.Printf("📊 Total main comments: %d (dupes skipped: %d)\n", len(allComments), duplicateCount)
	return allComments, nil
}

func scrapeReplies(commentID string, mediaID string, config *InstagramConfig, depth int, seenCommentIDs map[string]bool) ([]InstagramComment, error) {
	allReplies := []InstagramComment{}
	endCursor := ""
	hasNextPage := true
	pageCount := 0
	duplicateCount := 0
	indent := strings.Repeat("   ", depth)

	for hasNextPage {
		pageCount++
		if pageCount == 1 {
			fmt.Printf("%s🔍 Replies for %s (depth %d)...\n", indent, commentID, depth)
		} else {
			SmartDelay(depth, 0, false)
		}

		replies, cursor, hasMore, err := fetchRepliesPage(commentID, mediaID, endCursor, config)
		if err != nil {
			fmt.Printf("%s⚠️ Replies page %d error: %v\n", indent, pageCount, err)
			if len(replies) == 0 {
				return allReplies, err
			}
		}

		var wg sync.WaitGroup
		repliesChan := make(chan InstagramComment, len(replies))
		semaphore := make(chan struct{}, 10)

		for i := range replies {
			if replies[i].ChildCommentCnt > 0 {
				wg.Add(1)
				reply := replies[i]
				go func() {
					defer wg.Done()
					semaphore <- struct{}{}
					defer func() { <-semaphore }()
					ThinkingDelay()
					SmartDelay(depth+1, 0, false)
					nested, err := scrapeReplies(reply.ID, mediaID, config, depth+1, seenCommentIDs)
					if err != nil {
						fmt.Printf("%s⚠️ Nested replies error for %s: %v\n", indent, reply.ID, err)
					} else {
						reply.ChildComments = nested
					}
					repliesChan <- reply
				}()
			} else {
				repliesChan <- replies[i]
			}
		}
		go func() {
			wg.Wait()
			close(repliesChan)
		}()

		processed := make([]InstagramComment, 0, len(replies))
		pageDupes := 0
		for r := range repliesChan {
			if seenCommentIDs[r.ID] {
				pageDupes++
				continue
			}
			seenCommentIDs[r.ID] = true
			processed = append(processed, r)
		}

		duplicateCount += pageDupes
		allReplies = append(allReplies, processed...)
		endCursor = cursor
		hasNextPage = hasMore
		SmartDelay(depth, 0, false)
	}

	if len(allReplies) > 0 {
		fmt.Printf("%s✅ Depth %d: %d replies (dupes: %d)\n", indent, depth, len(allReplies), duplicateCount)
	}
	return allReplies, nil
}

// fetchRepliesPage fetches a single page of replies for a comment.
func fetchRepliesPage(commentID string, mediaID string, endCursor string, config *InstagramConfig) ([]InstagramComment, string, bool, error) {
	var resp *http.Response
	var body []byte

	for retry := range maxRetries {
		client := &http.Client{Timeout: 30 * time.Second}

		variables := map[string]interface{}{
			"after":             nil,
			"before":            nil,
			"media_id":          mediaID,
			"parent_comment_id": commentID,
			"is_chronological":  nil,
			"first":             100,
			"last":              nil,
			"__relay_internal__pv__PolarisIsLoggedInrelayprovider": true,
		}
		if endCursor != "" {
			variables["after"] = endCursor
		}
		variablesJSON, err := json.Marshal(variables)
		if err != nil {
			return nil, "", false, err
		}

		formData := buildCommonFormData(config)
		formData.Set("__req", config.RepliesRequestID)
		formData.Set("__s", config.RepliesSession)
		formData.Set("__csr", config.RepliesCSR)
		formData.Set("__hsdp", config.RepliesHSDP)
		formData.Set("__hblp", config.RepliesHBLP)
		formData.Set("__sjsp", config.RepliesSJSP)
		formData.Set("fb_api_req_friendly_name", config.RepliesFBAPIReqFriendlyName)
		formData.Set("variables", string(variablesJSON))
		formData.Set("doc_id", config.RepliesDocID)

		req, err := http.NewRequest("POST", "https://www.instagram.com/api/graphql", strings.NewReader(formData.Encode()))
		if err != nil {
			return nil, "", false, err
		}
		applyRequestHeaders(req, config)
		req.Header.Set("x-fb-friendly-name", config.RepliesFBFriendlyName)
		req.Header.Set("x-root-field-name", "xdt_api__v1__media__media_id__comments__parent_comment_id__child_comments__connection")

		resp, err = client.Do(req)
		if err != nil {
			if retry < maxRetries-1 {
				fmt.Printf("   🔄 Replies request failed: %v. Retrying...\n", err)
				NetworkDelay()
				continue
			}
			return nil, "", false, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			if (resp.StatusCode == 429 || resp.StatusCode >= 500) && retry < maxRetries-1 {
				fmt.Printf("   ⚠️ Replies API status %d. Retrying...\n", resp.StatusCode)
				NetworkDelay()
				continue
			}
			b, _ := io.ReadAll(resp.Body)
			return nil, "", false, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(b))
		}
		break
	}

	defer resp.Body.Close()
	var err error
	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", false, err
	}

	bodyStr := string(body)
	if isRateLimited(resp.StatusCode, bodyStr) {
		handleRateLimit("replies fetch", 0)
		return nil, "", false, fmt.Errorf("rate limited: status %d", resp.StatusCode)
	}
	if isHTMLResponse(bodyStr) {
		saveHTMLDebugFile(bodyStr, "instagram_replies_html_response")
		return nil, "", false, fmt.Errorf("instagram returned HTML (session expired or blocked)")
	}

	fmt.Printf("🔍 Replies API: status=%d len=%d\n", resp.StatusCode, len(bodyStr))
	updateInstagramConfigFromResponse(config, resp.Header, bodyStr, true)
	SmartDelay(0, 0, false)

	var response RepliesResponse
	if err = json.Unmarshal(body, &response); err != nil {
		return nil, "", false, err
	}
	replies := make([]InstagramComment, 0, len(response.Data.Replies.Edges))
	for _, edge := range response.Data.Replies.Edges {
		replies = append(replies, edge.Node)
	}
	return replies,
		response.Data.Replies.PageInfo.EndCursor,
		response.Data.Replies.PageInfo.HasNextPage,
		nil
}

// fetchCommentsPage fetches a single page of top-level comments.
func fetchCommentsPage(mediaID string, endCursor string, config *InstagramConfig) ([]InstagramComment, string, bool, error) {
	var resp *http.Response
	var body []byte

	for retry := range maxRetries {
		client := &http.Client{Timeout: 30 * time.Second}

		variables := map[string]interface{}{
			"media_id": mediaID,
			"__relay_internal__pv__PolarisIsLoggedInrelayprovider": true,
			"fetch_comment_count":           100,
			"fetch_comment_count_withchild": 100,
			"parent_comment_count":          100,
			"child_comment_count":           50,
		}
		if endCursor != "" {
			variables["after"] = endCursor
		}
		variablesJSON, err := json.Marshal(variables)
		if err != nil {
			return nil, "", false, err
		}

		formData := buildCommonFormData(config)
		formData.Set("__req", config.RequestID)
		formData.Set("__s", config.Session)
		formData.Set("__csr", config.CSR)
		formData.Set("__hsdp", config.HSDP)
		formData.Set("__hblp", config.HBLP)
		formData.Set("__sjsp", config.SJSP)
		formData.Set("fb_api_req_friendly_name", "PolarisPostCommentsContainerQuery")
		formData.Set("variables", string(variablesJSON))
		formData.Set("doc_id", config.DocID)

		req, err := http.NewRequest("POST", "https://www.instagram.com/api/graphql", strings.NewReader(formData.Encode()))
		if err != nil {
			return nil, "", false, err
		}
		applyRequestHeaders(req, config)
		req.Header.Set("x-fb-friendly-name", "PolarisPostCommentsContainerQuery")
		req.Header.Set("x-root-field-name", "xdt_api__v1__media__media_id__comments__connection")

		resp, err = client.Do(req)
		if err != nil {
			if retry < maxRetries-1 {
				fmt.Printf("🔄 Comments request failed: %v. Retrying...\n", err)
				NetworkDelay()
				continue
			}
			return nil, "", false, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			if (resp.StatusCode == 429 || resp.StatusCode >= 500) && retry < maxRetries-1 {
				fmt.Printf("⚠️ Comments API status %d. Retrying...\n", resp.StatusCode)
				NetworkDelay()
				continue
			}
			b, _ := io.ReadAll(resp.Body)
			return nil, "", false, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(b))
		}
		break
	}

	defer resp.Body.Close()
	var err error
	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", false, err
	}

	bodyStr := string(body)
	if isRateLimited(resp.StatusCode, bodyStr) {
		handleRateLimit("comments fetch", 0)
		return nil, "", false, fmt.Errorf("rate limited: status %d", resp.StatusCode)
	}
	if isHTMLResponse(bodyStr) {
		saveHTMLDebugFile(bodyStr, "instagram_html_response")
		return nil, "", false, fmt.Errorf("instagram returned HTML (session expired or blocked)")
	}

	preview := bodyStr
	if len(bodyStr) > 500 {
		preview = bodyStr[:500] + "..."
	}
	fmt.Printf("🔍 Comments API: status=%d len=%d\n📝 Preview: %s\n", resp.StatusCode, len(bodyStr), preview)

	updateInstagramConfigFromResponse(config, resp.Header, bodyStr, false)
	SmartDelay(0, 0, false)

	var response Response
	if err = json.Unmarshal(body, &response); err != nil {
		return nil, "", false, fmt.Errorf("failed to parse JSON: %w", err)
	}
	comments := make([]InstagramComment, 0, len(response.Data.Comments.Edges))
	for _, edge := range response.Data.Comments.Edges {
		comments = append(comments, edge.Node)
	}
	return comments,
		response.Data.Comments.PageInfo.EndCursor,
		response.Data.Comments.PageInfo.HasNextPage,
		nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func isHTMLResponse(body string) bool {
	t := strings.TrimSpace(body)
	return strings.HasPrefix(t, "<!DOCTYPE html") || strings.HasPrefix(t, "<html")
}

func saveHTMLDebugFile(body, prefix string) {
	ts := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("%s_%s.html", prefix, ts)
	preview := body
	if len(preview) > 2000 {
		preview = preview[:2000] + "... [TRUNCATED]"
	}
	fmt.Printf("🚨 HTML response detected (session expired or blocked)\n%s\n", preview)
	if err := os.WriteFile(filename, []byte(body), 0644); err != nil {
		fmt.Printf("⚠️ Could not save HTML debug file: %v\n", err)
	} else {
		fmt.Printf("💾 Saved: %s\n", filename)
	}
}

// ── Comment counting / flattening ────────────────────────────────────────────

func countAllComments(comments []InstagramComment) int {
	count := len(comments)
	for _, c := range comments {
		count += countAllComments(c.ChildComments)
	}
	return count
}

func countAllReplies(comments []InstagramComment) int {
	count := 0
	for _, c := range comments {
		count += len(c.ChildComments)
		count += countAllReplies(c.ChildComments)
	}
	return count
}

func CountInstagramCommentsAndReplies(comments []InstagramComment) (int, int, int) {
	main := len(comments)
	replies := countAllReplies(comments)
	total := countAllComments(comments)
	return main, replies, total
}

func flattenAllComments(comments []InstagramComment) []InstagramComment {
	var flat []InstagramComment
	for _, c := range comments {
		flat = append(flat, c)
		if len(c.ChildComments) > 0 {
			flat = append(flat, flattenAllComments(c.ChildComments)...)
		}
	}
	return flat
}

func convertFlattenedToHierarchical(flattened []InstagramComment) []InstagramComment {
	commentMap := make(map[string]*InstagramComment)
	var roots []InstagramComment
	for i := range flattened {
		commentMap[flattened[i].ID] = &flattened[i]
	}
	for i := range flattened {
		c := &flattened[i]
		if c.ParentCommentID != "" {
			if parent, ok := commentMap[c.ParentCommentID]; ok {
				parent.ChildComments = append(parent.ChildComments, *c)
			}
		} else {
			roots = append(roots, *c)
		}
	}
	return roots
}

// ── Excel export ──────────────────────────────────────────────────────────────

func exportInstagramCommentsToExcel(comments []InstagramComment, sourceURL string) (string, error) {
	return exportInstagramCommentsToExcelInternal(comments, sourceURL, true)
}

func exportInstagramCommentsToExcelInternal(comments []InstagramComment, sourceURL string, createSample bool) (string, error) {
	return exportInstagramCommentsToExcelWithFilename(comments, sourceURL, createSample, "")
}

func exportInstagramCommentsToExcelWithFilename(comments []InstagramComment, sourceURL string, createSample bool, customFilename string) (string, error) {
	ProcessingDelay()

	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			fmt.Println("Error closing Excel file:", err)
		}
	}()

	sheetName := "Comments"
	index, err := f.NewSheet(sheetName)
	if err != nil {
		return "", fmt.Errorf("creating sheet: %w", err)
	}
	f.SetActiveSheet(index)
	f.DeleteSheet("Sheet1")

	headers := []string{
		"Comment ID", "Author Name", "Author ID", "Comment Text", "Created Time",
		"Likes Count", "Reply Count", "Depth", "Is Reply", "Parent Comment ID", "Parent Author", "URL",
	}
	for col, width := range map[string]float64{
		"A": 20, "B": 25, "C": 20, "D": 60, "E": 20,
		"F": 12, "G": 12, "H": 10, "I": 10, "J": 20, "K": 25, "L": 40,
	} {
		f.SetColWidth(sheetName, col, col, width)
	}

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true, Size: 12},
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"#E0E0E0"}, Pattern: 1},
		Border: []excelize.Border{{Type: "bottom", Color: "#000000", Style: 1}},
	})
	for i, h := range headers {
		cell := fmt.Sprintf("%s1", string(rune('A'+i)))
		f.SetCellValue(sheetName, cell, h)
		if headerStyle != 0 {
			f.SetCellStyle(sheetName, cell, cell, headerStyle)
		}
	}

	row := 2
	var writeComment func(c InstagramComment, depth int, parentID, parentAuthor string) int
	writeComment = func(c InstagramComment, depth int, parentID, parentAuthor string) int {
		var commentURL string
		if sourceURL != "" {
			commentURL = fmt.Sprintf("%s?commentId=%s", strings.Split(sourceURL, "?")[0], c.ID)
		}
		rowData := []interface{}{
			c.ID, c.User.Username, c.User.ID, c.Text,
			time.Unix(c.CreatedAt, 0).Format("2006-01-02 15:04:05"),
			c.LikeCount, c.ChildCommentCnt, depth, depth > 0,
			parentID, parentAuthor, commentURL,
		}
		for i, v := range rowData {
			f.SetCellValue(sheetName, fmt.Sprintf("%s%d", string(rune('A'+i)), row), v)
		}
		if depth > 0 {
			shade := 8 - depth
			if shade < 0 {
				shade = 0
			}
			if s, _ := f.NewStyle(&excelize.Style{
				Fill: excelize.Fill{Type: "pattern", Color: []string{fmt.Sprintf("#F8F8F%d", shade)}, Pattern: 1},
			}); s != 0 {
				f.SetCellStyle(sheetName, fmt.Sprintf("A%d", row), fmt.Sprintf("L%d", row), s)
			}
		}
		row++
		for _, child := range c.ChildComments {
			row = writeComment(child, depth+1, c.ID, c.User.Username)
		}
		return row
	}
	for i := range comments {
		row = writeComment(comments[i], 0, "", "")
	}

	if _, err = f.NewSheet("Metadata"); err == nil {
		f.SetCellValue("Metadata", "A1", "Source URL")
		f.SetCellValue("Metadata", "B1", sourceURL)
		f.SetCellValue("Metadata", "A2", "Extraction Date")
		f.SetCellValue("Metadata", "B2", time.Now().Format("2006-01-02 15:04:05"))
		f.SetCellValue("Metadata", "A3", "Total Items")
		f.SetCellValue("Metadata", "B3", countAllComments(comments))
		f.SetCellValue("Metadata", "A4", "Main Comments")
		f.SetCellValue("Metadata", "B4", len(comments))
		f.SetCellValue("Metadata", "A5", "Total Replies")
		f.SetCellValue("Metadata", "B5", countAllReplies(comments))
	}

	exportDir := "exports"
	if _, err := os.Stat(exportDir); os.IsNotExist(err) {
		if err := os.Mkdir(exportDir, 0755); err != nil {
			return "", fmt.Errorf("creating exports dir: %w", err)
		}
	}

	totalItems := countAllComments(comments)
	totalReplies := countAllReplies(comments)

	var filename string
	if customFilename != "" {
		filename = filepath.Join(exportDir, customFilename)
	} else {
		filename = filepath.Join(exportDir, fmt.Sprintf("instagram_comments_%s_%d.xlsx",
			time.Now().Format("20060102_150405"), totalItems))
	}

	if err := f.SaveAs(filename); err != nil {
		return "", fmt.Errorf("saving Excel: %w", err)
	}
	fmt.Printf("✅ Exported %d total (%d comments + %d replies): %s\n", totalItems, len(comments), totalReplies, filename)

	if createSample && totalItems > 100 {
		sampleFilename := strings.TrimSuffix(filename, ".xlsx") + "_sample.xlsx"
		flat := flattenAllComments(comments)
		if len(flat) > 100 {
			if _, err := exportInstagramCommentsToExcelWithFilename(
				convertFlattenedToHierarchical(flat[:100]), sourceURL, false, filepath.Base(sampleFilename),
			); err != nil {
				fmt.Printf("⚠️ Sample export failed: %v\n", err)
			} else {
				fmt.Printf("✅ Sample: %s\n", sampleFilename)
			}
		}
	} else if createSample {
		fmt.Printf("ℹ️ %d items <= 100, skipping sample\n", totalItems)
	}

	return filename, nil
}

// isRateLimited checks if the response indicates rate limiting
func isRateLimited(statusCode int, responseBody string) bool {
	// Check for 429 status code
	if statusCode == 429 {
		fmt.Printf("🔍 DEBUG: Rate limit detected - Status Code 429\n")
		return true
	}

	// Check for Facebook-specific rate limit indicators in response body
	rateLimitIndicators := []string{
		"rate limit",
		"too many requests",
		"temporarily blocked",
		"request limit exceeded",
		"please slow down",
		"try again later",
		"temporarily unavailable",
	}

	responseBodyLower := strings.ToLower(responseBody)
	for _, indicator := range rateLimitIndicators {
		if strings.Contains(responseBodyLower, indicator) {
			fmt.Printf("🔍 DEBUG: Rate limit detected - Found indicator '%s' in response body\n", indicator)
			fmt.Printf("🔍 DEBUG: Response body snippet (first 200 chars): %s\n",
				truncateString(responseBody, 200))
			return true
		}
	}

	// Debug log when no rate limit is detected but we're getting 200 OK
	if statusCode == 200 {
		fmt.Printf("🔍 DEBUG: No rate limit indicators found in 200 OK response\n")
		fmt.Printf("🔍 DEBUG: Response body snippet (first 200 chars): %s\n",
			truncateString(responseBody, 200))
	}

	return false
}

// handleRateLimit applies appropriate delay and logging for rate limiting
func handleRateLimit(operation string, retryCount int) {
	fmt.Printf("⚠️ Rate limit detected for %s (retry %d). Applying extended delay...\n", operation, retryCount)
	RateLimitDelay()
}

// truncateString truncates a string to the specified length
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
