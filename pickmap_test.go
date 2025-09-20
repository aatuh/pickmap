package pickmap

import (
    "bytes"
    "fmt"
    "encoding/json"
    "errors"
    "io"
    "net/http"
    "net/http/httptest"
    "net/url"
    "testing"
    "time"
)

// helper to build a request with method, url, headers, cookies, body and content-type
func newReq(method, target, contentType string, body []byte) *http.Request {
    r := httptest.NewRequest(method, target, bytes.NewReader(body))
    if contentType != "" {
        r.Header.Set("Content-Type", contentType)
    }
    return r
}

func TestPick_Query_Header_Cookie(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/path?a=1&a=2&b=yes", "", nil)
    r.Header.Set("X-Token", "T1")
    r.AddCookie(&http.Cookie{Name: "sid", Value: "S-ABC"})

    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "a": {Source: "query", Name: "a", Type: "[]string"},
        "b": {Source: "query", Name: "b", Type: "bool"},
        "t": {Source: "header", Name: "x-token"},
        "s": {Source: "cookie", Name: "sid"},
    }}

    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got, ok := m["a"].([]string); !ok || len(got) != 2 || got[0] != "1" || got[1] != "2" {
        t.Fatalf("a: want [1 2], got %#v", m["a"])
    }
    if got, ok := m["b"].(bool); !ok || got != true {
        t.Fatalf("b: want true, got %#v", m["b"]) 
    }
    if got := m["t"]; got != "T1" {
        t.Fatalf("t: want T1, got %#v", got)
    }
    if got := m["s"]; got != "S-ABC" {
        t.Fatalf("s: want S-ABC, got %#v", got)
    }
}

func TestPick_Body_JSON_DotPath_And_Restore(t *testing.T) {
    body := []byte(`{"items":[{"price":12.5}],"user":{"name":"Ann"}}`)
    r := newReq(http.MethodPost, "http://x.test/submit", "application/json", body)

    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "price": {Source: "body", Name: "items", Path: "items.0.price", Type: "float64"},
        "name":  {Source: "body", Name: "user", Path: "user.name", Type: "string"},
    }}

    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got, ok := m["price"].(float64); !ok || got != 12.5 {
        t.Fatalf("price: want 12.5, got %#v", m["price"]) 
    }
    if got := m["name"]; got != "Ann" {
        t.Fatalf("name: want Ann, got %#v", got)
    }

    // Body should be restored after PickMap
    raw, err := io.ReadAll(r.Body)
    if err != nil {
        t.Fatalf("read body after PickMap: %v", err)
    }
    if !bytes.Equal(raw, body) {
        t.Fatalf("body not restored; want %q, got %q", string(body), string(raw))
    }
}

func TestOptional_And_Default(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/", "", nil)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "missingOpt": {Source: "query", Optional: true},
        "withDefault": {Source: "query", Name: "notThere", Default: "fallback"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if _, ok := m["missingOpt"]; ok {
        t.Fatalf("missingOpt should be omitted when Optional true")
    }
    if got := m["withDefault"]; got != "fallback" {
        t.Fatalf("withDefault: want 'fallback', got %#v", got)
    }
}

func TestConverters_Common(t *testing.T) {
    vals := url.Values{}
    vals.Set("n", "42")
    vals.Set("b", "on")
    vals.Set("when", "2020-01-02T03:04:05Z")
    r := newReq(http.MethodGet, "http://x.test/?"+vals.Encode(), "", nil)

    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "n":    {Source: "query", Name: "n", Type: "int64"},
        "b":    {Source: "query", Name: "b", Type: "bool"},
        "when": {Source: "query", Name: "when", Type: "time_rfc3339"},
    }}

    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got, ok := m["n"].(int64); !ok || got != 42 {
        t.Fatalf("n: want 42, got %#v", m["n"]) 
    }
    if got, ok := m["b"].(bool); !ok || got != true {
        t.Fatalf("b: want true, got %#v", m["b"]) 
    }
    if got, ok := m["when"].(time.Time); !ok || got.UTC().Format(time.RFC3339) != "2020-01-02T03:04:05Z" {
        t.Fatalf("when: got %#v", m["when"]) 
    }
}

