package mdxb

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func assetMIMEs(t *testing.T, book map[string]any) map[string]string {
	t.Helper()
	out := map[string]string{}
	assets, _ := book["assets"].(map[string]any)
	for _, raw := range assets {
		asset := raw.(map[string]any)
		data, err := base64.StdEncoding.DecodeString(asset["data"].(string))
		if err != nil {
			t.Fatal(err)
		}
		out[string(data)] = asset["mime"].(string)
	}
	return out
}

func assetKeyFor(t *testing.T, book map[string]any, data []byte) string {
	t.Helper()
	assets, _ := book["assets"].(map[string]any)
	for key, raw := range assets {
		asset := raw.(map[string]any)
		decoded, _ := base64.StdEncoding.DecodeString(asset["data"].(string))
		if bytes.Equal(decoded, data) {
			return key
		}
	}
	t.Fatalf("no asset holds %q", data)
	return ""
}

func TestScriptQueriesKeepModuleIdentity(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "chapter")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "game.mjs"), []byte("globalThis.runs=(globalThis.runs||0)+1;"), 0o644)
	source := "# Story\n\n<canvas></canvas>\n" +
		"<script type='module' src='./game.mjs?v=1'></script>\n" +
		"<script type='module' src='./game.mjs?v=1'></script>\n" +
		"<script type='module' src='game.mjs?v=2'></script>\n" +
		"<script type='module' src='game.mjs?v=中'></script>\n" +
		"<script type='module' src='game.mjs?v=%E4%B8%AD'></script>\n" +
		"<script type='module' src='game.mjs#%3F%76%3D%E4%B8%AD'></script>\n"
	chapter := filepath.Join(part, "story.md")
	translation := filepath.Join(part, "story.en.md")
	os.WriteFile(chapter, []byte(source), 0o644)
	os.WriteFile(translation, []byte(source), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	for _, english := range []bool{false, true} {
		text := chapterContent(t, book, 0, english)
		mustEqual(t, strings.Count(text, "#%3F%76%3D%31"), 2, "v=1 identity")
		mustEqual(t, strings.Count(text, "#%3F%76%3D%32"), 1, "v=2 identity")
		mustEqual(t, strings.Count(text, "#%3F%76%3D%25%45%34%25%42%38%25%41%44"), 3, "v=中 identity")
	}
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	if raw, _ := os.ReadFile(translation); string(raw) != source {
		t.Fatalf("the translation changed: %q", raw)
	}
	os.WriteFile(filepath.Join(root, "outside.mjs"), []byte("globalThis.bad=true;"), 0o644)
	os.WriteFile(chapter, []byte("# Story\n\n<canvas></canvas>\n<script type='module' src='../outside.mjs?v=1'></script>\n"), 0o644)
	packBookError(t, part, filepath.Join(root, "unsafe.mdxb"))
	if _, err := os.Stat(filepath.Join(root, "unsafe.mdxb")); err == nil {
		t.Fatal("the failed pack left an output")
	}
}

