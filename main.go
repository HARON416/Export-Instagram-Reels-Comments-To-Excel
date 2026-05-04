package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"instagram-comments-extractor/utils"
)

func main() {
	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Enter Instagram post URL to scrape comments from: ")
	postURL, err := reader.ReadString('\n')
	if err != nil {
		panic(err)
	}
	postURL = strings.TrimSpace(postURL)
	if postURL == "" {
		panic("instagram post URL is required")
	}

	browser, page := utils.Login()
	defer browser.MustClose()
	defer page.MustClose()

	config, err := utils.HijackInitialCommentsRequest(page)
	if err != nil {
		panic(err)
	}

	fmt.Println("✅ Successfully hijacked initial comments request and extracted configuration.")
	fmt.Println(config)

	os.Exit(0)

	if _, _, err := utils.ExtractInstagramCommentsWithConfig(postURL, config); err != nil {
		panic(err)
	}
}