func TestStringSlice_FromBodyCSV(t *testing.T) {
    body := []byte(`{"list":"a,b, c,,"}`)
    r := newReq(http.MethodPost, "http://x.test/", "application/json", body)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "list": {Source: "body", Name: "list", Type: "[]string"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    got, ok := m["list"].([]string)
    if !ok || len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
        t.Fatalf("list: want [a b c], got %#v", m["list"]) 
    }
}

func TestErrors_InvalidSource_And_ConverterIssues(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/?flag=maybe", "", nil)
    p := New()
    tests := []struct{
        name string
        cfg  *MapFieldConfig
        wantCode ErrCode
    }{
        {"invalid-source", &MapFieldConfig{Fields: map[string]*MapFieldConfig{"x": {Source: "unknown"}}}, ErrInvalidSource},
        {"missing-converter", &MapFieldConfig{Fields: map[string]*MapFieldConfig{"x": {Source: "query", Name: "flag", Type: "uuid"}}}, ErrBadType},
        {"bad-conversion", &MapFieldConfig{Fields: map[string]*MapFieldConfig{"x": {Source: "query", Name: "flag", Type: "bool"}}}, ErrBadType},
    }
    for _, tc := range tests {
        _, err := p.PickMap(r, tc.cfg)
        if err == nil {
            t.Fatalf("%s: expected error, got nil", tc.name)
        }
        pe, ok := err.(*PathError)
        if !ok {
            t.Fatalf("%s: want PathError, got %T", tc.name, err)
        }
        if pe.Code != tc.wantCode {
            t.Fatalf("%s: want code %s, got %s", tc.name, tc.wantCode, pe.Code)
        }
    }
}

func TestBodyTooLarge_ErrorSurfaced(t *testing.T) {
    // Body larger than limit triggers ErrBodyTooLarge wrapped under ErrDecode
    big := bytes.Repeat([]byte("x"), 1024)
    r := newReq(http.MethodPost, "http://x.test/", "application/json", big)

    // Minimal valid JSON to reach size limit (use raw bytes already > limit)
    p := New(WithMaxBodyBytes(10))
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "whole": {Source: "body"},
    }}

    _, err := p.PickMap(r, cfg)
    if err == nil {
        t.Fatalf("expected error, got nil")
    }
    // Walk error chain to find ErrBodyTooLarge
    var pe *PathError
    found := false
    e := err
    for e != nil {
        if errors.As(e, &pe) {
            if pe.Code == ErrBodyTooLarge {
                found = true
                break
            }
            e = errors.Unwrap(pe)
        } else {
            break
        }
    }
    if !found {
        t.Fatalf("expected ErrBodyTooLarge somewhere in chain; got %v", err)
    }
}

func TestFormURLEncoded_Body(t *testing.T) {
    body := []byte("k=1&k=2&name=Ann+Lee")
    r := newReq(http.MethodPost, "http://x.test/", "application/x-www-form-urlencoded", body)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "k":    {Source: "body", Name: "k", Type: "[]string"},
        "name": {Source: "body", Name: "name", Type: "string"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got, ok := m["k"].([]string); !ok || len(got) != 2 || got[0] != "1" || got[1] != "2" {
        t.Fatalf("k: want [1 2], got %#v", m["k"]) 
    }
    if got := m["name"]; got != "Ann Lee" {
        t.Fatalf("name: want 'Ann Lee', got %#v", got)
    }
}

func TestHeader_CaseInsensitive_And_MultiValues(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/", "", nil)
    r.Header.Add("X-Token", "v1")
    r.Header.Add("X-Token", "v2")
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "all": {Source: "header", Name: "x-token", Type: "[]string"},
        "one": {Source: "header", Name: "X-TOKEN"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got, ok := m["all"].([]string); !ok || len(got) != 2 || got[0] != "v1" || got[1] != "v2" {
        t.Fatalf("all: want [v1 v2], got %#v", m["all"]) 
    }
    if got := m["one"]; got != "v1" {
        t.Fatalf("one: want v1, got %#v", got)
    }
}

func TestJSONTopLevelArray_Error(t *testing.T) {
    body := []byte("[1,2,3]")
    r := newReq(http.MethodPost, "http://x.test/", "application/json", body)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "whole": {Source: "body"},
    }}
    _, err := p.PickMap(r, cfg)
    if err == nil {
        t.Fatalf("expected error, got nil")
    }
    pe, ok := err.(*PathError)
    if !ok || pe.Code != ErrDecode {
        t.Fatalf("want ErrDecode PathError, got %T: %v", err, err)
    }
}

