package utils

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	neturl "net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const (
	targetCommentsQuery  = "PolarisPostCommentsContainerQuery"
	targetRepliesQuery   = "PolarisPostChildCommentsQuery"
	hijackTimeout        = 60 * time.Second
	highCommentThreshold = 1_000
	minHumanReelDelay    = 3 * time.Second
	maxHumanReelDelay    = 6 * time.Second
)

var commentCountPattern = regexp.MustCompile(`\d+(?:[,.]\d+)?\s*[kKmM]?`)

type reelCommentMatch struct {
	element *rod.Element
	text    string
	count   int
	score   float64
}

type configCapture struct {
	mu         sync.Mutex
	config     *InstagramConfig
	hasMain    bool
	hasReplies bool
}

// HijackInstagramConfig navigates Instagram reels, finds one with enough comments,
// opens comments + replies, and intercepts the GraphQL requests to extract
// the rotating session values needed for direct API calls.
func HijackInstagramConfig(page *rod.Page) (*InstagramConfig, error) {
	capture := &configCapture{config: &InstagramConfig{}}

	router := page.HijackRequests()
	router.MustAdd("*graphql*", func(ctx *rod.Hijack) {
		body := ctx.Request.Body()
		friendlyName := formValue(body, "fb_api_req_friendly_name")

		switch friendlyName {
		case targetCommentsQuery:
			extractMainConfig(ctx, capture)
		case targetRepliesQuery:
			extractRepliesConfig(ctx, capture)
		}

		ctx.ContinueRequest(&proto.FetchContinueRequest{})
	})
	go router.Run()
	defer router.MustStop()

	// Try the current reel first, then keep navigating until we find one
	// with enough comments to guarantee a replies button exists.
	if openCommentsForFirstQualifiedReel(page) {
		triggerFirstRepliesRequest(page)
		return waitForCapturedConfig(capture, hijackTimeout)
	}

	for {
		waitBeforeNextReel()

		previousURL := currentPageURL(page)
		page.MustElement(`div[aria-label="Navigate to next Reel"]`).MustClick()
		fmt.Println("⏳ Navigated to next Reel")

		if !waitForURLChange(page, previousURL, 10*time.Second) {
			fmt.Println("⚠️ Reel URL did not change after clicking next")
		}

		waitForReelPageReady(page)

		if openCommentsForFirstQualifiedReel(page) {
			triggerFirstRepliesRequest(page)
			return waitForCapturedConfig(capture, hijackTimeout)
		}
	}
}

// ── reel navigation helpers ───────────────────────────────────────────────────

func openCommentsForFirstQualifiedReel(page *rod.Page) bool {
	waitForReelPageReady(page)

	match, err := currentReelCommentMatch(page)
	if err != nil {
		fmt.Printf("⚠️ Could not read current reel comments: %v\n", err)
		return false
	}

	fmt.Printf("⏳ Total comments: %s\n", match.text)
	if match.count < highCommentThreshold {
		fmt.Printf("ℹ️ Reel has fewer than %d comments: %d\n", highCommentThreshold, match.count)
		return false
	}

	fmt.Printf("✅ Reel has %d+ comments: %d\n", highCommentThreshold, match.count)

	clickTarget := commentClickTarget(match.element)
	waitForReelPageReady(page)
	clickTarget.MustClick()
	waitForReelPageReady(page)

	fmt.Println("💬 Opened comments for qualifying reel")
	return true
}

func triggerFirstRepliesRequest(page *rod.Page) {
	waitForReelPageReady(page)

	dialogs := page.MustElements(`div[role="dialog"]`)
	for _, dialog := range dialogs {
		visible, err := dialog.Visible()
		if err != nil || !visible {
			continue
		}

		replyButtons := dialog.MustElements("div.x1i10hfl.xjbqb8w.x1ejq31n.x18oe1m7.x1sy0etr.xstzfhl.x972fbf.x10w94by.x1qhh985.x14e42zd.x9f619.x1ypdohk.xt0psk2.x3ct3a4.xdj266r.x14z9mp.xat24cr.x1lziwak.xexx8yu.xyri2b.x18d9i69.x1c1uobl.x16tdsg8.x1hl2dhg.xggy1nq.x1a2a7pz.x87ps6o.x1d5wrs8")
		fmt.Printf("🔍 Found %d replies buttons in comments dialog\n", len(replyButtons))

		for _, button := range replyButtons {
			visible, err := button.Visible()
			if err != nil || !visible {
				continue
			}

			fmt.Println("💬 Clicking first replies button to trigger replies GraphQL request")
			button.MustClick()
			waitForReelPageReady(page)
			return
		}
	}

	fmt.Println("⚠️ No visible replies button found inside comments dialog")
}

