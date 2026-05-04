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
// This is the character set used for the encoding
const instagramAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// Helper function for exponential backoff retry - REMOVED
// Now using HumanDelay() and NetworkDelay() from human.go for more natural timing

// ExtractShortcodeFromURL extracts the Instagram shortcode from a URL
func ExtractShortcodeFromURL(urlStr string) (string, error) {
	// Regular expression to match Instagram shortcodes in URLs
	// Matches patterns like:
	// - https://www.instagram.com/p/SHORTCODE/
	// - https://www.instagram.com/reel/SHORTCODE/
	// - https://www.instagram.com/reels/SHORTCODE/
	// - https://instagram.com/p/SHORTCODE/
	// - http://instagram.com/p/SHORTCODE/
	// and so on...
	re := regexp.MustCompile(`instagram\.com/(?:p|reel|reels)/([A-Za-z0-9_-]+)`)
	matches := re.FindStringSubmatch(urlStr)

	if len(matches) < 2 {
		return "", fmt.Errorf("no Instagram shortcode found in URL: %s", urlStr)
	}

	return matches[1], nil
}

// ShortcodeToMediaID converts an Instagram shortcode to a media ID
func ShortcodeToMediaID(shortcode string) string {
	// Create a new big integer to store the result
	n := big.NewInt(0)

	// For each character in the shortcode
	for _, c := range shortcode {
		// Find the index of the character in the Instagram alphabet
		idx := strings.IndexRune(instagramAlphabet, c)
		if idx == -1 {
			continue // Skip characters not in the alphabet
		}

		// Multiply the current value by 64 (the base) and add the new digit
		n.Mul(n, big.NewInt(64))
		n.Add(n, big.NewInt(int64(idx)))
	}

	// Return the string representation of the number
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

// Comment represents a single Instagram comment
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
	ChildComments []InstagramComment `json:"child_comments,omitempty"` // This field is for our use, not from API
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

// InstagramConfig holds configuration and tokens for Instagram API requests
type InstagramConfig struct {
	// Core authentication tokens
	CSRFToken string
	SessionID string
	UserID    string
	Cookies   string

	// Dynamic request parameters (all 15 Instagram credentials)
	RequestID     string
	Hash          string
	Timestamp     string
	Revision      string
	Session       string
	HashSessionID string
	Dynamic       string
	CSR           string
	HSDP          string
	HBLP          string
	SJSP          string // Added missing SJSP parameter
	FbDtsg        string
	Jazoest       string
	Lsd           string
	SpinR         string

	// Replies-specific credentials (different from main comments)
	RepliesRequestID string
	RepliesSession   string
	RepliesCSR       string
	RepliesHSDP      string
	RepliesHBLP      string
	RepliesSJSP      string

	// Enhanced anti-detection tracking
	LastTokenUpdate time.Time
	RequestCount    int
	TokenRotations  int
	FailureCount    int

	// Advanced request fingerprinting
	UserAgent        string
	AcceptLanguage   string
	ViewportWidth    string
	ViewportHeight   string
	DevicePixelRatio string
}

// Default Instagram configuration with initial tokens and enhanced anti-detection
func getDefaultInstagramConfig() *InstagramConfig {
	return &InstagramConfig{
		// ✅ FRESH TOKENS UPDATED FROM BROWSER (2025-01-27):
		CSRFToken: "rN3qUEbySwzGNfyKTECT5cpfGUQagbkC",                                                                                                                                                                                                                                                                                                                                                                                                                                       // Same CSRF token
		SessionID: "73278251445%3AgMAZpEmgD7qWsG%3A6%3AAYdtY8mIgbVUdaJoplE7JxVc_XKnkWQW-95fsTRUFQ",                                                                                                                                                                                                                                                                                                                                                                                          // Same session ID
		UserID:    "73278251445",                                                                                                                                                                                                                                                                                                                                                                                                                                                            // Same user ID
		RequestID: "1c",                                                                                                                                                                                                                                                                                                                                                                                                                                                                     // Updated from curl
		Hash:      "20347.HYP%3Ainstagram_web_pkg.2.1...0",                                                                                                                                                                                                                                                                                                                                                                                                                                  // Updated from curl
		Timestamp: "1757999468",                                                                                                                                                                                                                                                                                                                                                                                                                                                             // Updated from curl
		Cookies:   "ig_did=6758E5A8-5EB0-46A0-9602-109BD4B9E2F8; ig_nrcb=1; mid=Z9XW8wAEAAEuHqeSe79iPA8NkctJ; datr=89bVZ5RwuWr93ngr0na9btsC; fbm_124024574287414=base_domain=.instagram.com; csrftoken=rN3qUEbySwzGNfyKTECT5cpfGUQagbkC; ds_user_id=73278251445; sessionid=73278251445%3AgMAZpEmgD7qWsG%3A6%3AAYdtY8mIgbVUdaJoplE7JxVc_XKnkWQW-95fsTRUFQ; wd=1366x681; rur=\"RVA\\05473278251445\\0541789535490:01fe756b624b3816b1aceb41f546ddf642d08ecc5d49d11c6d196ba807d72a17c7d76a38\"", // Updated cookies

		// All 15 dynamic Instagram credentials (from fresh curl command)
		Revision:      "1027161385",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          // Updated from curl
		Session:       "hvxmvb:x3ylj3:olfckx",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                // Updated from curl
		HashSessionID: "7550550222190892477",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 // Updated from curl
		Dynamic:       "7xeUjG1mxu1syaxG4Vp41twWwIxu13wvoKewSAwHwNw9G2Saxa0DU6u3y4o0B-q1ew6ywMwto2awgo9oO0n24oaEnxO1ywOwv89k2C1Fwc60AEC1TwQzXw8W58jwGzEaE2iwNwh8lwuEjUlwhEe88o5i7U1oEbUGdG1QwTU9UaQ0z8c86-3u2WE5B08-269wr86C1mgcEed6hEhK3ibK5V89FbxG1oxe6UaUaE4e1tyVrx60gm5osAxCaCwHwgV84qdxq",                                                                                                                                                                                                                                                               // Updated from curl
		CSR:           "gJs744lOONsnaYIIG9k9jdjT2fOdFZijaKRDLBXiQnKiF4UOSggHJEFchh8WjtHGC-gyjWVrp4lteQFbHjHUGH9zkiq8GFHG8gK8tyJkUWi4oGZmbzGhpAQud8c-AvJaVGG9KmEZKlioCEPQRFaRg-aF4AmEPze4qAxkXm8AxaWAgB5yGAVAdzpahokXgGucLh8ihbGiqbx612w05ufwvV47S6EKssl2Vm2Ogw2dy8cE4908TwDg6Cu8l8Kz02c41BDhlwsUnwe5ft6w9GkAM5W05a815CEjgmFu0BCH8ElwaS5U12awupRg1Fsw1a8nwCG2K4E5C29aglz81ey1991m1oyWO0oWh4bwDwWPwuomyo8QkjwlU590oU1fE2HEU2UwApeem0YQ4HgdFi5y80ZO1qw820ni1uw9616w31Q4XxHyRwTg7B0Hg1G805baBz4GF04YG6o4K0dRwb1BGUnxF0gU7u19w2Ho22g3iw3AO1u68Bk0t7G0dXwaqLJi17g", // Updated from curl
		HSDP:          "gvMginNZiT95I9OqXbO8hkfQ45eEFnRjB8hgi332riPkDiE9NBnek2KBMx68X34lKkaucip3EZ398M-7V6ypD3aa-sQMN2GwxAwgm982W2ifoCF41hUS0Ijyki361nw_yEhBx2fwpEuAx20W83sg18oS0tSewcu0Wo3jwkpU9pU6W12w9mUbE2kw9C0Xoiwdbwww9ha444Uiwr820wxxO58gwzg9ERzo5K0hi3a2a",                                                                                                                                                                                                                                                                                           // Updated from curl
		HBLP:          "0Ry8a898d8tx27VEF2F9EiDCxvz8lK5o7G1cG2iiUnCAx2aHx226u11BpAmUO8CHAwMGqexa5bADgKcDAxal38-7rxdDJ-2K9_xyUmzVUeUcuazE88y4oF2UpgOimAWCB-iuunx62qq8Cz8bogz820ze78bE2hgOdwKg-1jxy0xEoAy-9K0Du4E4m11xq1ZzE37U4m1EwM-U724U4W789ESu2mp0KzrAxKcwNx2uu1hgswBwyxS1SyUpwsU899U4m7UeEuxa5oiwBwnoiyVK69U-686Ja44ubyVE6yUaE5h0xxO5eeyHK44dyoW9JDAgb9E9UW3eK262a6Fox162-6EV28pwyw",                                                                                                                                                                      // Updated from curl
		SJSP:          "gvMginNcJiSD5I9OqXbO8hkfQ45eEFnRjB8hgi333kIR6iE9NBnco2KBMx68X34lKkaoWSgWfgOicfx-99Ci3aaUAQMowAAwgm0cAxW",                                                                                                                                                                                                                                                                                                                                                                                                                             // Added from curl
		FbDtsg:        "NAfvstXObWcOvx5iTB-AvlaJWxTQYCJ6b0ztrJCgQB0RqINgpePhmNw:17865379441060568:1742067617",                                                                                                                                                                                                                                                                                                                                                                                                                                                // Updated from curl
		Jazoest:       "26455",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               // Updated from curl
		Lsd:           "LctHMGiwm7bj--YxTVU8j2",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              // Updated from curl
		SpinR:         "1027161385",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          // Updated from curl

		// Replies-specific credentials (from fresh replies curl command)
		RepliesRequestID: "1k",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  // Updated from replies curl
		RepliesSession:   "ns8png:x3ylj3:olfckx",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                // Updated from replies curl
		RepliesCSR:       "gJs744lOONsnaYIIG9k9jdjT2fOdFZijaKRDLBXiQnKiF4UOSggHJEFchh8WjtHGC-gyjWVrp4lteQFbHjHUGH9zkiq8GFHG8gK8tyJkUWi4oGZmbzGhpAQud8c-AvJaVGG9KmEZKlioCEPQRFaRg-aF4AmEPze4qAxkXm8AxaWAgB5yGAVAdzpahokXgGucLh8ihbGiqbx612w05ufwvV47S6EKssl2Vm2Ogw2dy8cE4908TwDg6Cu8l8Kz02c41BDhlwsUnwe5ft6w9GkAM5W05a815CEjgmFu0BCH8ElwaS5U12awupRg1Fsw1a8nwCG2K4E5C29aglz81ey1991m1oyWO0oWh4bwDwWPwuomyo8QkjwlU590oU1fE2HEU2UwApeem0YQ4HgdFi5y80ZO1qw820ni1uw9616w31Q4XxHyRwTg7B0Hg1G805baBz4GF04YG6o4K0dRwb1BGUnxF0gU7u19w2Ho22g3iw3AO1u68Bk0t7G0dXwaqLJi17g", // Updated from replies curl
		RepliesHSDP:      "gvMginNZiT95I9OqXbO8hkfQ45eEFnRjB8hgi332riPkDiE9NBnek2KBMx68X34lKkaucip3EZ398M-7V6ypD3aa-sQMN2GwxAwgm982x4wAzS9Gh1J0QUS0Ijyki361nw_yEhBx2fwpEuAx20W83sg18oS0tSewcu0Wo3jwkpU9pU6W12w9mUbE2kw9C0Xoiwdbwww9ha444Uiwr820wxxO58gwzg9ERzo5K0hi3a2a",                                                                                                                                                                                                                                                                                        // Updated from replies curl
		RepliesHBLP:      "0Ry8a898d8tx27VEF2F9EiDCxvz8lK5o7G1cG2iiUnCAx2aHx226u11BpAmUO8CHAwMGqexa5bADgKcDAxal38-7rxdDJ-2K9_xyUmzVUeUcuazE88y4oF2UpgOimAWCB-iuunx62qq8Cz8bogz820ze78bE2hgOdwKg-1jxy0xEoAy-9K0Du4E4m11xq1ZzE37U4m1EwM-U724U4W789ESu2mp0KzrAxKcwNx2uu1hgswBwyxS1SyUpwsU899U4m7UeEuxa5oiwBwnoiyVK69U-686Ja44ubyVE6yUaE5h0xxO5eeyHK44dyoW9JDAgb9E9UW3eK262a6Fox162-6EV28pwyw",                                                                                                                                                                      // Updated from replies curl
		RepliesSJSP:      "gvMginNcJiSD5I9OqXbO8hkfQ45eEFnRjB8hgi333kIR6iE9NBnco2KBMx68X34lKkaoWSgWfgOicfx-99Ci3aaUAQMoG26i11odk2C10g0E67E",                                                                                                                                                                                                                                                                                                                                                                                                                     // Updated from replies curl

		// Enhanced anti-detection tracking
		LastTokenUpdate: time.Now(),
		RequestCount:    0,
		TokenRotations:  0,
		FailureCount:    0,

		// Advanced browser fingerprinting for maximum stealth
		UserAgent:        "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36",
		AcceptLanguage:   "en-US,en;q=0.9",
		ViewportWidth:    "1920",
		ViewportHeight:   "1080",
		DevicePixelRatio: "1",
	}
}

// Update config with fresh tokens from API response headers and body with advanced anti-detection tracking
func updateInstagramConfigFromResponse(config *InstagramConfig, headers http.Header, responseBody string, isRepliesAPI bool) {
	// Increment request counter and update last token update time
	config.RequestCount++
	wasTokenUpdated := false

	// Check if response is HTML (session expired/blocked)
	isHTML := strings.HasPrefix(strings.TrimSpace(responseBody), "<!DOCTYPE html") ||
		strings.HasPrefix(strings.TrimSpace(responseBody), "<html")

	if isHTML {
		config.FailureCount++
		fmt.Printf("⚠️ Token rotation skipped: Instagram returned HTML instead of JSON (session likely expired)\n")
		return // Cannot extract tokens from HTML response
	}

	// Try to extract fresh tokens from JSON response
	var response map[string]interface{}
	if err := json.Unmarshal([]byte(responseBody), &response); err != nil {
		config.FailureCount++
		fmt.Printf("⚠️ Token rotation failed: JSON parsing error: %v\n", err)
		return // If parsing fails, keep existing config
	}

	// Extract server metadata for timing updates
	if extensions, exists := response["extensions"].(map[string]interface{}); exists {
		if serverMeta, exists := extensions["server_metadata"].(map[string]interface{}); exists {
			if flushTime, exists := serverMeta["time_at_flush_ms"]; exists {
				// Update timestamp based on server response
				config.Timestamp = fmt.Sprintf("%.0f", flushTime.(float64)/1000)
				wasTokenUpdated = true
			}
		}
	}

	// Extract fresh tokens from response headers (like Facebook/TikTok)
	if headers != nil {
		// Check for fresh CSRF token in Set-Cookie headers
		if cookies := headers.Get("Set-Cookie"); cookies != "" {
			if csrfMatch := regexp.MustCompile(`csrftoken=([^;]+)`).FindStringSubmatch(cookies); len(csrfMatch) > 1 {
				newCSRF := csrfMatch[1]
				if newCSRF != config.CSRFToken {
					config.CSRFToken = newCSRF
					fmt.Printf("🔄 Updated CSRF token from response headers: %s\n", newCSRF[:10]+"...")
					wasTokenUpdated = true
				}
			}

			// Check for fresh session ID
			if sessionMatch := regexp.MustCompile(`sessionid=([^;]+)`).FindStringSubmatch(cookies); len(sessionMatch) > 1 {
				newSession := sessionMatch[1]
				if newSession != config.SessionID {
					config.SessionID = newSession
					fmt.Printf("🔄 Updated session ID from response headers\n")
					wasTokenUpdated = true
				}
			}
		}

		// Check for Instagram-specific headers (X-IG-*, X-FB-*, etc.)
		if xIGCSRF := headers.Get("X-CSRFToken"); xIGCSRF != "" && xIGCSRF != config.CSRFToken {
			config.CSRFToken = xIGCSRF
			fmt.Printf("🔄 Updated CSRF from X-CSRFToken header: %s\n", xIGCSRF[:10]+"...")
			wasTokenUpdated = true
		}

		// Check for dynamic Instagram headers that might contain fresh tokens
		if xFbLsd := headers.Get("X-FB-LSD"); xFbLsd != "" && xFbLsd != config.Lsd {
			config.Lsd = xFbLsd
			fmt.Printf("🔄 Updated LSD from X-FB-LSD header\n")
			wasTokenUpdated = true
		}
	}

	// Look for embedded tokens in JSON response body
	if responseStr := string(responseBody); len(responseStr) > 0 {
		// Instagram sometimes embeds fresh tokens in GraphQL responses
		// Look for any patterns that might contain fresh session data
		if strings.Contains(responseStr, "\"csrf") || strings.Contains(responseStr, "\"token") {
			// Note: Instagram rarely exposes tokens directly in GraphQL JSON responses
			// but we check anyway for future-proofing
		}

		// Try to extract dynamic parameters from response body
		// These are sometimes embedded in the response metadata
		if strings.Contains(responseStr, "\"__rev\"") {
			if revMatch := regexp.MustCompile(`"__rev"\s*:\s*"([^"]+)"`).FindStringSubmatch(responseStr); len(revMatch) > 1 {
				newRev := revMatch[1]
				if newRev != config.Revision {
					config.Revision = newRev
					config.SpinR = newRev // __spin_r usually matches __rev
					fmt.Printf("🔄 Updated revision from response body: %s\n", newRev)
					wasTokenUpdated = true
				}
			}
		}

		// Look for fresh session parameters
		if strings.Contains(responseStr, "\"__s\"") {
			if sessionMatch := regexp.MustCompile(`"__s"\s*:\s*"([^"]+)"`).FindStringSubmatch(responseStr); len(sessionMatch) > 1 {
				newSession := sessionMatch[1]

				// Update the appropriate session based on API type
				if isRepliesAPI {
					if newSession != config.RepliesSession {
						config.RepliesSession = newSession
						fmt.Printf("🔄 Updated replies session from response body: %s\n", newSession)
						wasTokenUpdated = true
					}
				} else {
					if newSession != config.Session {
						config.Session = newSession
						fmt.Printf("🔄 Updated main session from response body: %s\n", newSession)
						wasTokenUpdated = true
					}
				}
			}
		}

		// Look for fresh hash session ID
		if strings.Contains(responseStr, "\"__hsi\"") {
			if hsiMatch := regexp.MustCompile(`"__hsi"\s*:\s*"([^"]+)"`).FindStringSubmatch(responseStr); len(hsiMatch) > 1 {
				newHsi := hsiMatch[1]
				if newHsi != config.HashSessionID {
					config.HashSessionID = newHsi
					fmt.Printf("🔄 Updated hash session ID from response body\n")
					wasTokenUpdated = true
				}
			}
		}
	}

	// Update request ID for variation (rotate through common values)
	if isRepliesAPI {
		// Replies use different request ID pattern
		repliesRequestIDs := []string{"1c", "1d", "1e", "1f", "20", "21", "22", "23", "24"}
		for _, id := range repliesRequestIDs {
			if id != config.RepliesRequestID {
				config.RepliesRequestID = id
				wasTokenUpdated = true
				break
			}
		}
	} else {
		// Main comments use different request ID pattern
		requestIDs := []string{"w", "x", "y", "z", "14", "15", "16", "17", "18"}
		for _, id := range requestIDs {
			if id != config.RequestID {
				config.RequestID = id
				wasTokenUpdated = true
				break
			}
		}
	}

	// Update anti-detection tracking metrics
	if wasTokenUpdated {
		config.TokenRotations++
		config.LastTokenUpdate = time.Now()
	}

	// Enhanced logging showing all rotated credentials
	if wasTokenUpdated {
		if isRepliesAPI {
			fmt.Printf("🔄 Instagram Replies Token Rotation Summary:\n")
			fmt.Printf("   📊 Replies RequestID: %s\n", config.RepliesRequestID)
			fmt.Printf("   ⏰ Timestamp: %s\n", config.Timestamp)
			fmt.Printf("   🔑 CSRF: %s\n", config.CSRFToken[:10]+"...")
			fmt.Printf("   🆔 Session: %s\n", config.SessionID[:20]+"...")
			fmt.Printf("   📈 Revision: %s\n", config.Revision)
			fmt.Printf("   🔄 Replies Session: %s\n", config.RepliesSession)
			fmt.Printf("   🆔 Hash Session: %s\n", config.HashSessionID)
			fmt.Printf("   📊 Total Requests: %d, Rotations: %d\n", config.RequestCount, config.TokenRotations)
		} else {
			fmt.Printf("🔄 Instagram Comments Token Rotation Summary:\n")
			fmt.Printf("   📊 RequestID: %s\n", config.RequestID)
			fmt.Printf("   ⏰ Timestamp: %s\n", config.Timestamp)
			fmt.Printf("   🔑 CSRF: %s\n", config.CSRFToken[:10]+"...")
			fmt.Printf("   🆔 Session: %s\n", config.SessionID[:20]+"...")
			fmt.Printf("   📈 Revision: %s\n", config.Revision)
			fmt.Printf("   🔄 Session Param: %s\n", config.Session)
			fmt.Printf("   🆔 Hash Session: %s\n", config.HashSessionID)
			fmt.Printf("   📊 Total Requests: %d, Rotations: %d\n", config.RequestCount, config.TokenRotations)
		}
	} else {
		if isRepliesAPI {
			fmt.Printf("🔄 Instagram replies config updated: RepliesRequestID=%s, Timestamp=%s (Requests: %d, Rotations: %d)\n",
				config.RepliesRequestID, config.Timestamp, config.RequestCount, config.TokenRotations)
		} else {
			fmt.Printf("🔄 Instagram comments config updated: RequestID=%s, Timestamp=%s (Requests: %d, Rotations: %d)\n",
				config.RequestID, config.Timestamp, config.RequestCount, config.TokenRotations)
		}
	}
}

func ExtractInstagramCommentsWithConfig(url string, config *InstagramConfig) (string, []InstagramComment, error) {
	// Start timing
	startTime := time.Now()
	fmt.Printf("🔍 Analyzing Instagram URL: %s\n", url)
	fmt.Printf("⏱️ Extraction started at: %s\n", startTime.Format("15:04:05"))

	var mediaID string

	// Check if input is a URLhttps://www.instagram.com/reel/DS1kUcHDevy/?utm_source=ig_web_copy_link&igsh=NTc4MTIwNjQ2YQ==
	if strings.HasPrefix(url, "http") {
		shortcode, err := ExtractShortcodeFromURL(url)
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("✅ Extracted shortcode from URL: %s\n", shortcode)
		mediaID = ShortcodeToMediaID(shortcode)
		fmt.Printf("🔄 Converted shortcode to media ID: %s\n", mediaID)
	} else {
		// Check if the input looks like a shortcode (contains letters)
		isShortcode := false
		for _, c := range url {
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '-' {
				isShortcode = true
				break
			}
		}

		if isShortcode {
			mediaID = ShortcodeToMediaID(url)
			fmt.Printf("🔄 Converting shortcode %s to media ID: %s\n", url, mediaID)
		} else {
			mediaID = url
			fmt.Printf("📋 Using provided media ID: %s\n", mediaID)
		}
	}

	fmt.Printf("📥 Scraping comments for media ID: %s\n", mediaID)
	fmt.Println("⏳ This may take a while for posts with many comments...")

	// Add initial delay before starting extraction
	fmt.Println("⏸️ Preparing to start extraction...")
	time.Sleep(3 * time.Second)

	comments, err := scrapeComments(mediaID, config)
	if err != nil {
		fmt.Printf("❌ Error: %v\n", err)
		return "", nil, err
	}

	// Print comments
	printComments(comments, 0)

	// Count all comments including replies
	totalComments := countAllComments(comments)
	totalReplies := countAllReplies(comments)

	fmt.Printf("📊 Results Summary:\n")
	fmt.Printf("   📄 Main comments: %d\n", len(comments))
	fmt.Printf("   💬 Total replies: %d\n", totalReplies)
	fmt.Printf("   🔢 Total comments + replies: %d\n", totalComments)

	// Calculate and display actual processing time
	endTime := time.Now()
	actualDuration := endTime.Sub(startTime)
	minutes := int(actualDuration.Minutes())
	seconds := int(actualDuration.Seconds()) % 60

	fmt.Printf("⏱️ Extraction completed at: %s\n", endTime.Format("15:04:05"))
	fmt.Printf("🎯 Total processing time: %d minutes %d seconds (%.1f seconds total)\n",
		minutes, seconds, actualDuration.Seconds())

	// Flatten all comments and replies into a single array for return
	allCommentsFlattened := flattenAllComments(comments)
	fmt.Printf("📋 Flattened array contains %d total items (all comments + replies)\n", len(allCommentsFlattened))

	// Export to Excel
	fmt.Println("📊 Exporting comments to Excel...")
	excelPath, err := exportInstagramCommentsToExcel(comments, url)
	if err != nil {
		fmt.Printf("⚠️ Warning: Failed to export to Excel: %v\n", err)
		return "", allCommentsFlattened, err
	} else {
		fmt.Printf("✅ Exported %d total items (%d comments + %d replies) to Excel file: %s\n",
			totalComments, len(comments), totalReplies, excelPath)
	}

	return excelPath, allCommentsFlattened, nil
}

// printComments prints all comments with proper indentation for replies
func printComments(comments []InstagramComment, level int) {
	indent := strings.Repeat("    ", level)
	for i, comment := range comments {
		emoji := "💬"
		if level == 0 {
			emoji = "🗨️" // Main comments
		}
		fmt.Printf("%s%s %d. [%s] @%s: %s (👍 %d)\n",
			indent,
			emoji,
			i+1,
			time.Unix(comment.CreatedAt, 0).Format("2006-01-02 15:04:05"),
			comment.User.Username,
			comment.Text,
			comment.LikeCount)

		// Print child comments
		if len(comment.ChildComments) > 0 {
			printComments(comment.ChildComments, level+1)
		}
	}
}

// countAllComments recursively counts all comments including replies
func countAllComments(comments []InstagramComment) int {
	count := len(comments)
	for _, comment := range comments {
		count += countAllComments(comment.ChildComments)
	}
	return count
}

// countAllReplies recursively counts only the replies (not main comments)
func countAllReplies(comments []InstagramComment) int {
	count := 0
	for _, comment := range comments {
		count += len(comment.ChildComments)
		count += countAllReplies(comment.ChildComments)
	}
	return count
}

// CountInstagramCommentsAndReplies counts both main comments and replies separately
func CountInstagramCommentsAndReplies(comments []InstagramComment) (int, int, int) {
	mainComments := len(comments)
	totalReplies := countAllReplies(comments)
	totalAll := countAllComments(comments)
	return mainComments, totalReplies, totalAll
}

// flattenAllComments flattens all comments and replies into a single array
func flattenAllComments(comments []InstagramComment) []InstagramComment {
	var flattened []InstagramComment

	for _, comment := range comments {
		// Add the main comment
		flattened = append(flattened, comment)

		// Recursively add all child comments (replies)
		if len(comment.ChildComments) > 0 {
			childFlattened := flattenAllComments(comment.ChildComments)
			flattened = append(flattened, childFlattened...)
		}
	}

	return flattened
}

// convertFlattenedToHierarchical converts flattened comments back to hierarchical structure
// This is needed for sample exports to maintain proper parent-child relationships
func convertFlattenedToHierarchical(flattened []InstagramComment) []InstagramComment {
	// Create a map to store comments by ID for quick lookup
	commentMap := make(map[string]*InstagramComment)
	var rootComments []InstagramComment

	// First pass: create all comments in the map
	for i := range flattened {
		commentMap[flattened[i].ID] = &flattened[i]
	}

	// Second pass: build the hierarchy
	for i := range flattened {
		comment := &flattened[i]

		// If this comment has a parent, add it to the parent's children
		if comment.ParentCommentID != "" {
			if parent, exists := commentMap[comment.ParentCommentID]; exists {
				parent.ChildComments = append(parent.ChildComments, *comment)
			}
		} else {
			// This is a root comment
			rootComments = append(rootComments, *comment)
		}
	}

	return rootComments
}

func scrapeComments(mediaID string, config *InstagramConfig) ([]InstagramComment, error) {
	allComments := []InstagramComment{}
	endCursor := ""
	hasNextPage := true
	pageCount := 0

	// Track seen comment IDs to prevent duplicates
	seenCommentIDs := make(map[string]bool)
	duplicateCount := 0

	if config == nil {
		config = getDefaultInstagramConfig()
	}

	fmt.Println("📥 Fetching comments...")

	// Initial delay to avoid immediate detection
	fmt.Println("⏸️ Starting extraction with initial delay...")
	time.Sleep(3 * time.Second)

	for hasNextPage {
		pageCount++
		fmt.Printf("📄 Fetching page %d of comments...\n", pageCount)

		// Add delay before each page request to avoid rate limiting
		if pageCount > 1 {
			fmt.Printf("⏸️ Pausing before page %d...\n", pageCount)
			time.Sleep(3 * time.Second)
		}

		comments, cursor, hasMore, err := fetchCommentsPage(mediaID, endCursor, config)
		if err != nil {
			fmt.Printf("⚠️ Error fetching page %d: %v\n", pageCount, err)

			// Check if this is a session expiration error
			if strings.Contains(err.Error(), "session expired or blocked") {
				fmt.Printf("🔐 Session expired after %d pages. Total comments collected: %d\n", pageCount-1, len(allComments))
				fmt.Printf("💡 Suggestion: Try with fresh session/cookies or implement session refresh logic\n")
				return allComments, fmt.Errorf("instagram session expired after %d pages: %v", pageCount-1, err)
			}

			// Don't return immediately, try to continue with what we have
			if len(comments) == 0 {
				// If we got no comments and an error, we should pause and retry
				if pageCount > 1 && len(allComments) > 0 {
					fmt.Println("⏸️ Pausing before continuing...")
					time.Sleep(3 * time.Second)
					continue // Try this page again
				}
				return allComments, err
			}
			// If we got some comments despite the error, continue with those
		}

		// Process comments with replies using goroutines for maximum speed
		var wg sync.WaitGroup
		commentsChan := make(chan InstagramComment, len(comments))
		semaphore := make(chan struct{}, 10) // Max 10 concurrent main comment reply fetches

		// Count comments with replies for debug
		commentsWithReplies := 0
		for i := range comments {
			if comments[i].ChildCommentCnt > 0 {
				commentsWithReplies++
			}
		}

		if commentsWithReplies > 0 {
			fmt.Printf("🚀 Processing %d main comments with replies using goroutines...\n", commentsWithReplies)
		}

		for i := range comments {
			if comments[i].ChildCommentCnt > 0 {
				wg.Add(1)
				comment := comments[i] // Create copy for goroutine

				go func() {
					defer wg.Done()

					// Acquire semaphore
					semaphore <- struct{}{}
					defer func() { <-semaphore }()

					// Add delay after semaphore acquisition to stagger goroutine execution
					time.Sleep(3 * time.Second)

					fmt.Printf("📝 Comment by %s has %d replies [Main Goroutine]\n",
						comment.User.Username, comment.ChildCommentCnt)

					// Add delay before fetching replies to avoid rate limiting
					time.Sleep(3 * time.Second)

					childComments, err := scrapeReplies(comment.ID, mediaID, config, 1, seenCommentIDs)
					if err != nil {
						fmt.Printf("⚠️ Error fetching replies for comment %s: %v [Main Goroutine]\n", comment.ID, err)
					} else {
						comment.ChildComments = childComments
						fmt.Printf("✅ Successfully fetched %d replies for comment by %s [Main Goroutine]\n",
							len(childComments), comment.User.Username)
					}

					commentsChan <- comment
				}()
			} else {
				commentsChan <- comments[i]
			}
		}

		// Close channel when all goroutines complete
		go func() {
			wg.Wait()
			close(commentsChan)
		}()

		// Collect processed comments and check for duplicates
		processedComments := make([]InstagramComment, 0, len(comments))
		pageDuplicateCount := 0
		for comment := range commentsChan {
			// Check if we've already seen this comment ID
			if seenCommentIDs[comment.ID] {
				pageDuplicateCount++
				fmt.Printf("🔄 Duplicate comment ID detected: %s (by %s) - skipping\n",
					comment.ID, comment.User.Username)
				continue
			}

			// Mark this comment ID as seen
			seenCommentIDs[comment.ID] = true
			processedComments = append(processedComments, comment)
		}

		duplicateCount += pageDuplicateCount
		allComments = append(allComments, processedComments...)
		endCursor = cursor
		hasNextPage = hasMore

		if pageDuplicateCount > 0 {
			fmt.Printf("✅ Page %d: Found %d comments, %d duplicates skipped (Total: %d)\n",
				pageCount, len(processedComments), pageDuplicateCount, len(allComments))
		} else {
			fmt.Printf("✅ Page %d: Found %d comments (Total: %d)\n",
				pageCount, len(processedComments), len(allComments))
		}

		// Respect Instagram's rate limits with smart delay
		time.Sleep(3 * time.Second)
	}

	fmt.Printf("📊 Total main comments retrieved: %d\n", len(allComments))
	if duplicateCount > 0 {
		fmt.Printf("🔄 Total duplicates detected and skipped: %d\n", duplicateCount)
	}
	return allComments, nil
}

// scrapeReplies fetches all replies for a comment with hierarchical logging
func scrapeReplies(commentID string, mediaID string, config *InstagramConfig, depth int, seenCommentIDs map[string]bool) ([]InstagramComment, error) {
	allReplies := []InstagramComment{}
	endCursor := ""
	hasNextPage := true
	pageCount := 0
	duplicateCount := 0

	// Create indentation for hierarchical display
	indent := strings.Repeat("   ", depth)

	for hasNextPage {
		pageCount++
		if pageCount == 1 {
			fmt.Printf("%s🔍 Fetching replies for comment %s (depth %d)...\n", indent, commentID, depth)
		} else {
			// Add delay before each reply page request
			fmt.Printf("%s⏸️ Pausing before reply page %d...\n", indent, pageCount)
			time.Sleep(3 * time.Second)
		}

		replies, cursor, hasMore, err := fetchRepliesPage(commentID, mediaID, endCursor, config)
		if err != nil {
			fmt.Printf("%s⚠️ Error fetching replies page %d for comment %s: %v\n", indent, pageCount, commentID, err)
			// Don't immediately fail, try to return what we have
			if len(replies) == 0 {
				// If we got no replies and an error, we should return what we have so far
				return allReplies, err
			}
			// If we got some replies despite the error, continue with those
		}

		// Process replies with nested replies using goroutines for speed
		var wg sync.WaitGroup
		repliesChan := make(chan InstagramComment, len(replies))
		semaphore := make(chan struct{}, 10) // Limit to 10 concurrent reply fetches

		// Count how many replies have sub-replies (will use goroutines)
		repliesWithSubReplies := 0
		for i := range replies {
			if replies[i].ChildCommentCnt > 0 {
				repliesWithSubReplies++
			}
		}

		if repliesWithSubReplies > 0 {
			fmt.Printf("%s🚀 Processing %d replies with sub-replies using goroutines...\n",
				indent, repliesWithSubReplies)
		}

		for i := range replies {
			if replies[i].ChildCommentCnt > 0 {
				wg.Add(1)
				reply := replies[i] // Create copy for goroutine

				go func() {
					defer wg.Done()

					// Acquire semaphore
					semaphore <- struct{}{}
					defer func() { <-semaphore }()

					// Add delay after semaphore acquisition to stagger goroutine execution
					time.Sleep(3 * time.Second)

					fmt.Printf("%s📝 Reply by %s has %d sub-replies [Goroutine]\n",
						indent, reply.User.Username, reply.ChildCommentCnt)

					// Add delay before fetching nested replies to avoid rate limiting
					time.Sleep(3 * time.Second)

					nestedReplies, err := scrapeReplies(reply.ID, mediaID, config, depth+1, seenCommentIDs)
					if err != nil {
						fmt.Printf("%s⚠️ Error fetching nested replies for reply %s: %v\n", indent, reply.ID, err)
					} else {
						reply.ChildComments = nestedReplies
						fmt.Printf("%s✅ Added %d nested replies from %s's reply [Goroutine]\n",
							indent, len(nestedReplies), reply.User.Username)
					}

					repliesChan <- reply
				}()
			} else {
				repliesChan <- replies[i]
			}
		}

		// Close channel when all goroutines complete
		go func() {
			wg.Wait()
			close(repliesChan)
		}()

		// Collect processed replies and check for duplicates
		processedReplies := make([]InstagramComment, 0, len(replies))
		pageDuplicateCount := 0
		for reply := range repliesChan {
			// Check if we've already seen this reply ID
			if seenCommentIDs[reply.ID] {
				pageDuplicateCount++
				fmt.Printf("%s🔄 Duplicate reply ID detected: %s (by %s) - skipping\n",
					indent, reply.ID, reply.User.Username)
				continue
			}

			// Mark this reply ID as seen
			seenCommentIDs[reply.ID] = true
			processedReplies = append(processedReplies, reply)
		}

		duplicateCount += pageDuplicateCount
		allReplies = append(allReplies, processedReplies...)
		endCursor = cursor
		hasNextPage = hasMore

		// Respect Instagram's rate limits with smart delay
		time.Sleep(3 * time.Second)
	}

	if len(allReplies) > 0 {
		if duplicateCount > 0 {
			fmt.Printf("%s✅ Total replies fetched at depth %d: %d (%d duplicates skipped)\n",
				indent, depth, len(allReplies), duplicateCount)
		} else {
			fmt.Printf("%s✅ Total replies fetched at depth %d: %d\n", indent, depth, len(allReplies))
		}
	}

	return allReplies, nil
}

// fetchRepliesPage fetches a single page of replies to a comment
func fetchRepliesPage(commentID string, mediaID string, endCursor string, config *InstagramConfig) ([]InstagramComment, string, bool, error) {
	var (
		resp *http.Response
		err  error
		body []byte
	)

	// Retry logic
	for retry := range maxRetries {
		client := &http.Client{
			Timeout: 30 * time.Second, // Set a timeout to avoid hanging requests
		}

		// Prepare the variables for the GraphQL query according to the format in the curl command
		variables := map[string]interface{}{
			"after":             nil,
			"before":            nil,
			"media_id":          mediaID,
			"parent_comment_id": commentID,
			"is_chronological":  nil,
			"first":             100, // Increased from 50 to 100
			"last":              nil,
			"__relay_internal__pv__PolarisIsLoggedInrelayprovider": true,
		}

		// If we have a cursor, use it to fetch the next page
		if endCursor != "" {
			variables["after"] = endCursor
		}

		variablesJSON, err := json.Marshal(variables)
		if err != nil {
			return nil, "", false, err
		}

		// Create form data with ALL 15 dynamic Instagram credentials from config
		// Note: Replies API uses different credentials than main comments
		// ✅ UPDATED FROM FRESH REPLIES CURL (2025-01-27):
		formData := url.Values{}
		formData.Set("av", config.UserID) // Updated Instagram App ID (same as comments)
		formData.Set("__d", "www")
		formData.Set("__user", "0")
		formData.Set("__a", "1")
		formData.Set("__req", config.RepliesRequestID) // Replies use different request ID
		formData.Set("__hs", config.Hash)
		formData.Set("dpr", "1")
		formData.Set("__ccg", "GOOD")
		formData.Set("__rev", config.Revision)
		formData.Set("__s", config.RepliesSession) // Replies use different session
		formData.Set("__hsi", config.HashSessionID)
		formData.Set("__dyn", config.Dynamic)
		formData.Set("__csr", config.RepliesCSR)   // Replies use different CSR
		formData.Set("__hsdp", config.RepliesHSDP) // Replies use different HSDP
		formData.Set("__hblp", config.RepliesHBLP) // Replies use different HBLP
		formData.Set("__sjsp", config.RepliesSJSP) // Replies use different SJSP
		formData.Set("__comet_req", "7")
		formData.Set("fb_dtsg", config.FbDtsg)
		formData.Set("jazoest", config.Jazoest)
		formData.Set("lsd", config.Lsd)
		formData.Set("__spin_r", config.SpinR)
		formData.Set("__spin_b", "trunk")
		formData.Set("__spin_t", config.Timestamp)
		formData.Set("__crn", "comet.igweb.PolarisClipsTabDesktopProfiledContentRoute")
		formData.Set("fb_api_caller_class", "RelayModern")
		formData.Set("fb_api_req_friendly_name", "PolarisPostChildCommentsQuery")
		formData.Set("variables", string(variablesJSON))
		formData.Set("server_timestamps", "true")
		formData.Set("doc_id", "29601055489508914") // Same doc_id for replies

		// Create the request
		req, err := http.NewRequest("POST", "https://www.instagram.com/graphql/query", strings.NewReader(formData.Encode()))
		if err != nil {
			return nil, "", false, err
		}

		// Set headers
		req.Header.Set("accept", "*/*")
		req.Header.Set("accept-language", "en-US,en;q=0.9")
		req.Header.Set("cache-control", "no-cache")
		req.Header.Set("content-type", "application/x-www-form-urlencoded")
		req.Header.Set("origin", "https://www.instagram.com")
		req.Header.Set("pragma", "no-cache")
		req.Header.Set("priority", "u=1, i")
		req.Header.Set("referer", "https://www.instagram.com/reels/DIc_KC4vdL9/")
		req.Header.Set("sec-ch-prefers-color-scheme", "light")
		req.Header.Set("sec-ch-ua", "\"Chromium\";v=\"140\", \"Not=A?Brand\";v=\"24\", \"Google Chrome\";v=\"140\"")                                             // Updated Chrome version
		req.Header.Set("sec-ch-ua-full-version-list", "\"Chromium\";v=\"140.0.7339.80\", \"Not=A?Brand\";v=\"24.0.0.0\", \"Google Chrome\";v=\"140.0.7339.80\"") // Updated Chrome version
		req.Header.Set("sec-ch-ua-mobile", "?0")
		req.Header.Set("sec-ch-ua-model", "\"\"")
		req.Header.Set("sec-ch-ua-platform", "\"Linux\"")
		req.Header.Set("sec-ch-ua-platform-version", "\"6.8.0\"")
		req.Header.Set("sec-fetch-dest", "empty")
		req.Header.Set("sec-fetch-mode", "cors")
		req.Header.Set("sec-fetch-site", "same-origin")
		req.Header.Set("user-agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36") // Updated Chrome version
		req.Header.Set("x-asbd-id", "359341")                                                                                                 // Same ASBD ID
		req.Header.Set("x-bloks-version-id", "64f02abc184fb0d9135db12e85e451a3be71c64f7231c320a09e7df0ef1bdf6d")                              // Updated Bloks version
		req.Header.Set("x-csrftoken", config.CSRFToken)
		req.Header.Set("x-fb-friendly-name", "PolarisPostChildCommentsQuery")
		req.Header.Set("x-fb-lsd", config.Lsd)
		req.Header.Set("x-ig-app-id", "936619743392459") // Same Instagram App ID
		req.Header.Set("x-root-field-name", "xdt_api__v1__media__media_id__comments__parent_comment_id__child_comments__connection")

		// Set cookies
		req.Header.Set("Cookie", config.Cookies)

		// Send the request
		resp, err = client.Do(req)
		if err != nil {
			if retry < maxRetries-1 {
				fmt.Printf("   🔄 Reply request failed: %v. Retrying...\n", err)
				time.Sleep(3 * time.Second)
				continue
			}
			return nil, "", false, err
		}

		// Check for rate limiting or other errors
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()

			if resp.StatusCode == 429 || resp.StatusCode >= 500 {
				if retry < maxRetries-1 {
					fmt.Printf("   ⚠️ Reply API returned status code %d. Retrying...\n", resp.StatusCode)
					time.Sleep(3 * time.Second)
					continue
				}
			}

			body, _ := io.ReadAll(resp.Body)
			return nil, "", false, fmt.Errorf("unexpected status code: %d, body: %s", resp.StatusCode, string(body))
		}

		// Success, break out of retry loop
		break
	}

	defer resp.Body.Close()

	// Parse the response
	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", false, err
	}

	// Check for rate limiting
	// if isRateLimited(resp.StatusCode, string(body)) {
	// 	handleRateLimit("replies fetch", 0)
	// 	return nil, "", false, fmt.Errorf("rate limited: status %d", resp.StatusCode)
	// }

	// Log response for debugging
	bodyStr := string(body)
	fmt.Println("🔍 === Instagram Replies API Response ===")
	fmt.Printf("📄 Response Status: %d\n", resp.StatusCode)
	fmt.Printf("📏 Response Length: %d bytes\n", len(bodyStr))

	// Check if this is HTML instead of JSON (session expired/blocked)
	isHTML := strings.HasPrefix(strings.TrimSpace(bodyStr), "<!DOCTYPE html") ||
		strings.HasPrefix(strings.TrimSpace(bodyStr), "<html")

	if isHTML {
		fmt.Printf("🚨 DETECTED: Instagram returned HTML web page instead of JSON API data!\n")
		fmt.Printf("🔐 CAUSE: Session expired, tokens invalid, or API access blocked\n")
		fmt.Printf("📏 HTML Page Size: %d bytes\n", len(bodyStr))

		// Log the first 2000 characters of HTML for examination
		htmlPreview := bodyStr
		if len(htmlPreview) > 2000 {
			htmlPreview = htmlPreview[:2000] + "... [TRUNCATED]"
		}
		fmt.Printf("🔍 === HTML CONTENT PREVIEW (REPLIES) ===\n")
		fmt.Printf("%s\n", htmlPreview)
		fmt.Printf("🔍 === END HTML PREVIEW (REPLIES) ===\n")

		// Also log the full HTML to a file for detailed analysis
		timestamp := time.Now().Format("20060102_150405")
		htmlFilename := fmt.Sprintf("instagram_replies_html_response_%s.html", timestamp)
		if err := os.WriteFile(htmlFilename, []byte(bodyStr), 0644); err != nil {
			fmt.Printf("⚠️ Could not save HTML to file: %v\n", err)
		} else {
			fmt.Printf("💾 Full HTML response saved to: %s\n", htmlFilename)
		}

		return nil, "", false, fmt.Errorf("instagram returned HTML page instead of JSON (session expired or blocked)")
	}

	// Update config with fresh tokens from response headers and body
	updateInstagramConfigFromResponse(config, resp.Header, bodyStr, true) // true = replies API

	// Add delay after token refresh to avoid rate limiting
	time.Sleep(3 * time.Second)

	var response RepliesResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, "", false, err
	}

	// Extract replies
	replies := []InstagramComment{}
	for _, edge := range response.Data.Replies.Edges {
		replies = append(replies, edge.Node)
	}

	return replies,
		response.Data.Replies.PageInfo.EndCursor,
		response.Data.Replies.PageInfo.HasNextPage,
		nil
}

