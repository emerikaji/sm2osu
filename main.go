package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/emerikaji/sm2osu/osu"
	"github.com/emerikaji/sm2osu/simfile"
)

func convertFile(path string) error {
	sim, err := simfile.ParseFile(path)
	if err != nil {
		return err
	}
	return osu.SaveSimfile(sim)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: sm2osu <file.sm | file.ssc | songs_folder> [...]")
		os.Exit(1)
	}

	for _, target := range os.Args[1:] {
		info, err := os.Stat(target)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error accessing %s: %v\n", target, err)
			continue
		}

		if !info.IsDir() {
			if err := convertFile(target); err != nil {
				fmt.Fprintf(os.Stderr, "Failed converting %s: %v\n", target, err)
			}
			continue
		}

		_ = filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			switch ext {
			case ".ssc":
				if err := convertFile(p); err != nil {
					fmt.Fprintf(os.Stderr, "Failed converting %s: %v\n", p, err)
				}
			case ".sm":
				sscSibling := strings.TrimSuffix(p, filepath.Ext(p)) + ".ssc"
				if _, statErr := os.Stat(sscSibling); statErr != nil {
					if err := convertFile(p); err != nil {
						fmt.Fprintf(os.Stderr, "Failed converting %s: %v\n", p, err)
					}
				}
			}
			return nil
		})
	}
}
