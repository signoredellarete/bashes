// Generate a Go linker resource object for the Windows editor.
package main

import (
	"log"
	"os"

	"github.com/tc-hib/winres"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "amd64" && os.Args[1] != "arm64") {
		log.Fatal("usage: go run . amd64|arm64")
	}
	arch := os.Args[1]
	src, err := os.Open("editor.ico")
	check(err)
	icon, err := winres.LoadICO(src)
	check(err)
	check(src.Close())
	var resources winres.ResourceSet
	check(resources.SetIcon(winres.ID(3), icon))
	dst, err := os.Create("../../editor/cmd/editor/icon_windows_" + arch + ".syso")
	check(err)
	check(resources.WriteObject(dst, winres.Arch(arch)))
	check(dst.Close())
}
