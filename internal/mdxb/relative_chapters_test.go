package mdxb

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeKeep(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("keep existing output"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertKeep(t *testing.T, path string) {
	t.Helper()
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "keep existing output" {
		t.Fatalf("the failed pack replaced the output: %q, %v", raw, err)
	}
}

func TestWrappedCanvasAndVideoAssets(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "chapter")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "game.js"), []byte("document.querySelector('canvas').dataset.ready='yes';"), 0o644)
	os.WriteFile(filepath.Join(part, "clip.mp4"), []byte("chapter-video"), 0o644)
	os.WriteFile(filepath.Join(root, "clip.mp4"), []byte("wrong-video"), 0o644)
	source := "# Story\n\n<div class='game'>\n<!-- </div><video src='missing.mp4'></video> -->\n" +
		"<div><canvas></canvas></div>\n<script>const sample='</div>';</script>\n</div>\n" +
		"<script src='./game.js'></script>\n\n| Shot | Video |\n| --- | --- |\n" +
		"| 1 | <div><video src='clip.mp4'></video></div> |\n\n" +
		"```html\n<div><video src='missing.mp4'></video></div>\n```\n"
	chapter := filepath.Join(part, "story.md")
	os.WriteFile(chapter, []byte(source), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	if data := assetMIMEs(t, book); func() bool { _, ok := data["chapter-video"]; return !ok }() {
		t.Error("the chapter video is missing")
	}
	foundReady := false
	for data := range assetMIMEs(t, book) {
		if strings.Contains(data, "dataset.ready") {
			foundReady = true
		}
	}
	if !foundReady {
		t.Error("the script was not embedded")
	}
	content := chapterContent(t, book, 0, false)
	containsAll(t, content, "<script src='./assets/", "<video src='./assets/", "<video src='missing.mp4'>")
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
}

func TestChapterSourcePathsSurvivePackUnpackRepack(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "01-first.md"), []byte("# First\n\n[Next](./02-second.md)\n"), 0o644)
	os.WriteFile(filepath.Join(part, "02-second.md"), []byte("# Second\n\n[Back](01-first.md)\n"), 0o644)
	first := filepath.Join(root, "first.mdxb")
	book := packBook(t, root, first)
	check := func(book map[string]any) {
		t.Helper()
		chapters := book["chapters"].([]any)
		var paths []string
		for _, raw := range chapters {
			paths = append(paths, raw.(map[string]any)["source_path"].(string))
		}
		if strings.Join(paths, ",") != "part/01-first.md,part/02-second.md" {
			t.Fatalf("source paths = %v", paths)
		}
	}
	check(book)
	extracted := filepath.Join(root, "unpacked")
	if err := Unpack(first, extracted); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(root, "second.mdxb")
	repacked := packBook(t, extracted, second)
	check(repacked)
	if !strings.Contains(chapterContent(t, repacked, 0, false), "[Next](./02-second.md)") {
		t.Errorf("the chapter links changed: %s", chapterContent(t, repacked, 0, false))
	}
}

func TestReferenceImagesPackageFromChapterDirectory(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "shot.svg"), []byte("chapter-image"), 0o644)
	os.WriteFile(filepath.Join(root, "shot.svg"), []byte("wrong-image"), 0o644)
	chapter := filepath.Join(part, "story.md")
	source := "# Story\n\n![cover][ SHOT ]\n\n| No | Frame |\n|---|---|\n" +
		"| 1 | before ![detail][] after |\n| 2 | ![shortcut] |\n\n" +
		"[shot]: ./shot.svg \"cover\"\n[DETAIL]: shot.svg \"left|right\"\n[shortcut]: ./shot.svg\n" +
		"[shot]: missing.png\n[spare]: ./shot.svg \"![literal](missing.png)\"\n\n`![code][shot]`\n\n" +
		"text <!--\n[fake]: missing.png\n![hidden][shot]\n-->\n\n" +
		"```md\n![code][shot]\n[example]: missing.png\n```\n"
	os.WriteFile(chapter, []byte(source), 0o644)
	translation := filepath.Join(part, "story.en.md")
	english := "# English\n\n![English][frame]\n\n[frame]: shot.svg\n"
	os.WriteFile(translation, []byte(english), 0o644)
	out := filepath.Join(root, "book.mdxb")
	book := packBook(t, root, out)
	body := chapterContent(t, book, 0, false)
	mustEqual(t, strings.Count(body, "./assets/"), 3, "embedded image count")
	containsAll(t, body, "`![code][shot]`", "![hidden][shot]", "[fake]: missing.png",
		"[shot]: ./shot.svg \"cover\"", "[spare]: ./shot.svg \"![literal](missing.png)\"", "![code][shot]")
	containsAll(t, chapterContent(t, book, 0, true), "./assets/", "[frame]: shot.svg")
	if data := assetData(t, book); len(data) != 1 || string(data[0]) != "chapter-image" {
		t.Fatalf("assets = %q", data)
	}
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	if raw, _ := os.ReadFile(translation); string(raw) != english {
		t.Fatalf("the translation changed: %q", raw)
	}
	os.Remove(filepath.Join(part, "shot.svg"))
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}

