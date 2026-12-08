// Genassets turns the app icon into the macOS asset catalog: it writes the
// sizes of an .appiconset from resources/icon.png, then compiles them with
// Xcode's actool into Assets.car, which macOS prefers to the .icns mygo
// build makes. Commit the .appiconset and Assets.car, so a build without
// Xcode still ships them.
//
//	go run ./tools/genassets
//
// Without actool (no Xcode), the .appiconset is written and the catalog is
// skipped with a note; builds fall back to the .icns.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/image/draw"

	"github.com/easyx-dev/godiff/tools/internal/project"
)

// iconSizes are the macOS app icon's, by the name actool reads and the
// pixels it holds.
var iconSizes = []struct {
	name string
	size int
}{
	{"icon_16x16.png", 16},
	{"icon_16x16@2x.png", 32},
	{"icon_32x32.png", 32},
	{"icon_32x32@2x.png", 64},
	{"icon_128x128.png", 128},
	{"icon_128x128@2x.png", 256},
	{"icon_256x256.png", 256},
	{"icon_256x256@2x.png", 512},
	{"icon_512x512.png", 512},
	{"icon_512x512@2x.png", 1024},
}

// contents is the AppIcon.appiconset/Contents.json actool reads.
type contents struct {
	Images []contentsImage `json:"images"`
	Info   contentsInfo    `json:"info"`
}

type contentsImage struct {
	Idiom    string `json:"idiom"`
	Size     string `json:"size"`
	Scale    string `json:"scale"`
	Filename string `json:"filename"`
}

type contentsInfo struct {
	Version int    `json:"version"`
	Author  string `json:"author"`
}

func main() {
	root := flag.String("root", "", "the project root (default: the nearest directory holding go.mod)")
	flag.Parse()

	dir, err := project.Root(*root)
	if err != nil {
		log.Fatal(err)
	}
	iconDir := filepath.Join(dir, "icon")
	xcassets := filepath.Join(iconDir, "Assets.xcassets")
	setDir := filepath.Join(xcassets, "AppIcon.appiconset")

	icon, err := readPNG(filepath.Join(dir, "internal", "app", "icon.png"))
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(setDir, 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(xcassets, "Contents.json"), []byte("{\n  \"info\": {\n    \"author\": \"godiff\",\n    \"version\": 1\n  }\n}\n"), 0o644); err != nil {
		log.Fatal(err)
	}
	for _, s := range iconSizes {
		if err := writeSize(filepath.Join(setDir, s.name), icon, s.size); err != nil {
			log.Fatal(err)
		}
	}
	if err := writeContents(filepath.Join(setDir, "Contents.json")); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %s\n", setDir)

	if err := actool(xcassets, iconDir); err != nil {
		fmt.Printf("Assets.car not compiled: %v\n", err)
		fmt.Println("mygo build falls back to the .icns of resources/icon.png.")
		return
	}
	if _, err := os.Stat(filepath.Join(iconDir, "Assets.car")); err != nil {
		fmt.Println("actool wrote no Assets.car; mygo build falls back to the .icns of resources/icon.png.")
		return
	}
	fmt.Printf("wrote %s\n", filepath.Join(iconDir, "Assets.car"))
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

func writeSize(path string, src image.Image, size int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if size == src.Bounds().Dx() && size == src.Bounds().Dy() {
		return png.Encode(f, src)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return png.Encode(f, dst)
}

func writeContents(path string) error {
	var c contents
	for _, s := range iconSizes {
		points := s.size
		if twice(s.name) {
			points /= 2
		}
		c.Images = append(c.Images, contentsImage{
			Idiom: "mac", Size: fmt.Sprintf("%dx%d", points, points),
			Scale: scaleOf(s.name), Filename: s.name,
		})
	}
	c.Info = contentsInfo{Version: 1, Author: "godiff"}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func scaleOf(name string) string {
	if twice(name) {
		return "2x"
	}
	return "1x"
}

// twice reports whether name is a @2x size.
func twice(name string) bool {
	return len(name) >= 7 && name[len(name)-7:len(name)-4] == "@2x"
}

// actool compiles the asset catalog into Assets.car, which macOS prefers
// to the .icns. It needs Xcode.
func actool(xcassets, outDir string) error {
	xcrun, err := exec.LookPath("xcrun")
	if err != nil {
		return fmt.Errorf("xcrun not found")
	}
	partial, err := os.CreateTemp("", "actool-partial-*.plist")
	if err != nil {
		return err
	}
	partialPath := partial.Name()
	partial.Close()
	defer os.Remove(partialPath)

	cmd := exec.Command(xcrun, "actool", xcassets,
		"--compile", outDir,
		"--platform", "macosx",
		"--target-device", "mac",
		"--minimum-deployment-target", "12.0",
		"--app-icon", "AppIcon",
		"--output-partial-info-plist", partialPath,
	)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