func TestInvalidTimeFormat(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/?when=not-a-time", "", nil)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "when": {Source: "query", Name: "when", Type: "time_rfc3339"},
    }}
    _, err := p.PickMap(r, cfg)
    if err == nil {
        t.Fatalf("expected error, got nil")
    }
    if pe, ok := err.(*PathError); !ok || pe.Code != ErrBadType {
        t.Fatalf("want ErrBadType PathError, got %T: %v", err, err)
    }
}

func TestJSONWithCharset_And_WholeBodyAtRoot(t *testing.T) {
    body := []byte(`{"x":1}`)
    r := newReq(http.MethodPost, "http://x.test/", "application/json; charset=utf-8", body)
    p := New()
    // Leaf at root with no Name/Path should return whole body into dst["value"].
    cfg := &MapFieldConfig{Source: "body"}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    v, ok := m["value"].(map[string]any)
    if !ok {
        t.Fatalf("want whole body map, got %#v", m["value"]) 
    }
    // JSON decoder uses UseNumber, so number is json.Number
    if _, ok := v["x"].(json.Number); !ok {
        t.Fatalf("want json.Number for x, got %T", v["x"]) 
    }
}

func TestUnknownContentType_OptionalAndDefault(t *testing.T) {
    body := []byte("x=1")
    r := newReq(http.MethodPost, "http://x.test/", "text/plain", body)
    p := New()
    // Optional should omit missing
    cfgOpt := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "x": {Source: "body", Name: "x", Optional: true},
    }}
    m, err := p.PickMap(r, cfgOpt)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if _, ok := m["x"]; ok {
        t.Fatalf("x should be omitted for unknown content-type with Optional")
    }
    // Default should populate
    r2 := newReq(http.MethodPost, "http://x.test/", "text/plain", body)
    cfgDef := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "x": {Source: "body", Name: "x", Default: "d"},
    }}
    m2, err := p.PickMap(r2, cfgDef)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got := m2["x"]; got != "d" {
        t.Fatalf("default not applied; got %#v", got)
    }
}

func TestNestedObject_OmitEmptyChild_And_IncludeWhenPresent(t *testing.T) {
    // Omit when child optional and missing
    r := newReq(http.MethodGet, "http://x.test/", "", nil)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "parent": {Fields: map[string]*MapFieldConfig{
            "child": {Source: "query", Name: "notThere", Optional: true},
        }},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if _, ok := m["parent"]; ok {
        t.Fatalf("parent should be omitted when all children omitted")
    }
    // Include when child present via default
    r2 := newReq(http.MethodGet, "http://x.test/", "", nil)
    cfg2 := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "parent": {Fields: map[string]*MapFieldConfig{
            "child": {Source: "query", Name: "notThere", Default: 1},
        }},
    }}
    m2, err := p.PickMap(r2, cfg2)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    pv, ok := m2["parent"].(map[string]any)
    if !ok || pv["child"].(int) != 1 {
        t.Fatalf("parent/child not populated; got %#v", m2["parent"]) 
    }
}

func TestEmptySource_ErrorAtRootLeaf(t *testing.T) {
    p := New()
    _, err := p.PickMap(newReq(http.MethodGet, "http://x.test/", "", nil), &MapFieldConfig{})
    if err == nil {
        t.Fatalf("expected error, got nil")
    }
    if pe, ok := err.(*PathError); !ok || pe.Code != ErrInvalidSource {
        t.Fatalf("want ErrInvalidSource PathError, got %T: %v", err, err)
    }
}

