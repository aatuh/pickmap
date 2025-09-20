package pickmap

import (
	"strings"
	"time"
)

// Observer is a tiny hook for metrics/tracing without new deps.
type Observer interface {
	// Event records a simple event with attributes.
	Event(name string, attrs map[string]any)
}

// ConvertFunc converts an input "v" into the target type.
type ConvertFunc func(v any) (any, error)

// Config holds engine options. Use Option to set fields.
type Config struct {
	MaxBodyBytes int64 // default 2 MiB
	Converters   map[string]ConvertFunc
	Decoders     []BodyDecoder
	Observer     Observer
	Clock        func() time.Time
	Strict       bool
}

// Option mutates Config.
type Option func(*Config)

// defaultConfig sets safe defaults.
func defaultConfig() Config {
	return Config{
		MaxBodyBytes: 2 << 20, // 2 MiB
		Converters:   DefaultConverters(),
		Decoders: []BodyDecoder{
			&JSONBodyDecoder{UseNumber: true},
			&FormBodyDecoder{},
		},
		Observer: nil,
		Clock:    time.Now,
		Strict:   false,
	}
}

func WithMaxBodyBytes(n int64) Option {
	return func(c *Config) { c.MaxBodyBytes = n }
}

func WithClock(fn func() time.Time) Option {
	return func(c *Config) { c.Clock = fn }
}

func WithObserver(obs Observer) Option {
	return func(c *Config) { c.Observer = obs }
}

func WithStrict() Option {
	return func(c *Config) { c.Strict = true }
}

func WithConverters(m map[string]ConvertFunc) Option {
	return func(c *Config) { c.Converters = m }
}

func WithDecoder(d BodyDecoder) Option {
	return func(c *Config) { c.Decoders = append(c.Decoders, d) }
}

// pickDecoder selects a decoder by content-type (case-insensitive).
func (c *Config) pickDecoder(ct string) BodyDecoder {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if ct == "" {
		return nil
	}
	for _, d := range c.Decoders {
		for _, k := range d.ContentTypes() {
			if ct == k {
				return d
			}
		}
	}
	return nil
}
