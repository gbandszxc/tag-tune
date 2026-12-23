package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"os"

	"tagtune/internal/desktop"

	"github.com/egoist/mygo"
)

//go:embed mygo.json
var config []byte

func main() {
	if mygo.App.Version() == "" {
		var app struct{ Version string }
		if err := json.Unmarshal(config, &app); err != nil {
			log.Fatal(err)
		}
		mygo.App.SetVersion(app.Version)
	}
	if err := desktop.Run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
