package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // some logos are photographs
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxVector = 40 << 10 // bytes: a larger drawing hides a picture
	side      = 96       // pixels: the interface shows 40 of them
)

// logoStore copies the logos that the interface serves itself.
type logoStore struct {
	icons      string // of Dashboard Icons, empty for none
	blueprints string
	out        string
	known      map[string]string
}

var squeeze = regexp.MustCompile(`[^a-z0-9]+`)

func key(name string) string { return squeeze.ReplaceAllString(strings.ToLower(name), "") }

// find copies the logo of an app: the one of Dashboard Icons, or else the one that came
// with it. It gives no name when none can be used.
func (s *logoStore) find(b blueprint) (string, error) {
	if s.known == nil {
		s.known = map[string]string{}
		if s.icons != "" {
			list, err := os.ReadDir(filepath.Join(s.icons, "svg"))
			if err != nil {
				return "", err
			}
			for _, entry := range list {
				s.known[key(base(entry.Name()))] = filepath.Join(s.icons, "svg", entry.Name())
			}
		}
	}
	files := []string{s.known[key(b.id)], s.known[key(b.meta.Name)]}
	if b.meta.Logo != "" && filepath.IsLocal(b.meta.Logo) {
		files = append(files, filepath.Join(s.blueprints, b.id, b.meta.Logo))
	}
	for _, file := range files {
		if file == "" {
			continue
		}
		if name, err := s.copy(file, slug(b.id)); err != nil || name != "" {
			return name, err
		}
	}
	return "", nil
}

// handmade are the logos of the apps that are tried by hand and of the systems of the VMs, by
// the name of Dashboard Icons.
var handmade = map[string]string{
	"postgresql": "postgresql", "mariadb": "mariadb", "valkey": "valkey", "garage": "garage", "nextcloud": "nextcloud", "gitea": "gitea",
	"vaultwarden": "vaultwarden", "uptime-kuma": "uptime-kuma", "wordpress": "wordpress", "n8n": "n8n", "immich": "immich",
	"paperless-ngx": "paperless-ngx", "jellyfin": "jellyfin", "umami": "umami", "grafana": "grafana", "metabase": "metabase",
	"meilisearch": "meilisearch", "authentik": "authentik", "stirling-pdf": "stirling-pdf", "rabbitmq": "rabbitmq",
	"os-debian": "debian-linux", "os-ubuntu": "ubuntu-linux", "os-fedora": "fedora", "os-almalinux": "alma-linux", "os-rocky": "rocky-linux",
	"os-alpine": "alpine-linux", "os-arch": "arch-linux", "os-opensuse": "opensuse", "os-centos": "centos",
}

func (s *logoStore) copyHandmade() error {
	if s.icons == "" {
		return nil
	}
	for name, icon := range handmade {
		made, err := s.copy(filepath.Join(s.icons, "svg", icon+".svg"), name)
		if err != nil {
			return err
		}
		if made == "" {
			return fmt.Errorf("the logo of %s cannot be used", name)
		}
	}
	return nil
}

func (s *logoStore) copy(file, name string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", nil //nolint:nilerr // the template names a file that it does not have
	}
	name += ".png"
	if strings.EqualFold(filepath.Ext(file), ".svg") {
		if !harmless(data) {
			return "", nil
		}
		name = strings.TrimSuffix(name, ".png") + ".svg"
	} else if data, err = shrink(data); err != nil {
		return "", nil //nolint:nilerr // not a picture that Go reads
	}
	if err := os.MkdirAll(s.out, 0o755); err != nil {
		return "", err
	}
	return name, os.WriteFile(filepath.Join(s.out, name), data, 0o644)
}

// active is what a drawing has no reason to hold: a script, or something from elsewhere.
var active = regexp.MustCompile(`(?i)<script|<foreignObject|<iframe|\son[a-z]+\s*=|javascript:|<!ENTITY|href\s*=\s*["'](https?:|//)|url\(\s*["']?(https?:|//)|@import`)

func harmless(data []byte) bool {
	return len(data) <= maxVector && bytes.Contains(data, []byte("<svg")) && !active.Match(data)
}

// shrink makes a picture small enough for a card.
func shrink(data []byte) ([]byte, error) {
	from, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := from.Bounds().Dx(), from.Bounds().Dy()
	scale := min(1, float64(side)/float64(max(w, h)))
	to := image.NewNRGBA(image.Rect(0, 0, max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))))
	for y := range to.Rect.Dy() {
		for x := range to.Rect.Dx() {
			// The average of the pixels that this one stands for.
			x0, x1 := x*w/to.Rect.Dx(), max(x*w/to.Rect.Dx()+1, (x+1)*w/to.Rect.Dx())
			y0, y1 := y*h/to.Rect.Dy(), max(y*h/to.Rect.Dy()+1, (y+1)*h/to.Rect.Dy())
			var r, g, b, a, n uint64
			for j := y0; j < y1; j++ {
				for i := x0; i < x1; i++ {
					cr, cg, cb, ca := from.At(from.Bounds().Min.X+i, from.Bounds().Min.Y+j).RGBA()
					r, g, b, a, n = r+uint64(cr), g+uint64(cg), b+uint64(cb), a+uint64(ca), n+1
				}
			}
			to.Set(x, y, color.RGBA64{R: uint16(r / n), G: uint16(g / n), B: uint16(b / n), A: uint16(a / n)})
		}
	}
	var out bytes.Buffer
	err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, to)
	return out.Bytes(), err
}
