package main

import (
	"fmt"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/YUKIKEDA/askbox/internal/store"
	"os"
	"os/exec"
	"runtime/debug"
)

func doctor() {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "modernc.org/sqlite" {
				fmt.Println(dep.Path, dep.Version)
			}
		}
	}
	for _, tool := range []string{"git", "gh", "claude", "python", "node", "pdftoppm", "pdftotext"} {
		_, err := exec.LookPath(investigation.ToolPath(tool))
		status := "found"
		if err != nil {
			status = "missing"
		}
		fmt.Println(tool, status)
	}
	fmt.Printf("OCR available=%t, FFmpeg available=%t\n", store.OCRAvailable(), store.VideoAvailable())
	path := os.Getenv("COPILOT_CLI_PATH")
	if f, e := os.Stat(path); e == nil && f.Mode().IsRegular() {
		fmt.Println("COPILOT_CLI_PATH configured (runtime not started)")
	} else {
		fmt.Println("COPILOT_CLI_PATH missing")
	}
}
