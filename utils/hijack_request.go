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

const highCommentThreshold = 5_000
const targetGraphQLFriendlyName = "PolarisPostCommentsContainerQuery"
const targetRepliesFriendlyName = "PolarisPostChildCommentsQuery"
const minHumanReelDelay = 5 * time.Second
const maxHumanReelDelay = 10 * time.Second

var commentCountPattern = regexp.MustCompile(`\d+(?:[,.]\d+)?\s*[kKmM]?`)

type reelCommentMatch struct {
	element *rod.Element
	text    string
	count   int
	score   float64
}

type instagramConfigCapture struct {
	mu               sync.Mutex
	config           *InstagramConfig
	hasMainConfig    bool
	hasRepliesConfig bool
}

func HijackInitialCommentsRequest(page *rod.Page) (*InstagramConfig, error) {
	waitForReelPageReady(page)

	capture := &instagramConfigCapture{config: &InstagramConfig{}}
	router := startGraphQLLogger(page, capture)
	defer router.MustStop()

	if openCommentsForFirstQualifiedReel(page) {
		triggerFirstRepliesRequest(page)
		return waitForCapturedInstagramConfig(capture, 20*time.Second)
	}

	for {
		waitBeforeNextReel()

		previousURL := currentPageURL(page)
		nextReelButton := page.MustElement(`div[aria-label="Navigate to next Reel"]`)

		nextReelButton.MustClick()

		fmt.Println("⏳ Navigated to next Reel")

		if !waitForURLChange(page, previousURL, 10*time.Second) {
			fmt.Println("⚠️ Reel URL did not change after clicking next")
		}
		waitForReelPageReady(page)

		if openCommentsForFirstQualifiedReel(page) {
			triggerFirstRepliesRequest(page)
			return waitForCapturedInstagramConfig(capture, 20*time.Second)
		}
	}
}

func startGraphQLLogger(page *rod.Page, capture *instagramConfigCapture) *rod.HijackRouter {
	router := page.HijackRequests()

	router.MustAdd("*graphql*", func(ctx *rod.Hijack) {
		requestURL := ctx.Request.URL().String()
		requestBody := ctx.Request.Body()
		docID := graphqlValue(requestBody, "doc_id")
		friendlyName := graphqlValue(requestBody, "fb_api_req_friendly_name")
		variables := graphqlValue(requestBody, "variables")

		if friendlyName != targetGraphQLFriendlyName && friendlyName != targetRepliesFriendlyName {
			ctx.ContinueRequest(&proto.FetchContinueRequest{})
			return
		}

		fmt.Printf("🛰️ GraphQL request: %s %s\n", ctx.Request.Method(), requestURL)
		if docID != "" {
			fmt.Printf("   doc_id: %s\n", docID)
		}
		if friendlyName != "" {
			fmt.Printf("   friendly_name: %s\n", friendlyName)
		}
		if variables != "" {
			fmt.Printf("   variables: %s\n", truncateLogValue(variables, 500))
		} else if requestBody != "" {
			fmt.Printf("   body: %s\n", truncateLogValue(requestBody, 500))
		}

		config, err := instagramConfigFromGraphQLRequest(ctx)
		if err != nil {
			fmt.Printf("⚠️ Could not extract Instagram config from GraphQL request: %v\n", err)
		} else if friendlyName == targetGraphQLFriendlyName {
			capture.updateMain(config)
			fmt.Printf("   comments config: %+v\n", *config)
		} else {
			capture.updateReplies(config)
			fmt.Printf("   replies config: %+v\n", *config)
		}

		ctx.ContinueRequest(&proto.FetchContinueRequest{})
	})

	go router.Run()
	return router
}

