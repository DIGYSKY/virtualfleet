package docker

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// labelVersionFiles marks the volumes that have the files of a version. They belong to no
	// instance: several can read one.
	labelVersionFiles = "virtualfleet.files"
	filesMount        = "/virtualfleet-files"
)

// Download implements driver.Builder.
func (d *Driver) Download(ctx context.Context, image string, always bool) error {
	policy := ""
	if always {
		policy = "always"
	}
	return d.pull(ctx, image, policy)
}

// WriteFiles implements driver.Builder. Docker gives no way to write into a volume
// but through a container, which never runs.
func (d *Driver) WriteFiles(ctx context.Context, volume, image string, files []instance.File) error {
	if err := d.DeleteFiles(ctx, volume); err != nil { // left by a crash
		return err
	}
	return d.writeVolume(ctx, volume, image, map[string]string{labelVersionFiles: "true"}, files)
}

// writeVolume makes a volume with files. The container that writes them has its name.
func (d *Driver) writeVolume(ctx context.Context, volume, image string, labels map[string]string, files []instance.File) error {
	if _, err := d.api.VolumeCreate(ctx, client.VolumeCreateOptions{Name: volume, Labels: labels}); err != nil {
		return translate(err)
	}
	b := newBlueprint()
	b.config.Image, b.config.Cmd, b.config.Labels = image, []string{"true"}, labels
	b.host.NetworkMode = "none"
	b.host.Mounts = []mount.Mount{{
		Type: mount.TypeVolume, Source: volume, Target: filesMount, VolumeOptions: &mount.VolumeOptions{NoCopy: true},
	}}
	writer, err := d.create(ctx, volume, b)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
		defer cancel()
		_ = d.discard(ctx, writer)
	}()
	from, to := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := archive(to, files)
		_ = to.CloseWithError(err)
		written <- err
	}()
	_, err = d.api.CopyToContainer(ctx, writer, client.CopyToContainerOptions{DestinationPath: filesMount, Content: from, CopyUIDGID: true})
	_ = from.CloseWithError(errors.New("nobody reads any more"))
	if failed := <-written; err == nil {
		err = failed
	}
	return translate(err)
}

// archive writes files as Docker wants them. The links of a directory stay links:
// only a container will follow them.
func archive(to io.Writer, files []instance.File) error {
	out := tar.NewWriter(to)
	made := map[string]bool{".": true}
	parents := func(name string) error {
		var missing []string
		for dir := path.Dir(name); !made[dir]; dir = path.Dir(dir) {
			missing, made[dir] = append(missing, dir), true
		}
		for i := len(missing) - 1; i >= 0; i-- {
			if err := out.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: missing[i] + "/", Mode: 0o755}); err != nil {
				return err
			}
		}
		return nil
	}
	copyFile := func(header *tar.Header, from string) error {
		file, err := os.Open(from) //nolint:gosec // the caller checked where it is
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		if err := out.WriteHeader(header); err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(file, header.Size))
		return err
	}
	for _, f := range files {
		if err := parents(f.Path); err != nil {
			return err
		}
		if f.From == "" {
			err := out.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: f.Path, Size: int64(len(f.Text)), Mode: f.Mode, Uid: f.UID, Gid: f.GID})
			if err == nil {
				_, err = io.WriteString(out, f.Text)
			}
			if err != nil {
				return err
			}
			continue
		}
		err := filepath.WalkDir(f.From, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rest, err := filepath.Rel(f.From, name)
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == ".git" {
				return fs.SkipDir
			}
			target := path.Join(f.Path, filepath.ToSlash(rest))
			// The repository says nothing of who may read: everyone, as in a clone.
			header := &tar.Header{Name: target, Mode: 0o644, Uid: f.UID, Gid: f.GID}
			if info.Mode()&0o100 != 0 {
				header.Mode = 0o755
			}
			if f.Mode != 0 {
				header.Mode = f.Mode
			}
			switch {
			case d.IsDir():
				if made[target] {
					return nil
				}
				made[target] = true
				header.Typeflag, header.Name, header.Mode = tar.TypeDir, target+"/", 0o755
				return out.WriteHeader(header)
			case info.Mode()&fs.ModeSymlink != 0:
				link, err := os.Readlink(name)
				if err != nil {
					return err
				}
				header.Typeflag, header.Linkname = tar.TypeSymlink, link
				return out.WriteHeader(header)
			case info.Mode().IsRegular():
				header.Typeflag, header.Size = tar.TypeReg, info.Size()
				return copyFile(header, name)
			default:
				return nil
			}
		})
		if err != nil {
			return err
		}
	}
	return out.Close()
}

// FileVolumes implements driver.Builder.
func (d *Driver) FileVolumes(ctx context.Context) ([]string, error) {
	list, err := d.api.VolumeList(ctx, client.VolumeListOptions{Filters: client.Filters{}.Add("label", labelVersionFiles+"=true")})
	if err != nil {
		return nil, translate(err)
	}
	var out []string
	for _, v := range list.Items {
		if v.Labels[labelVersionFiles] == "true" { // do not rely on the filter alone
			out = append(out, v.Name)
		}
	}
	return out, nil
}

// DeleteFiles implements driver.Builder. The label is what gives the right to
// delete (ADR-0008).
func (d *Driver) DeleteFiles(ctx context.Context, volume string) error {
	return d.deleteVolume(ctx, volume, labelVersionFiles, "true")
}

// deleteVolume deletes what writeVolume made with a label.
func (d *Driver) deleteVolume(ctx context.Context, volume, label, value string) error {
	found, err := d.api.VolumeInspect(ctx, volume, client.VolumeInspectOptions{})
	if errdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return translate(err)
	}
	if found.Volume.Labels[label] != value {
		return instance.Errorf(instance.CodeReadOnly, "docker already has a volume named %q, which VirtualFleet did not make", volume)
	}
	writer, err := d.api.ContainerInspect(ctx, volume, client.ContainerInspectOptions{})
	if err == nil && writer.Container.Config != nil && writer.Container.Config.Labels[label] == value { // left by a crash
		if err := d.discard(ctx, writer.Container.ID); err != nil {
			return err
		}
	}
	_, err = d.api.VolumeRemove(ctx, volume, client.VolumeRemoveOptions{})
	if errdefs.IsNotFound(err) {
		return nil
	}
	return translate(err)
}
