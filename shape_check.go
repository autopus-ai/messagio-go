package messagio

import (
	"bytes"
	"encoding/json"
	"strconv"
	"sync"
)

// The answer shape check. Every generated operation names the shape of each JSON success
// answer (shapes_generated.go holds the named shapes, the descriptor's shape field the
// per-status result). An answer is checked before it is decoded: declared scalar types,
// integers, enum and const values, required members, array items, map values, nullables and
// unions. Members a shape does not name are tolerated, so a newer server can add response
// members without breaking a deployed client; encoding/json then drops them on decode.
//
// Shape encoding (tools/sdkgen/emit/ts/shapes.mjs): "s" string, "n" number, "i" integer,
// "b" boolean, "*" any, "z" null; {"r"} named shape, {"a"} array, {"m"} map, {"e"} enum,
// {"c"} const, {"u"} union, {"n"} nullable, {"o": {member: [shape, required]}} object.

var (
	shapeSources = map[string]string{}
	shapeOnce    sync.Once
	shapeTable   map[string]any
)

// registerShapes adds generated named shapes; it runs during package initialisation only.
func registerShapes(shapes map[string]string) bool {
	for name, source := range shapes {
		shapeSources[name] = source
	}
	return true
}

// parseShape reads one shape text; numbers stay json.Number so enum values compare exactly.
func parseShape(source string) any {
	decoder := json.NewDecoder(bytes.NewReader([]byte(source)))
	decoder.UseNumber()
	var shape any
	if decoder.Decode(&shape) != nil {
		panic("msgmcp: malformed generated shape " + source)
	}
	return shape
}

func namedShape(name string) (any, bool) {
	shapeOnce.Do(func() {
		shapeTable = make(map[string]any, len(shapeSources))
		for key, source := range shapeSources {
			shapeTable[key] = parseShape(source)
		}
	})
	shape, ok := shapeTable[name]
	return shape, ok
}

// answerConforms checks one JSON answer against the operation's shape for its status. An
// operation without a shape, or a status it does not shape, accepts any JSON value.
func answerConforms(op *operation, status int, body []byte) bool {
	if op.shape == "" {
		return true
	}
	results, _ := parseShape(op.shape).(map[string]any)
	shape, ok := results[strconv.Itoa(status)]
	if !ok {
		return true
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return false
	}
	return conforms(value, shape)
}

func conforms(value, shape any) bool {
	switch kind := shape.(type) {
	case string:
		return scalarConforms(value, kind)
	case map[string]any:
		return compositeConforms(value, kind)
	}
	return false
}

func scalarConforms(value any, kind string) bool {
	switch kind {
	case "*":
		return true
	case "s":
		_, ok := value.(string)
		return ok
	case "n":
		_, ok := value.(json.Number)
		return ok
	case "i":
		number, ok := value.(json.Number)
		if !ok {
			return false
		}
		_, err := strconv.ParseInt(number.String(), 10, 64)
		return err == nil
	case "b":
		_, ok := value.(bool)
		return ok
	case "z":
		return value == nil
	}
	return false
}

func compositeConforms(value any, shape map[string]any) bool {
	if name, ok := shape["r"].(string); ok {
		target, known := namedShape(name)
		return !known || conforms(value, target)
	}
	if items, ok := shape["a"]; ok {
		list, isList := value.([]any)
		for _, item := range list {
			if !conforms(item, items) {
				return false
			}
		}
		return isList
	}
	if values, ok := shape["m"]; ok {
		object, isObject := value.(map[string]any)
		for _, item := range object {
			if !conforms(item, values) {
				return false
			}
		}
		return isObject
	}
	if members, ok := shape["e"].([]any); ok {
		for _, member := range members {
			if sameJSON(value, member) {
				return true
			}
		}
		return false
	}
	if constant, ok := shape["c"]; ok {
		return sameJSON(value, constant)
	}
	if members, ok := shape["u"].([]any); ok {
		for _, member := range members {
			if conforms(value, member) {
				return true
			}
		}
		return false
	}
	if inner, ok := shape["n"]; ok {
		return value == nil || conforms(value, inner)
	}
	return objectConforms(value, shape["o"])
}

func objectConforms(value, declared any) bool {
	object, isObject := value.(map[string]any)
	members, ok := declared.(map[string]any)
	if !isObject || !ok {
		return false
	}
	for name, raw := range members {
		pair, _ := raw.([]any)
		if len(pair) != 2 {
			return false
		}
		member, present := object[name]
		if !present {
			if required, _ := pair[1].(json.Number); required.String() == "1" {
				return false
			}
			continue
		}
		if !conforms(member, pair[0]) {
			return false
		}
	}
	return true
}

// sameJSON compares two decoded JSON values by their canonical encoding.
func sameJSON(a, b any) bool {
	left, errA := json.Marshal(a)
	right, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(left, right)
}
