package platform

import (
	"bytes"
	"encoding/json"
)

type Optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Null = true
		return nil
	}
	// The error is returned unwrapped so encoding/json can attach the field name to *json.UnmarshalTypeError.
	return json.Unmarshal(data, &o.Value)
}

func (o Optional[T]) Ptr() *T {
	if !o.Set || o.Null {
		return nil
	}
	v := o.Value
	return &v
}
