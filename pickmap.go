package pickmap

import (
	"errors"
	"fmt"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"

	"github.com/aatuh/pickmap/internal"
)

// PickMap extracts values into an output map based on the given config.
// It does not mutate the request except for restoring r.Body after any
// body decoding. On error, returns a PathError with details.
//
// Typical sources:
//   - "query": URL query parameters
//   - "header": HTTP headers (case-insensitive)
//   - "cookie": HTTP cookies
//   - "body": Parsed request body via a BodyDecoder (JSON, form, ...)
//
// Lookups:
//   - If Name is empty, defaults to the field key.
//   - Body lookups use Path (dot path like "items.0.price"). If Path is
//     empty, uses Name. If both empty, the value is the whole body.
//   - When Optional is true and the value is missing, the field is
//     skipped unless Default is set.
//
// Type conversion:
//   - If Type is empty, the raw value is used.
//   - If Type is non-empty, a converter must exist for that type name.
//
// Nested output:
//   - If Fields is non-empty, this node is an object and PickMap fills
//     its children recursively. Leaf nodes are those with no Fields.
//
// Use New(...) to configure options (limits, decoders, converters).
//
// Parameters:
//   - r: The request.
//   - cfg: The config.
//
// Returns:
//   - map[string]any: The map.
//   - error: The error if the pickmap fails.
func (p *Pickmap) PickMap(
	r *http.Request, cfg *MapFieldConfig,
) (map[string]any, error) {
	if cfg == nil {
		return nil, &PathError{
			Code: ErrInvalidConfig, Path: "/",
			Msg: "nil config",
		}
	}

	// Prepare decoders once per request (lazy) and keep body cached.
	bodyCtx := &bodyContext{inited: false}

	out := make(map[string]any)
	if err := p.execNode(r, bodyCtx, cfg, out, "/"); err != nil {
		return nil, err
	}
	return out, nil
}

// MapFieldConfig defines a tree of output fields. A node is either
// an object (Fields != nil and len>0) or a leaf value (Fields nil/empty).
type MapFieldConfig struct {
	// Nested object fields. If non-empty, this node is an object.
	Fields map[string]*MapFieldConfig

	// Leaf-only configuration:
	Source   string // "query", "header", "cookie", "body"
	Name     string // source key name; defaults to field name
	Path     string // body dot-path; defaults to Name
	Type     string // converter key, e.g. "int", "float64", "bool", "time_rfc3339", "[]string"
	Optional bool   // skip if missing (unless Default is set)
	Default  any    // default when missing or empty
}

// Pickmap is the engine. Build with New(...).
type Pickmap struct {
	cfg Config
}

// New constructs a Pickmap with functional options.
//
// Parameters:
//   - opts: The options.
//
// Returns:
//   - *Pickmap: The pickmap.
func New(opts ...Option) *Pickmap {
	cfg := defaultConfig()
	for _, o := range opts {
		o(&cfg)
	}
	return &Pickmap{cfg: cfg}
}

// execNode walks the config tree and fills "dst" with values.
func (p *Pickmap) execNode(
	r *http.Request,
	bc *bodyContext,
	cfg *MapFieldConfig,
	dst map[string]any,
	path string,
) error {
	// Object node
	if len(cfg.Fields) > 0 {
		for key, child := range cfg.Fields {
			sub := make(map[string]any)
			leaf := (child == nil || len(child.Fields) == 0) &&
				child != nil &&
				child.Source != ""
			if leaf {
				// Leaf goes straight to value, not a nested object.
				v, set, err := p.resolveLeaf(r, bc, key, child, path)
				if err != nil {
					return err
				}
				if set {
					dst[key] = v
				}
				continue
			}
			// Recurse into nested object.
			if child == nil {
				continue
			}
			if err := p.execNode(
				r, bc, child, sub, join(path, key),
			); err != nil {
				return err
			}
			if len(sub) > 0 {
				dst[key] = sub
			}
		}
		return nil
	}

	// Leaf at root (rare but allowed)
	v, set, err := p.resolveLeaf(r, bc, "", cfg, path)
	if err != nil {
		return err
	}
	if set && v != nil {
		// Put at root with empty key -> place value directly
		// into dst["value"]. This avoids losing the value.
		dst["value"] = v
	}
	return nil
}

