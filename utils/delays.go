// package utils

// import (
// 	"math/rand/v2"
// 	"time"
// )

// // HumanDelay creates a realistic human delay with random variation
// func HumanDelay() {
// 	// Base delay between 300-700ms
// 	baseDelay := time.Duration(rand.IntN(400)+300) * time.Millisecond
// 	// Add random jitter of 0-200ms
// 	jitter := time.Duration(rand.IntN(200)) * time.Millisecond
// 	time.Sleep(baseDelay + jitter)
// }

// // NetworkDelay simulates realistic network request delays
// func NetworkDelay() {
// 	// Network retry delay: 800-1800ms
// 	delay := time.Duration(rand.IntN(1000)+800) * time.Millisecond
// 	time.Sleep(delay)
// }

// // APIDelay simulates realistic API request delays
// func APIDelay() {
// 	// API pacing delay: 250-700ms
// 	delay := time.Duration(rand.IntN(450)+250) * time.Millisecond
// 	time.Sleep(delay)
// }

// // PageLoadDelay simulates realistic page loading wait
// func PageLoadDelay() {
// 	// Page load delay: 600-1400ms
// 	delay := time.Duration(rand.IntN(800)+600) * time.Millisecond
// 	time.Sleep(delay)
// }

// // ProcessingDelay simulates realistic data processing time
// func ProcessingDelay() {
// 	// Processing delay: 150-450ms
// 	delay := time.Duration(rand.IntN(300)+150) * time.Millisecond
// 	time.Sleep(delay)
// }

// // ThinkingDelay simulates human thinking/reading time
// func ThinkingDelay() {
// 	// Thinking delay: 300-900ms
// 	delay := time.Duration(rand.IntN(600)+300) * time.Millisecond
// 	time.Sleep(delay)
// }

// // RandomDelay creates a random delay within a specified range
// func RandomDelay(minMs, maxMs int) {
// 	if minMs > maxMs {
// 		minMs, maxMs = maxMs, minMs
// 	}
// 	if minMs == maxMs {
// 		time.Sleep(time.Duration(minMs) * time.Millisecond)
// 		return
// 	}
// 	delay := time.Duration(rand.IntN(maxMs-minMs)+minMs) * time.Millisecond
// 	time.Sleep(delay)
// }

// // GetRandomDelay returns a random delay duration in milliseconds
// func GetRandomDelay(minMs, maxMs int) time.Duration {
// 	if minMs > maxMs {
// 		minMs, maxMs = maxMs, minMs
// 	}
// 	if minMs == maxMs {
// 		return time.Duration(minMs) * time.Millisecond
// 	}
// 	return time.Duration(rand.IntN(maxMs-minMs)+minMs) * time.Millisecond
// }

// // BatchDelay simulates realistic delays between batch operations
// func BatchDelay() {
// 	// Batch delay: 500-1200ms
// 	delay := time.Duration(rand.IntN(700)+500) * time.Millisecond
// 	time.Sleep(delay)
// }

// // DepthBasedDelay creates delays that increase with nesting depth
// // This helps avoid rate limiting for deeply nested replies
// func DepthBasedDelay(depth int) {
// 	// Base delay: 400-900ms
// 	baseDelay := time.Duration(rand.IntN(500)+400) * time.Millisecond

// 	// Add depth multiplier: 150ms per level (max 5 levels = 750ms extra)
// 	depthMultiplier := time.Duration(min(depth*150, 750)) * time.Millisecond

// 	// Add random jitter
// 	jitter := time.Duration(rand.IntN(200)) * time.Millisecond

// 	totalDelay := baseDelay + depthMultiplier + jitter
// 	time.Sleep(totalDelay)
// }

// // RetryDelay implements exponential backoff for retry scenarios
// // retryCount: 0 = first retry, 1 = second retry, etc.
// func RetryDelay(retryCount int) {
// 	// Base delay: 800-1600ms
// 	baseDelay := time.Duration(rand.IntN(800)+800) * time.Millisecond