func fetchCommentsPage(mediaID string, endCursor string, config *InstagramConfig) ([]InstagramComment, string, bool, error) {
	var (
		resp *http.Response
		err  error
		body []byte
	)

	// Retry logic
	for retry := range maxRetries {
		client := &http.Client{
			Timeout: 30 * time.Second, // Set a timeout to avoid hanging requests
		}

		// Prepare the variables for the GraphQL query
		variables := map[string]interface{}{
			"media_id": mediaID,
			"__relay_internal__pv__PolarisIsLoggedInrelayprovider": true,
			"fetch_comment_count":           100, // Increased from 50 to 100
			"fetch_comment_count_withchild": 100, // Increased from 50 to 100
			"parent_comment_count":          100, // Increased from 50 to 100
			"child_comment_count":           50,  // Increased from 20 to 50
		}

		variablesJSON, err := json.Marshal(variables)
		if err != nil {
			return nil, "", false, err
		}

		// Create form data with ALL 15 dynamic Instagram credentials from config
		// ✅ UPDATED FROM FRESH CURL (2025-01-27):
		formData := url.Values{}
		formData.Set("av", "17841473303359781") // Updated Instagram App ID
		formData.Set("__d", "www")
		formData.Set("__user", "0")
		formData.Set("__a", "1")
		formData.Set("__req", config.RequestID)
		formData.Set("__hs", config.Hash)
		formData.Set("dpr", "1")
		formData.Set("__ccg", "GOOD")
		formData.Set("__rev", config.Revision)
		formData.Set("__s", config.Session)
		formData.Set("__hsi", config.HashSessionID)
		formData.Set("__dyn", config.Dynamic)
		formData.Set("__csr", config.CSR)
		formData.Set("__hsdp", config.HSDP)
		formData.Set("__hblp", config.HBLP)
		formData.Set("__sjsp", config.SJSP) // Added missing SJSP parameter
		formData.Set("__comet_req", "7")
		formData.Set("fb_dtsg", config.FbDtsg)
		formData.Set("jazoest", config.Jazoest)
		formData.Set("lsd", config.Lsd)
		formData.Set("__spin_r", config.SpinR)
		formData.Set("__spin_b", "trunk")
		formData.Set("__spin_t", config.Timestamp)
		formData.Set("__crn", "comet.igweb.PolarisClipsTabDesktopProfiledContentRoute")
		formData.Set("fb_api_caller_class", "RelayModern")
		formData.Set("fb_api_req_friendly_name", "PolarisPostCommentsContainerQuery")
		formData.Set("variables", string(variablesJSON))
		formData.Set("server_timestamps", "true")
		formData.Set("doc_id", "29789987647283145") // Same doc_id for main comments

		// If we have a cursor, use it to fetch the next page
		if endCursor != "" {
			variables := map[string]interface{}{
				"media_id": mediaID,
				"__relay_internal__pv__PolarisIsLoggedInrelayprovider": true,
				"fetch_comment_count":           100, // Increased from 50 to 100
				"fetch_comment_count_withchild": 100, // Increased from 50 to 100
				"parent_comment_count":          100, // Increased from 50 to 100
				"child_comment_count":           50,  // Increased from 20 to 50
				"after":                         endCursor,
			}
			variablesJSON, _ = json.Marshal(variables)
			formData.Set("variables", string(variablesJSON))
		}

		// Create the request
		req, err := http.NewRequest("POST", "https://www.instagram.com/graphql/query", strings.NewReader(formData.Encode()))
		if err != nil {
			return nil, "", false, err
		}

		// Set headers from the curl command
		req.Header.Set("accept", "*/*")
		req.Header.Set("accept-language", "en-US,en;q=0.9")
		req.Header.Set("cache-control", "no-cache")
		req.Header.Set("content-type", "application/x-www-form-urlencoded")
		req.Header.Set("origin", "https://www.instagram.com")
		req.Header.Set("pragma", "no-cache")
		req.Header.Set("priority", "u=1, i")
		req.Header.Set("referer", "https://www.instagram.com/reels/DIc_KC4vdL9/")
		req.Header.Set("sec-ch-prefers-color-scheme", "light")
		req.Header.Set("sec-ch-ua", "\"Chromium\";v=\"140\", \"Not=A?Brand\";v=\"24\", \"Google Chrome\";v=\"140\"")                                             // Updated Chrome version
		req.Header.Set("sec-ch-ua-full-version-list", "\"Chromium\";v=\"140.0.7339.80\", \"Not=A?Brand\";v=\"24.0.0.0\", \"Google Chrome\";v=\"140.0.7339.80\"") // Updated Chrome version
		req.Header.Set("sec-ch-ua-mobile", "?0")
		req.Header.Set("sec-ch-ua-model", "\"\"")
		req.Header.Set("sec-ch-ua-platform", "\"Linux\"")
		req.Header.Set("sec-ch-ua-platform-version", "\"6.8.0\"")
		req.Header.Set("sec-fetch-dest", "empty")
		req.Header.Set("sec-fetch-mode", "cors")
		req.Header.Set("sec-fetch-site", "same-origin")
		req.Header.Set("user-agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36") // Updated Chrome version
		req.Header.Set("x-asbd-id", "359341")                                                                                                 // Same ASBD ID
		req.Header.Set("x-bloks-version-id", "64f02abc184fb0d9135db12e85e451a3be71c64f7231c320a09e7df0ef1bdf6d")                              // Updated Bloks version
		req.Header.Set("x-csrftoken", config.CSRFToken)
		req.Header.Set("x-fb-friendly-name", "PolarisPostCommentsContainerQuery")
		req.Header.Set("x-fb-lsd", config.Lsd)
		req.Header.Set("x-ig-app-id", "936619743392459") // Same Instagram App ID
		req.Header.Set("x-root-field-name", "xdt_api__v1__media__media_id__comments__connection")

		// Set cookies from the curl command
		req.Header.Set("Cookie", config.Cookies)

		// Send the request
		resp, err = client.Do(req)
		if err != nil {
			if retry < maxRetries-1 {
				fmt.Printf("🔄 Comments request failed: %v. Retrying...\n", err)
				time.Sleep(3 * time.Second)
			}
			return nil, "", false, err
		}

		// Check for rate limiting or other errors
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()

			if resp.StatusCode == 429 || resp.StatusCode >= 500 {
				if retry < maxRetries-1 {
					fmt.Printf("⚠️ Comments API returned status code %d. Retrying...\n", resp.StatusCode)
					time.Sleep(3 * time.Second)
					continue
				}
			}

			body, _ := io.ReadAll(resp.Body)
			return nil, "", false, fmt.Errorf("unexpected status code: %d, body: %s", resp.StatusCode, string(body))
		}

		// Success, break out of retry loop
		break
	}

	defer resp.Body.Close()

	// Parse the response
	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", false, err
	}

	// Check for rate limiting
	// if isRateLimited(resp.StatusCode, string(body)) {
	// 	handleRateLimit("comments fetch", 0)
	// 	return nil, "", false, fmt.Errorf("rate limited: status %d", resp.StatusCode)
	// }

	// Log response for debugging
	bodyStr := string(body)
	fmt.Println("Bodu string:", bodyStr)
	fmt.Println("🔍 === Instagram API Response ===")
	fmt.Printf("📄 Response Status: %d\n", resp.StatusCode)
	fmt.Printf("📏 Response Length: %d bytes\n", len(bodyStr))

	// Check if this is HTML instead of JSON (session expired/blocked)
	isHTML := strings.HasPrefix(strings.TrimSpace(bodyStr), "<!DOCTYPE html") ||
		strings.HasPrefix(strings.TrimSpace(bodyStr), "<html")

	if isHTML {
		fmt.Printf("🚨 DETECTED: Instagram returned HTML web page instead of JSON API data!\n")
		fmt.Printf("🔐 CAUSE: Session expired, tokens invalid, or API access blocked\n")
		fmt.Printf("📏 HTML Page Size: %d bytes\n", len(bodyStr))

		// Log the first 2000 characters of HTML for examination
		htmlPreview := bodyStr
		if len(htmlPreview) > 2000 {
			htmlPreview = htmlPreview[:2000] + "... [TRUNCATED]"
		}
		fmt.Printf("🔍 === HTML CONTENT PREVIEW ===\n")
		fmt.Printf("%s\n", htmlPreview)
		fmt.Printf("🔍 === END HTML PREVIEW ===\n")

		// Also log the full HTML to a file for detailed analysis
		timestamp := time.Now().Format("20060102_150405")
		htmlFilename := fmt.Sprintf("instagram_html_response_%s.html", timestamp)
		if err := os.WriteFile(htmlFilename, []byte(bodyStr), 0644); err != nil {
			fmt.Printf("⚠️ Could not save HTML to file: %v\n", err)
		} else {
			fmt.Printf("💾 Full HTML response saved to: %s\n", htmlFilename)
		}

		return nil, "", false, fmt.Errorf("instagram returned HTML page instead of JSON (session expired or blocked)")
	}

	// Show first 500 chars for analysis (only if JSON)
	preview := bodyStr
	if len(bodyStr) > 500 {
		preview = bodyStr[:500] + "..."
	}
	fmt.Printf("📝 Response Preview: %s\n", preview)
	fmt.Println("🔍 === End Instagram Response ===")

	// Update config with fresh tokens from response headers and body
	updateInstagramConfigFromResponse(config, resp.Header, bodyStr, false) // false = comments API

	// Add delay after token refresh to avoid rate limiting
	time.Sleep(3 * time.Second)
	var response Response
	err = json.Unmarshal(body, &response)
	if err != nil {
		fmt.Printf("❌ JSON Parse Error: %v\n", err)
		return nil, "", false, fmt.Errorf("failed to parse JSON response: %v", err)
	}

	// Extract comments
	comments := []InstagramComment{}
	for _, edge := range response.Data.Comments.Edges {
		comments = append(comments, edge.Node)
	}

	return comments,
		response.Data.Comments.PageInfo.EndCursor,
		response.Data.Comments.PageInfo.HasNextPage,
		nil
}