// resolveLeaf fetches, converts, and returns the leaf value.
// Returns (value, set, err). "set=false" means the field is skipped.
func (p *Pickmap) resolveLeaf(
	r *http.Request,
	bc *bodyContext,
	fieldKey string,
	leaf *MapFieldConfig,
	path string,
) (any, bool, error) {
	source := strings.ToLower(strings.TrimSpace(leaf.Source))
	if source == "" {
		return nil, false, &PathError{
			Code: ErrInvalidSource,
			Path: path,
			Msg:  "leaf.Source is empty",
		}
	}

	name := leaf.Name
	if name == "" {
		name = fieldKey
	}

	// Fetch raw value from source.
	var (
		raw any
		ok  bool
		err error
	)
	switch source {
	case "query", "url":
		raw, ok = pickFromQuery(r.URL, name, leaf.Type)
	case "header":
		raw, ok = pickFromHeader(r.Header, name, leaf.Type)
	case "cookie":
		raw, ok, err = pickFromCookie(r, name)
	case "body":
		raw, ok, err = p.pickFromBody(r, bc, name, leaf.Path)
	default:
		return nil, false, &PathError{
			Code: ErrInvalidSource,
			Path: path,
			Msg:  fmt.Sprintf("unknown source %q", leaf.Source),
		}
	}
	if err != nil {
		return nil, false, wrapErr(path, ErrDecode, err,
			"source read error")
	}

	// Handle missing.
	if !ok || internal.IsEmpty(raw) {
		if leaf.Default != nil {
			raw = leaf.Default
			ok = true
		} else if leaf.Optional {
			return nil, false, nil
		}
	}

	// Convert if needed.
	if ok && leaf.Type != "" {
		cv, convOK := p.cfg.Converters[leaf.Type]
		if !convOK {
			return nil, false, &PathError{
				Code: ErrBadType, Path: path,
				Msg: fmt.Sprintf(
					"no converter for type %q", leaf.Type),
			}
		}
		out, cerr := cv(raw)
		if cerr != nil {
			return nil, false, wrapErr(path, ErrBadType, cerr,
				"type conversion failed")
		}
		return out, true, nil
	}

	return raw, ok, nil
}

// pickFromQuery picks a value from URL query parameters.
// If the requested Type starts with "[]", returns []string.
func pickFromQuery(u *url.URL, name, typ string) (any, bool) {
	if u == nil {
		return nil, false
	}
	vs := u.Query()[name]
	if len(vs) == 0 {
		return nil, false
	}
	if strings.HasPrefix(typ, "[]") {
		cp := make([]string, len(vs))
		copy(cp, vs)
		return cp, true
	}
	return vs[0], true
}

// pickFromHeader picks a value from HTTP headers (case-insensitive).
// If Type starts with "[]", returns []string.
func pickFromHeader(h http.Header, name, typ string) (any, bool) {
	if h == nil {
		return nil, false
	}
	canon := textproto.CanonicalMIMEHeaderKey(name)
	vs, ok := h[canon]
	if !ok || len(vs) == 0 {
		return nil, false
	}
	if strings.HasPrefix(typ, "[]") {
		cp := make([]string, len(vs))
		copy(cp, vs)
		return cp, true
	}
	return vs[0], true
}

// pickFromCookie picks a cookie value by name.
func pickFromCookie(
	r *http.Request, name string,
) (any, bool, error) {
	if r == nil {
		return nil, false, nil
	}
	c, err := r.Cookie(name)
	if errors.Is(err, http.ErrNoCookie) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return c.Value, true, nil
}

// pickFromBody uses the matching BodyDecoder to read and parse the body.
// It restores r.Body so downstream handlers can read it again.
func (p *Pickmap) pickFromBody(
	r *http.Request,
	bc *bodyContext,
	name, dotPath string,
) (any, bool, error) {
	if err := p.initBodyContext(r, bc); err != nil {
		return nil, false, err
	}
	if bc.bodyMap == nil {
		return nil, false, nil
	}

	path := dotPath
	if path == "" {
		path = name
	}
	if path == "" {
		// Whole body requested.
		return bc.bodyMap, true, nil
	}

	v, ok := internal.GetByDotPath(bc.bodyMap, path)
	return v, ok, nil
}

// initBodyContext performs a single body read+parse per request.
// It restores r.Body to the original bytes for future consumers.
func (p *Pickmap) initBodyContext(
	r *http.Request, bc *bodyContext,
) error {
	if bc.inited {
		return nil
	}
	bc.inited = true

	ct := canonicalContentType(r.Header.Get("Content-Type"))
	dec := p.cfg.pickDecoder(ct)
	if dec == nil {
		// No decoder; leave body untouched.
		return nil
	}

	m, raw, err := dec.Decode(r, p.cfg.MaxBodyBytes)
	if err != nil {
		// Attempt best-effort restore if we got raw bytes.
		if len(raw) > 0 {
			r.Body = newNopReadCloser(raw)
		}
		return wrapErr("/", ErrDecode, err, "body decode failed")
	}

	// Restore body for later readers.
	r.Body = newNopReadCloser(raw)
	bc.bodyMap = m
	return nil
}

// bodyContext caches the parsed body and raw bytes across field reads.
type bodyContext struct {
	inited  bool
	bodyMap map[string]any
}

// join forms a child path for error messages.
func join(parent, child string) string {
	if parent == "" || parent == "/" {
		if child == "" {
			return "/"
		}
		return "/" + child
	}
	if child == "" {
		return parent
	}
	return parent + "/" + child
}