func currentReelCommentMatch(page *rod.Page) (*reelCommentMatch, error) {
	candidates, err := page.Elements(`div[aria-haspopup="menu"]`)
	if err != nil {
		return nil, err
	}

	var bestMatch *reelCommentMatch

	for _, candidate := range candidates {
		if !isElementOrParentVisible(candidate) {
			continue
		}

		text, score := reelCommentCandidate(candidate)
		if text == "" {
			continue
		}

		count, err := parseInstagramCount(text)
		if err != nil {
			continue
		}

		if bestMatch == nil || score < bestMatch.score {
			bestMatch = &reelCommentMatch{
				element: candidate,
				text:    text,
				count:   count,
				score:   score,
			}
		}
	}

	if bestMatch == nil {
		return nil, fmt.Errorf("no visible comment count found")
	}

	return bestMatch, nil
}

func parseInstagramCount(text string) (int, error) {
	cleaned := strings.TrimSpace(text)
	cleaned = strings.ReplaceAll(cleaned, ",", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	if cleaned == "" {
		return 0, fmt.Errorf("empty count")
	}

	multiplier := 1.0
	switch cleaned[len(cleaned)-1] {
	case 'k', 'K':
		multiplier = 1_000
		cleaned = cleaned[:len(cleaned)-1]
	case 'm', 'M':
		multiplier = 1_000_000
		cleaned = cleaned[:len(cleaned)-1]
	}

	count, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, err
	}

	return int(count * multiplier), nil
}

func waitBeforeNextReel() {
	delay := minHumanReelDelay
	if maxHumanReelDelay > minHumanReelDelay {
		delay += time.Duration(rand.Int64N(int64(maxHumanReelDelay - minHumanReelDelay)))
	}
	fmt.Printf("⏳ Watching reel for %s before moving on...\n", delay.Round(time.Second))
	time.Sleep(delay)
}

func waitForReelPageReady(page *rod.Page) {
	page.MustWaitLoad().MustWaitDOMStable()
}

