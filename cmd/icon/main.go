package main

import (
	"fastskills/internal/branding"
	"log"
	"os"
)

func main() {
	if err := os.MkdirAll("resources", 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("resources/icon.png", branding.Icon(1024, false), 0o644); err != nil {
		log.Fatal(err)
	}
}
