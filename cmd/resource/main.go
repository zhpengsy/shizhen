// Command resource renders the viewfinder logo and embeds Windows metadata.
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
	"golang.org/x/image/draw"

	"jietuluping/internal/release"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func iconImage() image.Image {
	const size = 1024
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for j := range size {
		for i := range size {
			x, y := (float64(i)+.5)/size, (float64(j)+.5)/size
			dx, dy := math.Abs(x-.5), math.Abs(y-.5)
			if math.Hypot(max(dx-.255, 0), max(dy-.255, 0)) > .245 {
				continue
			}
			t := .32*x + .68*y
			c := color.RGBA{uint8(29 + 43*t), uint8(157 - 87*t), uint8(255 - 19*t), 255}
			// Four open corners with round tips and a shutter disk.
			border := math.Hypot(max(dx-.181, 0), max(dy-.181, 0))
			if math.Hypot(dx, dy) < .129 ||
				(border >= .06 && border <= .143 && min(dx, dy) > .123) ||
				math.Hypot(dx-.123, dy-.2825) < .0415 || math.Hypot(dy-.123, dx-.2825) < .0415 {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.SetRGBA(i, j, c)
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, 256, 256))
	draw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out
}

func main() {
	logo := iconImage()
	f, err := os.Create("assets/icon.png")
	check(err)
	check(png.Encode(f, logo))
	check(f.Close())
	rs := winres.ResourceSet{}
	icon, err := winres.NewIconFromResizedImage(logo, []int{256, 128, 64, 48, 32, 24, 20, 16})
	check(err)
	check(rs.SetIcon(winres.ID(1), icon))
	rs.SetManifest(winres.AppManifest{
		DPIAwareness: winres.DPIPerMonitorV2, UseCommonControlsV6: true, LongPathAware: true,
		Description: release.Name + " · 截图与录屏",
	})
	vi := version.Info{}
	check(vi.Set(0x804, version.ProductName, release.Name))
	check(vi.Set(0x804, version.FileDescription, release.Name+" · 截图与录屏"))
	check(vi.Set(0x804, version.OriginalFilename, release.Name+"-原生版.exe"))
	vi.SetFileVersion(release.Version)
	vi.SetProductVersion(release.Version)
	rs.SetVersionInfo(vi)
	out, err := os.Create("resources_windows_amd64.syso")
	check(err)
	check(rs.WriteObject(out, winres.ArchAMD64))
	check(out.Close())
}