func waitForURLChange(page *rod.Page, previousURL string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if currentPageURL(page) != previousURL {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

func currentPageURL(page *rod.Page) string {
	return page.MustInfo().URL
}

func waitForCapturedConfig(capture *configCapture, timeout time.Duration) (*InstagramConfig, error) {
	fmt.Println("⏳ Waiting for fresh comments and replies request values...")
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if config, ok := capture.result(); ok {
			fmt.Println("✅ Captured fresh Instagram config from browser")
			return config, nil
		}
		time.Sleep(250 * time.Millisecond)
	}

	return nil, fmt.Errorf("timed out waiting for Instagram config (comments=%v replies=%v)",
		capture.hasMain, capture.hasReplies)
}

// ── GraphQL config extraction ─────────────────────────────────────────────────

func extractMainConfig(ctx *rod.Hijack, capture *configCapture) {
	body := ctx.Request.Body()
	headers := ctx.Request.Req().Header
	rawURL := ctx.Request.URL()

	config := &InstagramConfig{
		// Auth
		CSRFToken: firstOf(headers.Get("X-Csrftoken"), cookieVal(rawURL, headers.Get("Cookie"), "csrftoken")),
		SessionID: cookieVal(rawURL, headers.Get("Cookie"), "sessionid"),
		UserID:    cookieVal(rawURL, headers.Get("Cookie"), "ds_user_id"),
		Cookies:   headers.Get("Cookie"),

		// Rotating body fields
		AppID:         formValue(body, "av"),
		RequestID:     formValue(body, "__req"),
		Hash:          formValue(body, "__hs"),
		Timestamp:     formValue(body, "__spin_t"),
		Revision:      formValue(body, "__rev"),
		Session:       formValue(body, "__s"),
		HashSessionID: formValue(body, "__hsi"),
		Dynamic:       formValue(body, "__dyn"),
		CCG:           formValue(body, "__ccg"),
		CSR:           formValue(body, "__csr"),
		HSDP:          formValue(body, "__hsdp"),
		HBLP:          formValue(body, "__hblp"),
		SJSP:          formValue(body, "__sjsp"),
		FbDtsg:        formValue(body, "fb_dtsg"),
		Jazoest:       formValue(body, "jazoest"),
		Lsd:           firstOf(formValue(body, "lsd"), headers.Get("X-Fb-Lsd")),
		SpinR:         formValue(body, "__spin_r"),
		DocID:         formValue(body, "doc_id"),

		// Rotating UA / Chrome version
		UserAgent:              headers.Get("User-Agent"),
		SecCHUA:                headers.Get("Sec-Ch-Ua"),
		SecCHUAFullVersionList: headers.Get("Sec-Ch-Ua-Full-Version-List"),

		LastTokenUpdate: time.Now(),
	}

	capture.mu.Lock()
	mergeMain(capture.config, config)
	capture.hasMain = true
	capture.mu.Unlock()

	fmt.Printf("📥 Captured main comments config (doc_id=%s, rev=%s, lsd=%s)\n",
		config.DocID, config.Revision, config.Lsd)
}

func extractRepliesConfig(ctx *rod.Hijack, capture *configCapture) {
	body := ctx.Request.Body()
	headers := ctx.Request.Req().Header

	capture.mu.Lock()
	capture.config.RepliesRequestID = formValue(body, "__req")
	capture.config.RepliesSession = formValue(body, "__s")
	capture.config.RepliesCSR = formValue(body, "__csr")
	capture.config.RepliesHSDP = formValue(body, "__hsdp")
	capture.config.RepliesHBLP = formValue(body, "__hblp")
	capture.config.RepliesSJSP = formValue(body, "__sjsp")
	capture.config.RepliesDocID = formValue(body, "doc_id")
	capture.config.RepliesFBFriendlyName = firstOf(headers.Get("X-Fb-Friendly-Name"), targetRepliesQuery)
	capture.config.RepliesFBAPIReqFriendlyName = targetRepliesQuery
	capture.hasReplies = true
	capture.mu.Unlock()

	fmt.Printf("📥 Captured replies config (doc_id=%s, req=%s)\n",
		formValue(body, "doc_id"), formValue(body, "__req"))
}

func mergeMain(dst *InstagramConfig, src *InstagramConfig) {
	dst.CSRFToken = src.CSRFToken
	dst.SessionID = src.SessionID
	dst.UserID = src.UserID
	dst.Cookies = src.Cookies
	dst.AppID = src.AppID
	dst.RequestID = src.RequestID
	dst.Hash = src.Hash
	dst.Timestamp = src.Timestamp
	dst.Revision = src.Revision
	dst.Session = src.Session
	dst.HashSessionID = src.HashSessionID
	dst.Dynamic = src.Dynamic
	dst.CCG = src.CCG
	dst.CSR = src.CSR
	dst.HSDP = src.HSDP
	dst.HBLP = src.HBLP
	dst.SJSP = src.SJSP
	dst.FbDtsg = src.FbDtsg
	dst.Jazoest = src.Jazoest
	dst.Lsd = src.Lsd
	dst.SpinR = src.SpinR
	dst.DocID = src.DocID
	dst.UserAgent = src.UserAgent
	dst.SecCHUA = src.SecCHUA
	dst.SecCHUAFullVersionList = src.SecCHUAFullVersionList
	dst.LastTokenUpdate = src.LastTokenUpdate
}

func (c *configCapture) result() (*InstagramConfig, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasMain || !c.hasReplies {
		return nil, false
	}
	copy := *c.config
	return &copy, true
}

// ── element scoring helpers ───────────────────────────────────────────────────

func reelCommentCandidate(el *rod.Element) (string, float64) {
	text := extractCommentCount(el.MustText())
	if text == "" {
		parentText, ok := firstParentCountText(el)
		if !ok {
			return "", 0
		}
		text = parentText
	}

	score, ok := elementScore(el)
	if !ok {
		if parent, ok := firstVisibleParent(el); ok {
			return text, scoreForElement(parent)
		}
		return text, math.MaxFloat64
	}

	return text, score
}

func extractCommentCount(text string) string {
	match := commentCountPattern.FindString(strings.TrimSpace(text))
	if match == "" {
		return ""
	}
	return strings.ReplaceAll(match, " ", "")
}

func firstParentCountText(el *rod.Element) (string, bool) {
	parents, err := el.Parents(`button, a, div[role="button"]`)
	if err != nil {
		return "", false
	}
	for _, parent := range parents {
		text := extractCommentCount(parent.MustText())
		if text != "" {
			return text, true
		}
	}
	return "", false
}

func commentClickTarget(el *rod.Element) *rod.Element {
	parents, err := el.Parents(`button, a, div[role="button"]`)
	if err == nil {
		for _, parent := range parents {
			visible, err := parent.Visible()
			if err == nil && visible {
				return parent
			}
		}
	}
	return el
}

func isElementOrParentVisible(el *rod.Element) bool {
	visible, err := el.Visible()
	if err == nil && visible {
		return true
	}
	_, ok := firstVisibleParent(el)
	return ok
}

func firstVisibleParent(el *rod.Element) (*rod.Element, bool) {
	parents, err := el.Parents(`button, a, div[role="button"], div`)
	if err != nil {
		return nil, false
	}
	for _, parent := range parents {
		visible, err := parent.Visible()
		if err == nil && visible {
			return parent, true
		}
	}
	return nil, false
}

func elementScore(el *rod.Element) (float64, bool) {
	shape, err := el.Shape()
	if err != nil || len(shape.Quads) == 0 || len(shape.Quads[0]) < 8 {
		return 0, false
	}
	return scoreForQuad(shape.Quads[0]), true
}

func scoreForElement(el *rod.Element) float64 {
	score, ok := elementScore(el)
	if !ok {
		return math.MaxFloat64
	}
	return score
}

func scoreForQuad(quad []float64) float64 {
	var centerX, centerY, maxX, maxY float64
	for i := 0; i < 8; i += 2 {
		centerX += quad[i]
		centerY += quad[i+1]
		maxX = math.Max(maxX, quad[i])
		maxY = math.Max(maxY, quad[i+1])
	}
	centerX /= 4
	centerY /= 4

	rightRailBias := math.Abs(centerX - maxX*0.9)
	centerBias := math.Abs(centerY - maxY*0.5)
	return rightRailBias + centerBias
}

// ── small helpers ─────────────────────────────────────────────────────────────

func formValue(body, key string) string {
	values, err := neturl.ParseQuery(body)
	if err != nil {
		return ""
	}
	return values.Get(key)
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func cookieVal(rawURL *neturl.URL, cookieHeader, name string) string {
	if rawURL == nil || cookieHeader == "" {
		return ""
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return ""
	}
	req := &http.Request{Header: http.Header{}}
	req.Header.Set("Cookie", cookieHeader)
	jar.SetCookies(rawURL, req.Cookies())
	for _, c := range jar.Cookies(rawURL) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

// trimCookies strips cookies that aren't needed for API requests,
// keeping only the ones Instagram actually checks.
func trimCookies(raw string) string {
	keep := map[string]bool{
		"csrftoken":  true,
		"ds_user_id": true,
		"sessionid":  true,
		"datr":       true,
		"ig_did":     true,
		"mid":        true,
		"rur":        true,
	}
	var parts []string
	for _, part := range strings.Split(raw, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && keep[strings.TrimSpace(kv[0])] {
			parts = append(parts, strings.TrimSpace(part))
		}
	}
	return strings.Join(parts, "; ")
}