func TestBalancedAndEscapedImagePaths(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "shot(1).svg"), []byte("local-frame"), 0o644)
	os.WriteFile(filepath.Join(part, "frame two.svg"), []byte("spaced-frame"), 0o644)
	chapter := filepath.Join(part, "story.md")
	source := `# Story

![frame [one]](./shot(1).svg "caption")

| Shot | Image |
| --- | --- |
| 1 | before ![frame](shot\(1\).svg) after |

![space](<./frame two.svg>)

\![literal](missing.png)

` + "`![example](missing.png)`\n"
	os.WriteFile(chapter, []byte(source), 0o644)
	out := filepath.Join(root, "book.mdxb")
	book := packBook(t, root, out)
	content := chapterContent(t, book, 0, false)
	mustEqual(t, strings.Count(content, "./assets/"), 3, "embedded image count")
	containsAll(t, content, "\"caption\"", `\![literal](missing.png)`, "`![example](missing.png)`")
	var data []string
	for _, raw := range assetData(t, book) {
		data = append(data, string(raw))
	}
	if got := sortedStrings(data); strings.Join(got, ",") != "local-frame,spaced-frame" {
		t.Fatalf("assets = %v", got)
	}
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	os.Remove(filepath.Join(part, "shot(1).svg"))
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}

func TestGltfAndGLBEmbedRelativeBuffers(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "mesh data.bin"), []byte("geometry"), 0o644)
	model := map[string]any{"asset": map[string]any{"version": "2.0"},
		"buffers": []any{map[string]any{"uri": "./mesh%20data.bin", "byteLength": 8}}}
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(part, "shape.gltf"), raw, 0o644)
	chunk := append(append([]byte{}, raw...), []byte(strings.Repeat(" ", (4-len(raw)%4)%4))...)
	glb := append([]byte("glTF"), make([]byte, 8)...)
	binary.LittleEndian.PutUint32(glb[4:], 2)
	binary.LittleEndian.PutUint32(glb[8:], uint32(20+len(chunk)))
	header := make([]byte, 8)
	binary.LittleEndian.PutUint32(header[0:], uint32(len(chunk)))
	binary.LittleEndian.PutUint32(header[4:], 0x4e4f534a)
	glb = append(append(glb, header...), chunk...)
	os.WriteFile(filepath.Join(part, "shape.glb"), glb, 0o644)
	out := filepath.Join(root, "book.mdxb")
	for _, name := range []string{"shape.gltf", "shape.glb"} {
		os.WriteFile(filepath.Join(part, "chapter.md"), []byte("<model-viewer src='./"+name+"'></model-viewer>\n"), 0o644)
		book := packBook(t, root, out)
		assets, _ := book["assets"].(map[string]any)
		mustEqual(t, len(assets), 2, "asset count")
		data := map[string][]byte{}
		for key, rawValue := range assets {
			asset := rawValue.(map[string]any)
			decoded, _ := base64Decode(asset["data"].(string))
			data[key] = decoded
		}
		ext := name[strings.LastIndex(name, ".")+1:]
		var payload []byte
		for key, value := range data {
			if strings.HasSuffix(key, "."+ext) {
				payload = value
			}
		}
		if name == "shape.glb" {
			length := binary.LittleEndian.Uint32(payload[12:])
			payload = payload[20 : 20+length]
		}
		dependency := jsonObject(t, string(payload))["buffers"].([]any)[0].(map[string]any)["uri"].(string)
		if !strings.HasPrefix(dependency, "./") {
			t.Fatalf("dependency = %q", dependency)
		}
		if got := data["assets/"+strings.TrimPrefix(dependency, "./")]; string(got) != "geometry" {
			t.Fatalf("dependency data = %q", got)
		}
	}
	if rawFile, _ := os.ReadFile(filepath.Join(part, "shape.gltf")); string(rawFile) != string(raw) {
		t.Error("shape.gltf changed")
	}
	if rawFile, _ := os.ReadFile(filepath.Join(part, "shape.glb")); string(rawFile) != string(glb) {
		t.Error("shape.glb changed")
	}
	os.Remove(filepath.Join(part, "mesh data.bin"))
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}

func TestHTMLVideoAssetsFollowTheChapter(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(root, "clip.mp4"), []byte("wrong"), 0o644)
	os.WriteFile(filepath.Join(part, "clip.mp4"), []byte("local video"), 0o644)
	os.WriteFile(filepath.Join(part, "poster.svg"), []byte("<svg/>"), 0o644)
	os.WriteFile(filepath.Join(part, "model.obj"), []byte("v 0 0 0\n"), 0o644)
	source := "<p>first\rsecond</p>\n<video src=\"./clip.mp4\" poster=\"poster.svg\" controls></video><script>let s=\"<img src='ignore.png'>\";</script>"
	widget, _ := json.Marshal(map[string]string{"source": source})
	body := "```mdxb-html\n" + string(widget) + "\n```\n\n" +
		"<video controls\n src=\"clip.mp4\"></video>\n\n<model-viewer src=\"./model.obj\"></model-viewer>\n\n" +
		"<canvas></canvas>\n<script>let x=\"<img src='example.png'>\"</script>\n\n" +
		"```html\n<video src=\"missing.mp4\">\n```\n"
	os.WriteFile(filepath.Join(part, "chapter.md"), []byte("# Story\n\n"+body), 0o644)
	out := filepath.Join(root, "result.mdxb")
	book := packBook(t, root, out)
	data := assetMIMEs(t, book)
	mustEqual(t, data["local video"], "video/mp4", "video mime")
	mustEqual(t, data["<svg/>"], "image/svg+xml", "poster mime")
	mustEqual(t, data["v 0 0 0\n"], "model/obj", "model mime")
	content := chapterContent(t, book, 0, false)
	containsAll(t, content, "ignore.png", "example.png", "<video controls\n src=\"./assets/", "missing.mp4")
	os.Remove(filepath.Join(part, "clip.mp4"))
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}