func openCommentsForFirstQualifiedReel(page *rod.Page) bool {
	waitForReelPageReady(page)

	match, err := currentReelCommentMatch(page)
	if err != nil {
		fmt.Printf("⚠️ Could not read current reel comments: %v\n", err)
		return false
	}

	fmt.Printf("⏳ Total comments: %s\n", match.text)
	if match.count >= highCommentThreshold {
		fmt.Printf("✅ Reel has at least 10K comments: %d\n", match.count)

		clickTarget := commentClickTarget(match.element)
		waitForReelPageReady(page)
		clickTarget.MustClick()
		waitForReelPageReady(page)

		fmt.Println("💬 Opened comments for qualifying reel")
		return true
	}

	fmt.Printf("ℹ️ Reel has fewer than 10K comments: %d\n", match.count)
	return false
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
	lastChar := cleaned[len(cleaned)-1]
	switch lastChar {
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

func currentPageURL(page *rod.Page) string {
	return page.MustInfo().URL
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

func waitForGraphQLRequests() {
	fmt.Println("⏳ Waiting for GraphQL requests after opening comments...")
	time.Sleep(15 * time.Second)
}

func waitForCapturedInstagramConfig(capture *instagramConfigCapture, timeout time.Duration) (*InstagramConfig, error) {
	fmt.Println("⏳ Waiting for fresh comments and replies request values...")
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if config, ok := capture.result(); ok {
			fmt.Println("✅ Captured fresh Instagram request config")
			return config, nil
		}

		time.Sleep(250 * time.Millisecond)
	}

	return nil, fmt.Errorf("timed out waiting for comments and replies request values")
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

			fmt.Println("💬 Clicking first replies button inside comments dialog to trigger replies request")
			button.MustClick()
			waitForReelPageReady(page)
			return
		}
	}

	fmt.Println("⚠️ No visible replies button found inside comments dialog to trigger replies request")
}

func waitForReelPageReady(page *rod.Page) {
	page.MustWaitLoad().MustWaitDOMStable()
}

func waitBeforeNextReel() {
	delay := minHumanReelDelay
	if maxHumanReelDelay > minHumanReelDelay {
		delay += time.Duration(rand.Int64N(int64(maxHumanReelDelay - minHumanReelDelay)))
	}

	fmt.Printf("⏳ Watching reel for %s before moving on...\n", delay.Round(time.Second))
	time.Sleep(delay)
}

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
	var centerX float64
	var centerY float64
	var maxX float64
	var maxY float64

	for i := 0; i < 8; i += 2 {
		centerX += quad[i]
		centerY += quad[i+1]
		maxX = math.Max(maxX, quad[i])
		maxY = math.Max(maxY, quad[i+1])
	}

	centerX /= 4
	centerY /= 4

	rightRailTarget := maxX * 0.9
	verticalTarget := maxY * 0.5
	rightRailBias := math.Abs(centerX - rightRailTarget)
	centerBias := math.Abs(centerY - verticalTarget)

	return rightRailBias + centerBias
}

func graphqlValue(body string, key string) string {
	values, err := neturl.ParseQuery(body)
	if err != nil {
		return ""
	}

	return values.Get(key)
}

func truncateLogValue(value string, maxLen int) string {
	if len(value) <= maxLen {
		return value
	}

	return value[:maxLen] + "..."
}

func (c *instagramConfigCapture) updateMain(config *InstagramConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()

	mergeCommonInstagramConfig(c.config, config)
	c.config.RequestID = config.RequestID
	c.config.Hash = config.Hash
	c.config.Timestamp = config.Timestamp
	c.config.Revision = config.Revision
	c.config.Session = config.Session
	c.config.HashSessionID = config.HashSessionID
	c.config.Dynamic = config.Dynamic
	c.config.CSR = config.CSR
	c.config.HSDP = config.HSDP
	c.config.HBLP = config.HBLP
	c.config.SJSP = config.SJSP
	c.config.FbDtsg = config.FbDtsg
	c.config.Jazoest = config.Jazoest
	c.config.Lsd = config.Lsd
	c.config.SpinR = config.SpinR
	c.hasMainConfig = true
}

func (c *instagramConfigCapture) updateReplies(config *InstagramConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()

	mergeCommonInstagramConfig(c.config, config)
	c.config.RepliesRequestID = config.RequestID
	c.config.RepliesSession = config.Session
	c.config.RepliesCSR = config.CSR
	c.config.RepliesHSDP = config.HSDP
	c.config.RepliesHBLP = config.HBLP
	c.config.RepliesSJSP = config.SJSP
	c.hasRepliesConfig = true
}

