package main

import (
	"flag"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata"

	"fyne.io/fyne/v2"

	"github.com/TrabalhoClimaLP/RepoClima/internal/config"
	"github.com/TrabalhoClimaLP/RepoClima/internal/ui"
)

func main() {
	capture := flag.String("capture", "", "salvar captura da janela em PNG e encerrar (verificação visual)")
	flag.Parse()
	dataDir, err := config.DataDir()
	if err != nil {
		fail(err)
	}
	cacheDir, err := config.CacheDir()
	if err != nil {
		fail(err)
	}
	options := ui.Options{DataDir: dataDir, CacheDir: cacheDir}
	if *capture != "" {
		options.Ready = func(window fyne.Window) {
			time.AfterFunc(4*time.Second, func() {
				fyne.Do(func() {
					if err := os.MkdirAll(filepath.Dir(*capture), 0755); err != nil {
						fmt.Fprintln(os.Stderr, err)
						window.Close()
						return
					}
					file, err := os.Create(*capture)
					if err == nil {
						err = png.Encode(file, window.Canvas().Capture())
						closeErr := file.Close()
						if err == nil {
							err = closeErr
						}
					}
					if err != nil {
						fmt.Fprintln(os.Stderr, err)
					} else {
						fmt.Println("Captura salva em", *capture)
					}
					window.Close()
				})
			})
		}
	}
	if err := ui.Run(options); err != nil {
		fail(err)
	}
}

func fail(err error) { fmt.Fprintln(os.Stderr, "RepoClima:", err); os.Exit(1) }
