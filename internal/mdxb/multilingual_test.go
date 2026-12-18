package mdxb

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMixedLanguageBookSurvivesUnpackAndPack(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.mdxb")
	folder := filepath.Join(root, "unpacked")
	packed := filepath.Join(root, "repacked.mdxb")
	book := map[string]any{
		"format": "markdownx.book", "version": 2, "id": "original-id",
		"title":    map[string]any{"zh": "中文书名", "en": "English title"},
		"subtitle": map[string]any{"zh": "副标题", "en": "Subtitle"}, "authors": []any{"Author"},
		"languages": []any{"zh", "en"}, "default_language": "en",
		"chapters": []any{map[string]any{
			"id": "original-chapter", "title": map[string]any{"zh": "中文", "en": "English"},
			"format": "docxxml", "content": "<title>中文</title><p>正文</p>",
			"format_en": "markdown", "content_en": "# English\n\n![image](assets/图片.png)\n",
		}},
		"assets": map[string]any{
			"assets/图片.png": map[string]any{"mime": "application/x-custom-image", "data": base64.StdEncoding.EncodeToString([]byte("picture"))},
		},
	}
	data, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Unpack(source, folder); err != nil {
		t.Fatal(err)
	}
	if err := Pack(PackOptions{Folder: folder, Output: packed}); err != nil {
		t.Fatal(err)
	}
	result, err := readJSON(packed)
	if err != nil {
		t.Fatal(err)
	}
	if version, _ := asNumber(result["version"]); version != 2 {
		t.Errorf("version = %v, want 2", result["version"])
	}
	for _, key := range []string{"title", "subtitle", "assets"} {
		if !reflect.DeepEqual(result[key], book[key]) {
			t.Errorf("%s = %#v, want %#v", key, result[key], book[key])
		}
	}
	if result["default_language"] != "en" {
		t.Errorf("default language = %v", result["default_language"])
	}
	chapter := result["chapters"].([]any)[0].(map[string]any)
	original := book["chapters"].([]any)[0].(map[string]any)
	for _, key := range []string{"id", "content_en", "format_en"} {
		if chapter[key] != original[key] {
			t.Errorf("%s = %#v, want %#v", key, chapter[key], original[key])
		}
	}
}