func TestDefaultConverters_Direct(t *testing.T) {
    conv := DefaultConverters()
    // string from []byte
    v, err := conv["string"]([]byte("hi"))
    if err != nil || v.(string) != "hi" {
        t.Fatalf("string conv failed: %v, %#v", err, v)
    }
    // string from json.Number
    v, err = conv["string"](json.Number("42"))
    if err != nil || v.(string) != "42" {
        t.Fatalf("string conv number failed: %v, %#v", err, v)
    }
    // int from json.Number
    v, err = conv["int"](json.Number("12"))
    if err != nil || fmt.Sprintf("%T", v) != "int" || v.(int) != 12 {
        t.Fatalf("int conv failed: %v, %#v (%T)", err, v, v)
    }
    // float64 from string
    v, err = conv["float64"](" 3.14 ")
    if err != nil || v.(float64) != 3.14 {
        t.Fatalf("float64 conv failed: %v, %#v", err, v)
    }
    // bool from numbers
    vb, err := conv["bool"](int64(0))
    if err != nil || vb.(bool) != false {
        t.Fatalf("bool conv int64 failed: %v, %#v", err, vb)
    }
    vb, err = conv["bool"](uint(1))
    if err != nil || vb.(bool) != true {
        t.Fatalf("bool conv uint failed: %v, %#v", err, vb)
    }
    // []string copy semantics
    src := []string{"a", "b"}
    out, err := conv["[]string"](src)
    if err != nil {
        t.Fatalf("[]string conv failed: %v", err)
    }
    got := out.([]string)
    src[0] = "x"
    if got[0] != "a" || got[1] != "b" {
        t.Fatalf("[]string conv should copy; got %#v", got)
    }
}

func TestNestedErrorPath_OnConversion(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/?child=abc", "", nil)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "parent": {Fields: map[string]*MapFieldConfig{
            "child": {Source: "query", Name: "child", Type: "int"},
        }},
    }}
    _, err := p.PickMap(r, cfg)
    if err == nil {
        t.Fatalf("expected error, got nil")
    }
    pe, ok := err.(*PathError)
    if !ok || pe.Code != ErrBadType || pe.Path != "/parent" {
        t.Fatalf("want ErrBadType at /parent, got %T code=%v path=%q", err, pe.Code, pe.Path)
    }
}

func TestDefaultApplied_OnEmptyString(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/?name=", "", nil)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "name": {Source: "query", Default: "X"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got := m["name"]; got != "X" {
        t.Fatalf("default not applied on empty string; got %#v", got)
    }
}

func TestCookieMissingOptional_Omitted(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/", "", nil)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "sid": {Source: "cookie", Name: "sid", Optional: true},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if _, ok := m["sid"]; ok {
        t.Fatalf("sid should be omitted when cookie missing and Optional true")
    }
}

func TestNameDefaultsToFieldKey(t *testing.T) {
    r := newReq(http.MethodGet, "http://x.test/?id=7", "", nil)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "id": {Source: "query", Type: "int"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got, ok := m["id"].(int); !ok || got != 7 {
        t.Fatalf("id: want 7, got %#v", m["id"]) 
    }
}

func TestBodyPathFallsBackToName(t *testing.T) {
    body := []byte(`{"user":{"name":"Ann"}}`)
    r := newReq(http.MethodPost, "http://x.test/", "application/json", body)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "name": {Source: "body", Name: "user.name"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got := m["name"]; got != "Ann" {
        t.Fatalf("want Ann via Name fallback, got %#v", got)
    }
}

type testDecoder struct{}

func (d *testDecoder) ContentTypes() []string { return []string{"application/vnd.test"} }
func (d *testDecoder) Decode(r *http.Request, max int64) (map[string]any, []byte, error) {
    return map[string]any{"k": "v"}, []byte("k=v"), nil
}

func TestCustomDecoderSelection(t *testing.T) {
    r := newReq(http.MethodPost, "http://x.test/", "application/vnd.test", []byte("ignored"))
    p := New(WithDecoder(&testDecoder{}))
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "out": {Source: "body", Name: "k"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if m["out"] != "v" {
        t.Fatalf("want v from custom decoder, got %#v", m["out"]) 
    }
}

func TestUppercaseContentType_JSON(t *testing.T) {
    body := []byte(`{"x":1}`)
    r := newReq(http.MethodPost, "http://x.test/", "APPLICATION/JSON; CHARSET=UTF-8", body)
    p := New()
    cfg := &MapFieldConfig{Fields: map[string]*MapFieldConfig{
        "x": {Source: "body", Name: "x", Type: "int"},
    }}
    m, err := p.PickMap(r, cfg)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if got, ok := m["x"].(int); !ok || got != 1 {
        t.Fatalf("x: want 1, got %#v", m["x"]) 
    }
}
