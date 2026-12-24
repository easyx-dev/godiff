// Genicon renders resources/icon.svg to resources/icon.png, the app icon,
// with MyGo's own renderer.
//
//	go generate ./...          # or: go run ./tools/genicon
//
// The project root is found by walking up to go.mod, so the command works
// from any directory, as `go generate` runs it in the package's.
package main

import (
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/easyx-dev/godiff/tools/internal/project"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func main() {
	root := flag.String("root", "", "the project root (default: the nearest directory holding go.mod)")
	svgPath := flag.String("svg", "", "the icon's SVG (default: <root>/resources/icon.svg)")
	pngPath := flag.String("png", "", "where to write the PNG (default: <root>/internal/app/icon.png)")
	size := flag.Int("size", 1024, "the size of the PNG, in pixels")
	flag.Parse()

	dir, err := project.Root(*root)
	if err != nil {
		log.Fatal(err)
	}
	svg, out := orDefault(*svgPath, filepath.Join(dir, "resources", "icon.svg")),
		orDefault(*pngPath, filepath.Join(dir, "internal", "app", "icon.png"))

	data, err := os.ReadFile(svg)
	if err != nil {
		log.Fatal(err)
	}
	icon := ui.MustParseSVG(data)
	img := ui.Render(func() {
		c := ui.Current()
		c.Root().Style(s.Background(s.Transparent))
		ui.Image(icon).Style(s.Width(float32(*size)), s.Height(float32(*size)))
	}, *size, *size, 1)

	f, err := os.Create(out)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %s (%d×%d)\n", out, *size, *size)
}

func orDefault(v, def string) string {
	if v != "" {
		return v
	}
	return def
}
