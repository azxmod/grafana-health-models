package custommodels

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// maxBody is the largest model a PUT takes.
const maxBody = 1 << 20

// canonical reads a request body into the stored form of a model: a JSON object with the name set to name, keys sorted,
// compact, numbers as written. An error is for the caller to see (400).
func canonical(r io.Reader, name string) (json.RawMessage, error) {
	raw, err := readBody(r)
	if err != nil {
		return nil, err
	}
	return canonicalJSON(raw, name)
}

// canonicalJSON is canonical for a body already read.
func canonicalJSON(raw []byte, name string) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		msg := "the body is not a JSON object"
		if err != nil {
			msg = err.Error()
		}
		return nil, errors.New("Invalid JSON: " + msg)
	}
	if dec.More() {
		return nil, errors.New("Invalid JSON: more than one value in the body")
	}
	switch got, has := obj["name"]; {
	case !has:
		obj["name"] = name
	case got != name:
		return nil, errors.New("The name in the body (" + describe(got) + ") is not the name in the path (" + name + ").")
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(obj); err != nil {
		return nil, err
	}
	return json.RawMessage(strings.TrimSuffix(b.String(), "\n")), nil
}

// readBody reads a request body, at most maxBody.
func readBody(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxBody {
		return nil, errors.New("The model is over 1 MB.")
	}
	return raw, nil
}

func describe(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "?"
	}
	return string(b)
}
