package main

import "fmt"

var (
	appName      = "Instagram Comments Extractor"
	appVersion   = "0.1.0"
	buildCommit  = "dev"
	buildDate    = "unknown"
	buildChannel = "local"
)

func buildVersionString() string {
	return fmt.Sprintf("%s %s (%s, %s, %s)", appName, appVersion, buildCommit, buildDate, buildChannel)
}
