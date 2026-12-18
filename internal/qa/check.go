package qa

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Check runs the headless batch: vet, tests, both desktop builds, and with
// native also the windowed acceptance on this machine.
func Check(root string, native bool) error {
	scratch, err := os.MkdirTemp("", "mdx-qa-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	snapshots := filepath.Join(scratch, "screenshots")
	if err := os.MkdirAll(snapshots, 0o755); err != nil {
		return err
	}
	env := checkEnv()
	if err := runIn(root, env, nil, "git", "diff", "--check"); err != nil {
		return err
	}
	if err := checkFormat(root); err != nil {
		return err
	}
	if err := runIn(root, env, nil, "go", "vet", "./..."); err != nil {
		return err
	}
	if err := runIn(root, env, nil, "go", "tool", "mygo", "vet", "."); err != nil {
		return err
	}
	if err := runIn(root, env, nil, "go", "tool", "mygo", "migrate-ui", "."); err != nil {
		return err
	}
	if err := runIn(root, env, map[string]string{"MDX_SNAPSHOT_DIR": snapshots}, "go", "test", "./...", "-count=1"); err != nil {
		return err
	}
	for _, target := range [][2]string{{"windows", "amd64"}, {"darwin", "arm64"}} {
		if err := runIn(root, env, map[string]string{"GOOS": target[0], "GOARCH": target[1]}, "go", "build", "./..."); err != nil {
			return err
		}
	}
	if native {
		if err := NativeAcceptance(root, scratch, snapshots, env); err != nil {
			return err
		}
		if err := InstallerAcceptance(root, scratch, env); err != nil {
			return err
		}
	}
	return publishEvidence(root, snapshots, native)
}

// checkFormat fails when any Go file is not gofmt-clean.
func checkFormat(root string) error {
	cmd := exec.Command("gofmt", "-l", ".")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	if text := strings.TrimSpace(string(out)); text != "" {
		return fmt.Errorf("gofmt needs:\n%s", text)
	}
	return nil
}

// checkEnv is the batch environment: no cross target, no cgo.
func checkEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if name == "GOOS" || name == "GOARCH" {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "CGO_ENABLED=0")
}

// withEnv replaces or appends variables in a copy of env.
func withEnv(env []string, extra map[string]string) []string {
	out := make([]string, 0, len(env)+len(extra))
	done := map[string]bool{}
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if value, ok := extra[name]; ok {
			if !done[name] {
				out = append(out, name+"="+value)
				done[name] = true
			}
			continue
		}
		out = append(out, entry)
	}
	for name, value := range extra {
		if !done[name] {
			out = append(out, name+"="+value)
		}
	}
	return out
}

// runIn prints and runs one command, streaming its output.
func runIn(dir string, env []string, extra map[string]string, name string, args ...string) error {
	fmt.Println(strings.Join(append([]string{name}, args...), " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = withEnv(env, extra)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

var evidenceName = regexp.MustCompile(`^[a-z0-9-]+\.png$`)

type evidence struct {
	Width  uint32 `json:"width"`
	Height uint32 `json:"height"`
	SHA256 string `json:"sha256"`
}

type evidenceManifest struct {
	Version     string              `json:"version"`
	Native      bool                `json:"native"`
	Screenshots map[string]evidence `json:"screenshots"`
}

// publishEvidence replaces dist/qa/desktop with the screenshots of this run.
func publishEvidence(root, snapshots string, native bool) error {
	target := filepath.Join(root, "dist", "qa", "desktop")
	resolved, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return err
	}
	if filepath.Join(resolved, "desktop") != target {
		return fmt.Errorf("unexpected evidence path: %s", target)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	images, err := filepath.Glob(filepath.Join(snapshots, "*.png"))
	if err != nil {
		return err
	}
	sortStrings(images)
	shots := map[string]evidence{}
	for _, image := range images {
		name := filepath.Base(image)
		if !evidenceName.MatchString(name) {
			return fmt.Errorf("unexpected screenshot name: %s", name)
		}
		data, err := os.ReadFile(image)
		if err != nil {
			return err
		}
		if len(data) < 24 || !bytes.Equal(data[:16], []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")) {
			return fmt.Errorf("invalid screenshot signature: %s", name)
		}
		width, height := binary.BigEndian.Uint32(data[16:20]), binary.BigEndian.Uint32(data[20:24])
		if width < 420 || height < 420 {
			return fmt.Errorf("invalid screenshot geometry: %s (%dx%d)", name, width, height)
		}
		sum := sha256.Sum256(data)
		shots[name] = evidence{Width: width, Height: height, SHA256: hex.EncodeToString(sum[:])}
	}
	manifestPath := filepath.Join(target, "screenshots.json")
	previous := map[string]evidence{}
	if data, err := os.ReadFile(manifestPath); err == nil {
		if !plainEntry(manifestPath) {
			return fmt.Errorf("unexpected evidence link: %s", manifestPath)
		}
		var old evidenceManifest
		if json.Unmarshal(data, &old) == nil {
			previous = old.Screenshots
		}
	}
	for name := range shots {
		path := filepath.Join(target, name)
		if _, err := os.Lstat(path); err == nil && !plainEntry(path) {
			return fmt.Errorf("unexpected evidence link: %s", path)
		}
	}
	for name := range shots {
		if err := copyFile(filepath.Join(snapshots, name), filepath.Join(target, name)); err != nil {
			return err
		}
	}
	for name := range previous {
		if _, ok := shots[name]; ok || !evidenceName.MatchString(name) {
			continue
		}
		path := filepath.Join(target, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && plainEntry(path) {
			_ = os.Remove(path)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "mygo.json"))
	if err != nil {
		return err
	}
	var project struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\ufeff")), &project); err != nil {
		return err
	}
	data, err := json.MarshalIndent(evidenceManifest{Version: project.Version, Native: native, Screenshots: shots}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(manifestPath, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("%d screenshots in %s\n", len(shots), target)
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	return errorsJoin(copyErr, out.Close())
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
