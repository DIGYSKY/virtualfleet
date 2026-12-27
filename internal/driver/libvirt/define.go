package libvirt

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// metadataNamespace identifies VirtualFleet's marker in a domain (ADR-0008).
const metadataNamespace = "urn:virtualfleet:metadata:1"

type metadata struct {
	XMLName xml.Name `xml:"urn:virtualfleet:metadata:1 instance"`
	ID      string   `xml:"id,attr"`
	Group   string   `xml:"group,attr"`
	Image   string   `xml:"image,attr,omitempty"`
	// Autostart is "off" for a VM that libvirt must not start with the node.
	Autostart string `xml:"autostart,attr,omitempty"`
	// Reserved is the address that VirtualFleet asked the network to keep for the VM.
	Reserved string `xml:"reserved,attr,omitempty"`
	// Revision tells whether a running VM has the settings that it will start with.
	Revision string `xml:"revision,attr,omitempty"`
}

func newMetadata(m instance.Managed, spec instance.Spec) metadata {
	out := metadata{ID: m.Marker().ID, Group: m.Marker().Group, Image: spec.Image, Reserved: spec.ReservedIP, Revision: revision(spec)}
	if !spec.SelfStarts() {
		out.Autostart = "off"
	}
	return out
}

// revision sums up the settings that a VM reads when it starts.
func revision(spec instance.Spec) string {
	data, err := json.Marshal(instance.Startup(spec)) // sorted keys
	if err != nil {
		panic(err) // plain data
	}
	return digest(string(data))[:checksumChars]
}

// markerXML writes the marker with a prefix, which libvirt requires.
func (md metadata) markerXML() string {
	var b strings.Builder
	attribute := func(name, value string) {
		if value == "" {
			return
		}
		b.WriteString(" " + name + `="`)
		_ = xml.EscapeText(&b, []byte(value)) // a strings.Builder never fails
		b.WriteString(`"`)
	}
	b.WriteString("<virtualfleet:instance")
	attribute("xmlns:virtualfleet", metadataNamespace)
	attribute("id", md.ID)
	attribute("group", md.Group)
	attribute("image", md.Image)
	attribute("autostart", md.Autostart)
	attribute("reserved", md.Reserved)
	attribute("revision", md.Revision)
	b.WriteString("/>")
	return b.String()
}

// mark replaces the marker of a domain, and keeps what other programs wrote
// next to it.
func mark(domain *libvirtxml.Domain, md metadata) {
	if domain.Metadata == nil {
		domain.Metadata = &libvirtxml.DomainMetadata{}
	}
	text := domain.Metadata.XML
	decoder := xml.NewDecoder(strings.NewReader(text))
	for {
		begin := decoder.InputOffset()
		token, err := decoder.Token()
		if err != nil {
			break
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if decoder.Skip() != nil {
			break
		}
		if start.Name.Space == metadataNamespace && start.Name.Local == "instance" {
			text = text[:begin] + text[decoder.InputOffset():]
			break
		}
	}
	domain.Metadata.XML = text + md.markerXML()
}

// readMarker finds VirtualFleet's marker among the metadata of a domain, or nil.
func readMarker(domain *libvirtxml.Domain) *metadata {
	if domain.Metadata == nil {
		return nil
	}
	decoder := xml.NewDecoder(strings.NewReader(domain.Metadata.XML))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) || err != nil {
			return nil
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Space != metadataNamespace || start.Name.Local != "instance" {
			if decoder.Skip() != nil {
				return nil
			}
			continue
		}
		var found metadata
		if decoder.DecodeElement(&found, &start) != nil || found.ID == "" {
			return nil
		}
		return &found
	}
}

func networkOf(spec instance.Spec) string {
	if spec.Network == "" {
		return defaultNetwork
	}
	return spec.Network
}

// memoryBytes applies the units of libvirt, which reports KiB by default.
func memoryBytes(m *libvirtxml.DomainMemory) int64 {
	if m == nil {
		return 0
	}
	factor := int64(1 << 10)
	switch m.Unit {
	case "b", "bytes":
		factor = 1
	case "KB":
		factor = 1000
	case "M", "MiB":
		factor = 1 << 20
	case "MB":
		factor = 1000 * 1000
	case "G", "GiB":
		factor = 1 << 30
	case "GB":
		factor = 1000 * 1000 * 1000
	}
	return int64(m.Value) * factor //nolint:gosec // far below 2^63
}

func seconds(timestamp string) float64 {
	v, _ := strconv.ParseFloat(timestamp, 64)
	return v
}

func diskSource(disk libvirtxml.DomainDisk) string {
	switch s := disk.Source; {
	case s == nil:
		return ""
	case s.File != nil:
		return s.File.File
	case s.Block != nil:
		return s.Block.Dev
	case s.Volume != nil:
		return fmt.Sprintf("%s/%s", s.Volume.Pool, s.Volume.Volume)
	case s.Network != nil:
		return fmt.Sprintf("%s:%s", s.Network.Protocol, s.Network.Name)
	default:
		return ""
	}
}
