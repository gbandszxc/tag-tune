package main

import (
	"log"
	"os"

	"tagtune/internal/desktop"
)

func main() {
	if err := desktop.Run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
