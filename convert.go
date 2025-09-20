package pickmap

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultConverters returns a registry of common converters.
//
// Returns:
//   - map[string]ConvertFunc: The converters.
func DefaultConverters() map[string]ConvertFunc {
	return map[string]ConvertFunc{
		"string":       toString,
		"int":          toInt,
		"int64":        toInt64,
		"float64":      toFloat64,
		"bool":         toBool,
		"time_rfc3339": toTimeRFC3339,
		"[]string":     toStringSlice,
	}
}

// toString converts a value to a string.
func toString(v any) (any, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case []byte:
		return string(x), nil
	case json.Number:
		return x.String(), nil
	default:
		return fmt.Sprint(v), nil
	}
}

// toInt converts a value to an int.
func toInt(v any) (any, error) {
	switch x := v.(type) {
	case int:
		return x, nil
	case int8, int16, int32, int64:
		return int(asInt64(x)), nil
	case uint, uint8, uint16, uint32, uint64:
		return int(asUint64(x)), nil
	case float32:
		return int(x), nil
	case float64:
		return int(x), nil
	case json.Number:
		i, err := x.Int64()
		return int(i), err
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(x), 10, 0)
		return int(i), err
	default:
		return nil, fmt.Errorf("cannot convert %T to int", v)
	}
}

// toInt64 converts a value to an int64.
func toInt64(v any) (any, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	case int8, int16, int32:
		return asInt64(x), nil
	case uint, uint8, uint16, uint32, uint64:
		return int64(asUint64(x)), nil
	case float32:
		return int64(x), nil
	case float64:
		return int64(x), nil
	case json.Number:
		return x.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(x), 10, 64)
	default:
		return nil, fmt.Errorf("cannot convert %T to int64", v)
	}
}

// toFloat64 converts a value to a float64.
func toFloat64(v any) (any, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int, int8, int16, int32, int64:
		return float64(asInt64(x)), nil
	case uint, uint8, uint16, uint32, uint64:
		return float64(asUint64(x)), nil
	case json.Number:
		return x.Float64()
	case string:
		return strconv.ParseFloat(strings.TrimSpace(x), 64)
	default:
		return nil, fmt.Errorf(
			"cannot convert %T to float64", v)
	}
}

// toBool converts a value to a bool.
func toBool(v any) (any, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case string:
		s := strings.TrimSpace(strings.ToLower(x))
		switch s {
		case "1", "t", "true", "yes", "y", "on":
			return true, nil
		case "0", "f", "false", "no", "n", "off":
			return false, nil
		default:
			return nil, fmt.Errorf("invalid bool %q", x)
		}
	case int, int8, int16, int32, int64:
		return asInt64(x) != 0, nil
	case uint, uint8, uint16, uint32, uint64:
		return asUint64(x) != 0, nil
	default:
		return nil, fmt.Errorf("cannot convert %T to bool", v)
	}
}

// toTimeRFC3339 converts a value to a time.Time.
func toTimeRFC3339(v any) (any, error) {
	switch x := v.(type) {
	case time.Time:
		return x, nil
	case string:
		s := strings.TrimSpace(x)
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, err
		}
		return t, nil
	default:
		return nil, fmt.Errorf("cannot convert %T to time", v)
	}
}

// toStringSlice converts a value to a string slice.
func toStringSlice(v any) (any, error) {
	switch x := v.(type) {
	case []string:
		cp := make([]string, len(x))
		copy(cp, x)
		return cp, nil
	case string:
		// Split on comma; trim spaces; drop empties.
		raw := strings.Split(x, ",")
		var out []string
		for _, s := range raw {
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
		return out, nil
	default:
		return nil, errors.New("[]string expects string or []string")
	}
}

// asInt64 converts a value to int64.
func asInt64(v any) int64 {
	switch t := v.(type) {
	case int8:
		return int64(t)
	case int16:
		return int64(t)
	case int32:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	default:
		return 0
	}
}

// asUint64 converts a value to uint64.
func asUint64(v any) uint64 {
	switch t := v.(type) {
	case uint8:
		return uint64(t)
	case uint16:
		return uint64(t)
	case uint32:
		return uint64(t)
	case uint64:
		return t
	case uint:
		return uint64(t)
	default:
		return 0
	}
}
