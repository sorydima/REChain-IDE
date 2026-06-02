package internal

import (
	"encoding/json"
)

// makeJSON creates JSON bytes from a value
func makeJSON(v interface{}) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		return []byte(`{"error":"json marshal failed"}`)
	}
	return data
}