func (c *instagramConfigCapture) result() (*InstagramConfig, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.hasMainConfig || !c.hasRepliesConfig {
		return nil, false
	}

	configCopy := *c.config
	return &configCopy, true
}

func mergeCommonInstagramConfig(dst *InstagramConfig, src *InstagramConfig) {
	dst.CSRFToken = firstNonEmpty(src.CSRFToken, dst.CSRFToken)
	dst.SessionID = firstNonEmpty(src.SessionID, dst.SessionID)
	dst.UserID = firstNonEmpty(src.UserID, dst.UserID)
	dst.Cookies = firstNonEmpty(src.Cookies, dst.Cookies)
	dst.LastTokenUpdate = src.LastTokenUpdate
	dst.UserAgent = firstNonEmpty(src.UserAgent, dst.UserAgent)
	dst.AcceptLanguage = firstNonEmpty(src.AcceptLanguage, dst.AcceptLanguage)
	dst.ViewportWidth = firstNonEmpty(src.ViewportWidth, dst.ViewportWidth)
	dst.ViewportHeight = firstNonEmpty(src.ViewportHeight, dst.ViewportHeight)
	dst.DevicePixelRatio = firstNonEmpty(src.DevicePixelRatio, dst.DevicePixelRatio)
}

func instagramConfigFromGraphQLRequest(ctx *rod.Hijack) (*InstagramConfig, error) {
	values, err := neturl.ParseQuery(ctx.Request.Body())
	if err != nil {
		return nil, fmt.Errorf("parse form body: %w", err)
	}

	config := &InstagramConfig{
		CSRFToken:        firstNonEmpty(ctx.Request.Header("x-csrftoken"), cookieValue(ctx.Request.URL(), ctx.Request.Header("cookie"), "csrftoken")),
		SessionID:        cookieValue(ctx.Request.URL(), ctx.Request.Header("cookie"), "sessionid"),
		UserID:           firstNonEmpty(cookieValue(ctx.Request.URL(), ctx.Request.Header("cookie"), "ds_user_id"), values.Get("__user")),
		Cookies:          ctx.Request.Header("cookie"),
		RequestID:        values.Get("__req"),
		Hash:             values.Get("__hs"),
		Timestamp:        values.Get("__spin_t"),
		Revision:         values.Get("__rev"),
		Session:          values.Get("__s"),
		HashSessionID:    values.Get("__hsi"),
		Dynamic:          values.Get("__dyn"),
		CSR:              values.Get("__csr"),
		HSDP:             values.Get("__hsdp"),
		HBLP:             values.Get("__hblp"),
		SJSP:             values.Get("__sjsp"),
		FbDtsg:           values.Get("fb_dtsg"),
		Jazoest:          values.Get("jazoest"),
		Lsd:              firstNonEmpty(values.Get("lsd"), ctx.Request.Header("x-fb-lsd")),
		SpinR:            values.Get("__spin_r"),
		LastTokenUpdate:  time.Now(),
		UserAgent:        ctx.Request.Header("user-agent"),
		AcceptLanguage:   ctx.Request.Header("accept-language"),
		ViewportWidth:    cookieValuePart(ctx.Request.URL(), ctx.Request.Header("cookie"), "wd", 0),
		ViewportHeight:   cookieValuePart(ctx.Request.URL(), ctx.Request.Header("cookie"), "wd", 1),
		DevicePixelRatio: values.Get("dpr"),
	}

	return config, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}

func cookieValue(rawURL *neturl.URL, cookieHeader string, name string) string {
	if rawURL == nil || cookieHeader == "" {
		return ""
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return ""
	}

	req := &http.Request{Header: http.Header{}}
	req.Header.Set("Cookie", cookieHeader)
	cookies := req.Cookies()
	jar.SetCookies(rawURL, cookies)

	for _, cookie := range jar.Cookies(rawURL) {
		if cookie.Name == name {
			return cookie.Value
		}
	}

	return ""
}

func cookieValuePart(rawURL *neturl.URL, cookieHeader string, name string, index int) string {
	value := cookieValue(rawURL, cookieHeader, name)
	if value == "" {
		return ""
	}

	parts := strings.Split(value, "x")
	if len(parts) <= index {
		return ""
	}

	return parts[index]
}
