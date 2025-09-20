package pickmap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

// BodyDecoder converts an HTTP body into a generic map and returns
// the raw bytes so the caller can restore r.Body.
type BodyDecoder interface {
	ContentTypes() []string
	Decode(r *http.Request, max int64) (map[string]any, []byte, error)
}

// JSONBodyDecoder parses application/json into map[string]any.
// Top-level arrays are not supported (return ErrDecode).
type JSONBodyDecoder struct {
	UseNumber bool
}

// ContentTypes returns the content types.
//
// Returns:
//   - []string: The content types.
func (d *JSONBodyDecoder) ContentTypes() []string {
	return []string{"application/json"}
}

// Decode decodes a JSON body.
//
// Parameters:
//   - r: The request.
//   - max: The maximum size.
//
// Returns:
//   - map[string]any: The map.
//   - []byte: The raw bytes.
//   - error: The error.
func (d *JSONBodyDecoder) Decode(
	r *http.Request, max int64,
) (map[string]any, []byte, error) {
	raw, err := readAllLimited(r.Body, max)
	if err != nil {
		return nil, raw, err
	}
	defer func() {
		// Caller will restore Body with raw, so close current reader.
		_ = r.Body.Close()
	}()

	dec := json.NewDecoder(bytes.NewReader(raw))
	if d.UseNumber {
		dec.UseNumber()
	}
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, raw, err
	}

	obj, ok := v.(map[string]any)
	if !ok {
		return nil, raw, fmt.Errorf("json top-level is not an object")
	}
	return obj, raw, nil
}

// FormBodyDecoder parses application/x-www-form-urlencoded into a map.
// Keys map to string or []string based on multiplicity.
// multipart/form-data is not handled by this decoder.
type FormBodyDecoder struct{}

// ContentTypes returns the content types.
//
// Returns:
//   - []string: The content types.
func (d *FormBodyDecoder) ContentTypes() []string {
	return []string{"application/x-www-form-urlencoded"}
}

// Decode decodes a form body.
//
// Parameters:
//   - r: The request.
//   - max: The maximum size.
//
// Returns:
//   - map[string]any: The map.
//   - []byte: The raw bytes.
//   - error: The error.
func (d *FormBodyDecoder) Decode(
	r *http.Request, max int64,
) (map[string]any, []byte, error) {
	raw, err := readAllLimited(r.Body, max)
	if err != nil {
		return nil, raw, err
	}
	defer func() { _ = r.Body.Close() }()

	// Content-Type may include charset; we only care about the base.
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.EqualFold(ct, "application/x-www-form-urlencoded") {
		values, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil, raw, err
		}
		out := make(map[string]any, len(values))
		for k, vs := range values {
			if len(vs) == 1 {
				out[k] = vs[0]
			} else {
				cp := make([]string, len(vs))
				copy(cp, vs)
				out[k] = cp
			}
		}
		return out, raw, nil
	}

	return nil, raw, fmt.Errorf("unsupported form content-type")
}

// readAllLimited reads all from a ReadCloser with a limit.
func readAllLimited(rc io.ReadCloser, max int64) ([]byte, error) {
	if rc == nil {
		return nil, nil
	}
	// Limit the read to protect memory.
	lr := io.LimitReader(rc, max+1)
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return data, &PathError{
			Code: ErrBodyTooLarge, Path: "/",
			Msg: fmt.Sprintf("body exceeds %d bytes", max),
		}
	}
	return data, nil
}

// newNopReadCloser creates a new nop read closer.
func newNopReadCloser(b []byte) io.ReadCloser {
	return io.NopCloser(bytes.NewReader(b))
}

// canonicalContentType trims params and lowercases the media type.
func canonicalContentType(ct string) string {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(ct))
	}
	return strings.ToLower(mt)
}
