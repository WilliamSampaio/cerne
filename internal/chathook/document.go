package chathook

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// object é um objeto JSON que preserva a ordem e os campos que o Cerne não conhece.
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

func parseObject(data []byte) (*object, error) {
	result := &object{values: map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(data)) == 0 {
		return result, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		if _, repeated := result.values[key]; repeated {
			return nil, errors.New("repeated key " + key)
		}
		result.keys = append(result.keys, key)
		result.values[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("extra JSON value")
	}
	return result, nil
}

// child devolve o objeto em key, ou um vazio quando ausente.
func (parent *object) child(key string) (*object, error) { return parseObject(parent.values[key]) }

// list devolve a lista em key, ou vazia quando ausente.
func (parent *object) list(key string) ([]json.RawMessage, error) {
	var items []json.RawMessage
	if raw, ok := parent.values[key]; ok {
		if err := json.Unmarshal(raw, &items); err != nil || items == nil {
			return nil, errors.New(key + " is not a list")
		}
	}
	return items, nil
}

func (parent *object) set(key string, value json.RawMessage) {
	if _, ok := parent.values[key]; !ok {
		parent.keys = append(parent.keys, key)
	}
	parent.values[key] = value
}

func (parent *object) remove(key string) {
	if _, ok := parent.values[key]; !ok {
		return
	}
	delete(parent.values, key)
	for index, name := range parent.keys {
		if name == key {
			parent.keys = append(parent.keys[:index], parent.keys[index+1:]...)
			return
		}
	}
}

func (parent *object) setList(key string, items []json.RawMessage) {
	if len(items) == 0 {
		parent.remove(key)
		return
	}
	parent.set(key, append(append([]byte("["), bytes.Join(rawBytes(items), []byte(","))...), ']'))
}

func (parent *object) setChild(key string, child *object) {
	if len(child.keys) == 0 {
		parent.remove(key)
		return
	}
	parent.set(key, child.raw())
}

func (parent *object) raw() json.RawMessage {
	var output bytes.Buffer
	output.WriteByte('{')
	for index, key := range parent.keys {
		if index > 0 {
			output.WriteByte(',')
		}
		output.Write(marshal(key))
		output.WriteByte(':')
		output.Write(parent.values[key])
	}
	output.WriteByte('}')
	return output.Bytes()
}

// format usa dois espaços, como as ferramentas de chat gravam.
func (parent *object) format() ([]byte, error) {
	var output bytes.Buffer
	if err := json.Indent(&output, parent.raw(), "", "  "); err != nil {
		return nil, err
	}
	output.WriteByte('\n')
	return output.Bytes(), nil
}

// marshal evita o escape de HTML, que tornaria comandos ilegíveis.
func marshal(value any) json.RawMessage {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return bytes.TrimSpace(output.Bytes())
}

func sameJSON(left, right json.RawMessage) bool {
	var a, b any
	return json.Unmarshal(left, &a) == nil && json.Unmarshal(right, &b) == nil && bytes.Equal(marshal(a), marshal(b))
}

func rawBytes(items []json.RawMessage) [][]byte {
	result := make([][]byte, len(items))
	for index, item := range items {
		result[index] = item
	}
	return result
}
