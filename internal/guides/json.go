package guides

import (
	"bytes"
	"encoding/json"
)

// jsonIndent writes UTF-8 JSON with two spaces and a final newline.
func jsonIndent(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