// 	// Exponential backoff: 2^retryCount seconds (capped at 30 seconds)
// 	exponentialDelay := time.Duration(min(1<<retryCount, 30)) * time.Second

// 	// Add random jitter to avoid thundering herd
// 	jitter := time.Duration(rand.IntN(1000)) * time.Millisecond

// 	totalDelay := baseDelay + exponentialDelay + jitter
// 	time.Sleep(totalDelay)
// }

// // RateLimitDelay handles 429 (Too Many Requests) responses
// func RateLimitDelay() {
// 	// Longer delay for rate limiting: 8-18 seconds
// 	baseDelay := time.Duration(rand.IntN(10000)+8000) * time.Millisecond

// 	// Add extra jitter for rate limit scenarios
// 	jitter := time.Duration(rand.IntN(2000)) * time.Millisecond

// 	totalDelay := baseDelay + jitter
// 	time.Sleep(totalDelay)
// }

// // TimeAwareDelay adjusts delays based on time of day
// // Longer delays during peak hours (9-17 UTC) to avoid detection
// func TimeAwareDelay() {
// 	now := time.Now().UTC()
// 	hour := now.Hour()

// 	// Base delay: 350-900ms
// 	baseDelay := time.Duration(rand.IntN(550)+350) * time.Millisecond

// 	// Peak hours multiplier (9 AM - 5 PM UTC)
// 	var peakMultiplier time.Duration
// 	if hour >= 9 && hour <= 17 {
// 		// Peak hours: add 250-600ms extra
// 		peakMultiplier = time.Duration(rand.IntN(350)+250) * time.Millisecond
// 	}

// 	// Add random jitter
// 	jitter := time.Duration(rand.IntN(200)) * time.Millisecond

// 	totalDelay := baseDelay + peakMultiplier + jitter
// 	time.Sleep(totalDelay)
// }

// // SmartDelay combines multiple delay strategies for optimal behavior
// // depth: nesting depth (0 for main comments, 1+ for replies)
// // retryCount: number of retries attempted (0 for first attempt)
// // isRateLimited: whether we received a 429 response
// func SmartDelay(depth int, retryCount int, isRateLimited bool) {
// 	if isRateLimited {
// 		RateLimitDelay()
// 		return
// 	}

// 	if retryCount > 0 {
// 		RetryDelay(retryCount)
// 		return
// 	}

// 	if depth > 0 {
// 		DepthBasedDelay(depth)
// 		return
// 	}

// 	// Default to time-aware delay for main operations
// 	TimeAwareDelay()
// }

// // min returns the minimum of two integers
// func min(a, b int) int {
// 	if a < b {
// 		return a
// 	}
// 	return b
// }

package utils

import (
	"math/rand/v2"
	"time"
)

// HumanDelay creates a realistic human delay with random variation
func HumanDelay() {
	// Base delay between 1.5-3 seconds
	baseDelay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond
	// Add random jitter of 0-500ms
	jitter := time.Duration(rand.IntN(500)) * time.Millisecond
	time.Sleep(baseDelay + jitter)
}

// NetworkDelay simulates realistic network request delays
func NetworkDelay() {
	// Network delay: 1.5-3 seconds
	delay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond
	time.Sleep(delay)
}

// APIDelay simulates realistic API request delays
func APIDelay() {
	// API delay: 1.5-3 seconds
	delay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond
	time.Sleep(delay)
}

// PageLoadDelay simulates realistic page loading wait
func PageLoadDelay() {
	// Page load delay: 1.5-3 seconds
	delay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond
	time.Sleep(delay)
}

// ProcessingDelay simulates realistic data processing time
func ProcessingDelay() {
	// Processing delay: 1.5-3 seconds
	delay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond
	time.Sleep(delay)
}

// ThinkingDelay simulates human thinking/reading time
func ThinkingDelay() {
	// Thinking delay: 1.5-3 seconds
	delay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond
	time.Sleep(delay)
}

