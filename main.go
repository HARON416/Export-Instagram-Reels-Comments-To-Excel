package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"instagram-comments-extractor/utils"
)

func main() {
	versionFlag := flag.Bool("version", false, "print build version and exit")
	postURLFlag := flag.String("url", "", "Instagram post or reel URL")
	flag.Parse()

	if *versionFlag {
		fmt.Println(buildVersionString())
		return
	}

	postURL := strings.TrimSpace(*postURLFlag)
	if postURL == "" {
		reader := bufio.NewReader(os.Stdin)
		fmt.Print("Enter Instagram post URL to scrape comments from: ")
		value, err := reader.ReadString('\n')
		if err != nil {
			panic(err)
		}
		postURL = strings.TrimSpace(value)
	}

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