// exportInstagramCommentsToExcel exports Instagram comments to an Excel file
func exportInstagramCommentsToExcel(comments []InstagramComment, sourceURL string) (string, error) {
	return exportInstagramCommentsToExcelInternal(comments, sourceURL, true)
}

// exportInstagramCommentsToExcelInternal exports Instagram comments to an Excel file with optional sample creation
func exportInstagramCommentsToExcelInternal(comments []InstagramComment, sourceURL string, createSample bool) (string, error) {
	return exportInstagramCommentsToExcelWithFilename(comments, sourceURL, createSample, "")
}

// exportInstagramCommentsToExcelWithFilename exports Instagram comments to an Excel file with optional sample creation and custom filename
func exportInstagramCommentsToExcelWithFilename(comments []InstagramComment, sourceURL string, createSample bool, customFilename string) (string, error) {
	// Add delay before Excel export to simulate processing time
	time.Sleep(3 * time.Second)

	// Create a new Excel file
	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			fmt.Println("Error closing Excel file:", err)
		}
	}()

	// Create a new sheet
	sheetName := "Comments"
	index, err := f.NewSheet(sheetName)
	if err != nil {
		return "", fmt.Errorf("error creating sheet: %w", err)
	}
	f.SetActiveSheet(index)

	// Delete default Sheet1
	f.DeleteSheet("Sheet1")

	// Set headers
	headers := []string{
		"Comment ID", "Author Name", "Author ID", "Comment Text", "Created Time",
		"Likes Count", "Reply Count", "Depth", "Is Reply", "Parent Comment ID", "Parent Author",
		"URL",
	}

	// Set column widths
	columnWidths := map[string]float64{
		"A": 20, // Comment ID
		"B": 25, // Author Name
		"C": 20, // Author ID
		"D": 60, // Comment Text
		"E": 20, // Created Time
		"F": 12, // Likes Count
		"G": 12, // Reply Count
		"H": 10, // Depth
		"I": 10, // Is Reply
		"J": 20, // Parent Comment ID
		"K": 25, // Parent Author
		"L": 40, // URL
	}

	for col, width := range columnWidths {
		f.SetColWidth(sheetName, col, col, width)
	}

	// Style for headers
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{
			Bold: true,
			Size: 12,
		},
		Fill: excelize.Fill{
			Type:    "pattern",
			Color:   []string{"#E0E0E0"},
			Pattern: 1,
		},
		Border: []excelize.Border{
			{Type: "bottom", Color: "#000000", Style: 1},
		},
	})
	if err != nil {
		fmt.Println("Warning: Error creating header style:", err)
	}

	// Write headers
	for i, header := range headers {
		cell := fmt.Sprintf("%s1", string(rune('A'+i)))
		f.SetCellValue(sheetName, cell, header)
		if headerStyle != 0 {
			f.SetCellStyle(sheetName, cell, cell, headerStyle)
		}
	}

	// Create a map to organize comments by their parent ID
	mainComments := []int{} // Indices of top-level comments

	// First pass: categorize comments by their parent
	for i, comment := range comments {
		if len(comment.ChildComments) > 0 {
			// This comment has replies, but we need to check if it's a top-level comment
			// For Instagram, we need to check the structure differently
			mainComments = append(mainComments, i)
		} else {
			// Check if this is a reply by looking at the structure
			// For now, treat all as main comments and handle replies in ChildComments
			mainComments = append(mainComments, i)
		}
	}

	// Function to recursively add comments to the Excel file
	row := 2 // Start from row 2 (after headers)

	// Helper function to write a comment and its replies recursively
	var writeCommentWithReplies func(comment InstagramComment, depth int, parentID string, parentAuthor string, sourceURL string) int
	writeCommentWithReplies = func(comment InstagramComment, depth int, parentID string, parentAuthor string, sourceURL string) int {
		// Format creation time
		createdTime := time.Unix(comment.CreatedAt, 0).Format("2006-01-02 15:04:05")

		// Determine if this is a reply
		isReply := depth > 0

		// Generate Instagram comment URL (Instagram format: post_url?commentId=comment_id)
		var commentURL string
		if sourceURL != "" {
			// Remove any existing query parameters and add commentId
			baseURL := strings.Split(sourceURL, "?")[0]
			commentURL = fmt.Sprintf("%s?commentId=%s", baseURL, comment.ID)
		}

		// Write row data
		rowData := []interface{}{
			comment.ID,
			comment.User.Username,
			comment.User.ID,
			comment.Text,
			createdTime,
			comment.LikeCount,
			comment.ChildCommentCnt,
			depth,
			isReply,
			parentID,
			parentAuthor,
			commentURL,
		}

		for i, value := range rowData {
			cell := fmt.Sprintf("%s%d", string(rune('A'+i)), row)
			f.SetCellValue(sheetName, cell, value)
		}

		// Style based on depth
		if depth > 0 {
			// Apply indentation style for replies
			indentStyle, _ := f.NewStyle(&excelize.Style{
				Fill: excelize.Fill{
					Type:    "pattern",
					Color:   []string{fmt.Sprintf("#F8F8F%d", 8-depth)}, // Lighter shade for deeper replies
					Pattern: 1,
				},
			})
			if indentStyle != 0 {
				f.SetCellStyle(sheetName, fmt.Sprintf("A%d", row), fmt.Sprintf("L%d", row), indentStyle)
			}
		}

		row++

		// Write all child comments recursively, passing current comment as parent
		for _, childComment := range comment.ChildComments {
			row = writeCommentWithReplies(childComment, depth+1, comment.ID, comment.User.Username, sourceURL)
		}

		return row
	}

	// Write all main comments and their replies
	for _, commentIdx := range mainComments {
		row = writeCommentWithReplies(comments[commentIdx], 0, "", "", sourceURL)
	}

	// Add metadata sheet
	metaSheetName := "Metadata"
	_, err = f.NewSheet(metaSheetName)
	if err != nil {
		fmt.Println("Warning: Error creating metadata sheet:", err)
	} else {
		// Calculate totals properly
		totalComments := countAllComments(comments)
		totalReplies := countAllReplies(comments)

		// Set metadata
		f.SetCellValue(metaSheetName, "A1", "Source URL")
		f.SetCellValue(metaSheetName, "B1", sourceURL)

		f.SetCellValue(metaSheetName, "A2", "Extraction Date")
		f.SetCellValue(metaSheetName, "B2", time.Now().Format("2006-01-02 15:04:05"))

		f.SetCellValue(metaSheetName, "A3", "Total Items (Comments + Replies)")
		f.SetCellValue(metaSheetName, "B3", totalComments)

		f.SetCellValue(metaSheetName, "A4", "Main Comments")
		f.SetCellValue(metaSheetName, "B4", len(comments))

		f.SetCellValue(metaSheetName, "A5", "Total Replies")
		f.SetCellValue(metaSheetName, "B5", totalReplies)
	}

	// Create directory for exports if it doesn't exist
	exportDir := "exports"
	if _, err := os.Stat(exportDir); os.IsNotExist(err) {
		if err := os.Mkdir(exportDir, 0755); err != nil {
			return "", fmt.Errorf("error creating exports directory: %w", err)
		}
	}

	// Calculate totals for consistent logging
	totalItems := countAllComments(comments)
	totalReplies := countAllReplies(comments)

	// Generate filename with timestamp (consistent with FB/TikTok) or use custom filename
	var filename string
	if customFilename != "" {
		filename = filepath.Join(exportDir, customFilename)
	} else {
		timestamp := time.Now().Format("20060102_150405")
		filename = filepath.Join(exportDir, fmt.Sprintf("instagram_comments_%s_%d.xlsx", timestamp, totalItems))
	}

	// Save the file
	if err := f.SaveAs(filename); err != nil {
		return "", fmt.Errorf("error saving Excel file: %w", err)
	}

	fmt.Printf("✅ Exported %d total items (%d comments + %d replies) to Excel file: %s\n",
		totalItems, len(comments), totalReplies, filename)

	// Create sample file with first 100 comments
	if createSample {
		sampleFilename := strings.TrimSuffix(filename, ".xlsx") + "_sample.xlsx"
		if totalItems > 100 {
			// Get first 100 items from flattened comments
			allCommentsFlattened := flattenAllComments(comments)
			if len(allCommentsFlattened) > 100 {
				sampleComments := allCommentsFlattened[:100]
				// Convert back to hierarchical structure for sample export
				sampleHierarchical := convertFlattenedToHierarchical(sampleComments)
				// Extract just the filename part (without directory) for the sample
				sampleFilenameOnly := filepath.Base(sampleFilename)
				_, err := exportInstagramCommentsToExcelWithFilename(sampleHierarchical, sourceURL, false, sampleFilenameOnly)
				if err != nil {
					fmt.Printf("⚠️ Warning: Failed to create sample file: %v\n", err)
				} else {
					fmt.Printf("✅ Created sample file with %d comments: %s\n", len(sampleComments), sampleFilename)
				}
			}
		} else {
			fmt.Printf("ℹ️ Total comments (%d) <= 100, skipping sample file creation\n", totalItems)
		}
	}

	return filename, nil
}