// RandomDelay creates a random delay within a specified range
func RandomDelay(minMs, maxMs int) {
	if minMs > maxMs {
		minMs, maxMs = maxMs, minMs
	}
	delay := time.Duration(rand.IntN(maxMs-minMs)+minMs) * time.Millisecond
	time.Sleep(delay)
}

// GetRandomDelay returns a random delay duration in milliseconds
func GetRandomDelay(minMs, maxMs int) time.Duration {
	if minMs > maxMs {
		minMs, maxMs = maxMs, minMs
	}
	return time.Duration(rand.IntN(maxMs-minMs)+minMs) * time.Millisecond
}

// BatchDelay simulates realistic delays between batch operations
func BatchDelay() {
	// Batch delay: 1.5-3 seconds
	delay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond
	time.Sleep(delay)
}

// DepthBasedDelay creates delays that increase with nesting depth
// This helps avoid rate limiting for deeply nested replies
func DepthBasedDelay(depth int) {
	// Base delay: 1.5-3 seconds
	baseDelay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond

	// Add depth multiplier: 500ms per level (max 5 levels = 2.5s extra)
	depthMultiplier := time.Duration(min(depth*500, 2500)) * time.Millisecond

	// Add random jitter
	jitter := time.Duration(rand.IntN(500)) * time.Millisecond

	totalDelay := baseDelay + depthMultiplier + jitter
	time.Sleep(totalDelay)
}

// RetryDelay implements exponential backoff for retry scenarios
// retryCount: 0 = first retry, 1 = second retry, etc.
func RetryDelay(retryCount int) {
	// Base delay: 1-2 seconds
	baseDelay := time.Duration(rand.IntN(1000)+1000) * time.Millisecond

	// Exponential backoff: 2^retryCount seconds (capped at 30 seconds)
	exponentialDelay := time.Duration(min(1<<retryCount, 30)) * time.Second

	// Add random jitter to avoid thundering herd
	jitter := time.Duration(rand.IntN(1000)) * time.Millisecond

	totalDelay := baseDelay + exponentialDelay + jitter
	time.Sleep(totalDelay)
}

// RateLimitDelay handles 429 (Too Many Requests) responses
func RateLimitDelay() {
	// Longer delay for rate limiting: 5-15 seconds
	baseDelay := time.Duration(rand.IntN(10000)+5000) * time.Millisecond

	// Add extra jitter for rate limit scenarios
	jitter := time.Duration(rand.IntN(2000)) * time.Millisecond

	totalDelay := baseDelay + jitter
	time.Sleep(totalDelay)
}

// TimeAwareDelay adjusts delays based on time of day
// Longer delays during peak hours (9-17 UTC) to avoid detection
func TimeAwareDelay() {
	now := time.Now().UTC()
	hour := now.Hour()

	// Base delay: 1.5-3 seconds
	baseDelay := time.Duration(rand.IntN(1500)+1500) * time.Millisecond

	// Peak hours multiplier (9 AM - 5 PM UTC)
	var peakMultiplier time.Duration
	if hour >= 9 && hour <= 17 {
		// Peak hours: add 1-2 seconds extra
		peakMultiplier = time.Duration(rand.IntN(1000)+1000) * time.Millisecond
	}

	// Add random jitter
	jitter := time.Duration(rand.IntN(500)) * time.Millisecond

	totalDelay := baseDelay + peakMultiplier + jitter
	time.Sleep(totalDelay)
}

// SmartDelay combines multiple delay strategies for optimal behavior
// depth: nesting depth (0 for main comments, 1+ for replies)
// retryCount: number of retries attempted (0 for first attempt)
// isRateLimited: whether we received a 429 response
func SmartDelay(depth int, retryCount int, isRateLimited bool) {
	if isRateLimited {
		RateLimitDelay()
		return
	}

	if retryCount > 0 {
		RetryDelay(retryCount)
		return
	}

	if depth > 0 {
		DepthBasedDelay(depth)
		return
	}

	// Default to time-aware delay for main operations
	TimeAwareDelay()
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
