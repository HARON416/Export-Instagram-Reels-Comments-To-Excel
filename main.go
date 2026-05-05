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

	config, err := utils.HijackInstagramConfig(page)
	if err != nil {
		panic(err)
	}

	page.MustClose()
	browser.MustClose()

	if _, _, err := utils.ExtractInstagramComments(postURL, config); err != nil {
		panic(err)
	}
}
