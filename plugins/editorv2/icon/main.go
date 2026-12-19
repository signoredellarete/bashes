// Generate the embedded editor icon and Windows linker resources.
package main

import (
	"image/png"
	"log"
	"os"

	"github.com/nfnt/resize"
	"github.com/tc-hib/winres"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: go run . platform architecture")
	}
	platform, arch := os.Args[1], os.Args[2]
	src, err := os.Open("../../../icons/remote-editor.png")
	check(err)
	img, err := png.Decode(src)
	check(err)
	check(src.Close())
	if platform == "linux" {
		img = resize.Resize(256, 256, img, resize.Lanczos3)
	}
	out, err := os.Create("../../editor/cmd/editor/editor.png")
	check(err)
	check(png.Encode(out, img))
	check(out.Close())
	if platform != "windows" {
		return
	}
	if arch != "amd64" && arch != "arm64" {
		log.Fatal("unsupported Windows architecture")
	}
	icon, err := winres.NewIconFromResizedImage(img, []int{256, 128, 64, 48, 32, 24, 16})
	check(err)
	var resources winres.ResourceSet
	check(resources.SetIcon(winres.ID(3), icon))
	dst, err := os.Create("../../editor/cmd/editor/icon_windows_" + arch + ".syso")
	check(err)
	check(resources.WriteObject(dst, winres.Arch(arch)))
	check(dst.Close())
}
