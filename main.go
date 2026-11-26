package main

import (
	"fastskills/internal/desktop"
	"log"
)

func main() {
	if err := desktop.Run(); err != nil {
		log.Fatal(err)
	}
}