func TestQueryParametersEmbedChapterMedia(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	os.MkdirAll(chapter, 0o755)
	os.WriteFile(filepath.Join(root, "frame.svg"), []byte("wrong-root"), 0o644)
	os.WriteFile(filepath.Join(chapter, "frame.svg"), []byte("chapter-image"), 0o644)
	os.WriteFile(filepath.Join(chapter, "clip.mp4"), []byte("chapter-video"), 0o644)
	body := "![cover](./frame.svg?v=1)\n\n| Shot | Image |\n| --- | --- |\n" +
		"| 1 | ![frame](frame.svg?cache=2) |\n\n" +
		"<video src='./clip.mp4?v=3#t=2,5' poster='frame.svg?v=4'></video>\n"
	primary := filepath.Join(chapter, "story.md")
	english := filepath.Join(chapter, "story.en.md")
	os.WriteFile(primary, []byte("# Story\n\n"+body), 0o644)
	os.WriteFile(english, []byte("# English\n\n"+body), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	assets := assetMIMEs(t, book)
	for _, want := range []string{"chapter-image", "chapter-video"} {
		if _, ok := assets[want]; !ok {
			t.Errorf("the %s asset is missing", want)
		}
	}
	if _, ok := assets["wrong-root"]; ok {
		t.Error("the root asset was used")
	}
	for _, text := range []string{chapterContent(t, book, 0, false), chapterContent(t, book, 0, true)} {
		containsAll(t, text, "./assets/", "#t=2,5")
		if strings.Contains(text, "frame.svg?v=") || strings.Contains(text, "clip.mp4?v=") {
			t.Errorf("a query stayed in the source: %s", text)
		}
	}
	if raw, _ := os.ReadFile(primary); string(raw) != "# Story\n\n"+body {
		t.Fatalf("the chapter changed: %q", raw)
	}
	if raw, _ := os.ReadFile(english); string(raw) != "# English\n\n"+body {
		t.Fatalf("the translation changed: %q", raw)
	}
	os.WriteFile(filepath.Join(root, "private.svg"), []byte("outside"), 0o644)
	os.WriteFile(primary, []byte("# Story\n\n![private](../private.svg?v=1)\n"), 0o644)
	err := packBookError(t, chapter, filepath.Join(root, "unsafe.mdxb"))
	if !strings.Contains(strings.ToLower(err.Error()), "outside") {
		t.Errorf("error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "unsafe.mdxb")); statErr == nil {
		t.Fatal("the failed pack left an output")
	}
}

func TestWidgetSrcsetPackagesEachCandidate(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	os.MkdirAll(chapter, 0o755)
	os.WriteFile(filepath.Join(root, "small.svg"), []byte("wrong-root"), 0o644)
	os.WriteFile(filepath.Join(chapter, "small.svg"), []byte("chapter-small"), 0o644)
	os.WriteFile(filepath.Join(chapter, "big.svg"), []byte("chapter-big"), 0o644)
	source := "# Story\n\n<div><canvas></canvas><picture>" +
		"<source srcset='./small.svg 1x, big.svg 2x'>" +
		"<img srcset=small.svg,></picture>" +
		"<img srcset='data:image/png;base64,AAAA 1x, ./big.svg 2x'></div>\n"
	document := filepath.Join(chapter, "story.md")
	os.WriteFile(document, []byte(source), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	assets := assetMIMEs(t, book)
	if _, ok := assets["chapter-small"]; !ok {
		t.Error("the small candidate is missing")
	}
	if _, ok := assets["chapter-big"]; !ok {
		t.Error("the big candidate is missing")
	}
	if _, ok := assets["wrong-root"]; ok {
		t.Error("the root candidate was used")
	}
	content := chapterContent(t, book, 0, false)
	small := assetKeyFor(t, book, []byte("chapter-small"))
	big := assetKeyFor(t, book, []byte("chapter-big"))
	containsAll(t, content, "./"+small+" 1x, ./"+big+" 2x", `srcset="./`+small+`,"`, "data:image/png;base64,AAAA 1x, ./"+big+" 2x")
	if raw, _ := os.ReadFile(document); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
}

func TestTableMediaEmbedsRelativeAssets(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "clip.mp4"), []byte("local-video"), 0o644)
	os.WriteFile(filepath.Join(root, "clip.mp4"), []byte("wrong-video"), 0o644)
	os.WriteFile(filepath.Join(part, "sound.wav"), []byte("local-audio"), 0o644)
	os.WriteFile(filepath.Join(root, "sound.wav"), []byte("wrong-audio"), 0o644)
	widget := map[string]any{"kind": "html", "title": "game", "height": 240,
		"source": "<video src='clip.mp4'></video>\n<script>let title='中文 | x';</script>"}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(widget); err != nil {
		t.Fatal(err)
	}
	payload := strings.TrimSuffix(buffer.String(), "\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(payload))
	wrapper := `<markdownx-interactive data-base64="` + encoded + `"></markdownx-interactive>`
	body := "| Shot | Media |\n| --- | --- |\n| 1 | <video src='./clip.mp4'></video> |\n" +
		"| 2 | before<br>" + wrapper + " |\n" +
		"| 3 | <audio controls><source src='sound.wav'></audio> |\n"
	chapter := filepath.Join(part, "story.md")
	english := filepath.Join(part, "story.en.md")
	os.WriteFile(chapter, []byte("# Story\n\n"+body), 0o644)
	os.WriteFile(english, []byte("# English\n\n"+body), 0o644)
	out := filepath.Join(root, "book.mdxb")
	book := packBook(t, root, out)
	assets := assetMIMEs(t, book)
	if _, ok := assets["local-video"]; !ok {
		t.Error("the video is missing")
	}
	if mime, ok := assets["local-audio"]; !ok || mime != "audio/wav" {
		t.Errorf("the audio asset = %q, %v", mime, ok)
	}
	for _, text := range []string{chapterContent(t, book, 0, false), chapterContent(t, book, 0, true)} {
		containsAll(t, text, "<video src='./assets/", "<audio controls><source src='./assets/")
		match := regexp.MustCompile(`data-base64="([A-Za-z0-9+/=]+)"`).FindStringSubmatch(text)
		if match == nil {
			t.Fatalf("no widget payload in %s", text)
		}
		decoded, _ := base64.StdEncoding.DecodeString(match[1])
		source := jsonObject(t, string(decoded))["source"].(string)
		containsAll(t, source, "./assets/", "中文 | x")
	}
	os.Remove(filepath.Join(part, "clip.mp4"))
	os.WriteFile(out, []byte("keep existing output"), 0o644)
	packBookError(t, root, out)
	if raw, _ := os.ReadFile(out); string(raw) != "keep existing output" {
		t.Fatalf("the failed pack replaced the output: %q", raw)
	}
}
