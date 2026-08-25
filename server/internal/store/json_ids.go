package store

import (
	"bytes"
	"encoding/json"
)

// FlexUintIDs aceita JSON array ([1,2]) ou escalar (2) — evita 500 se dados legados
// ou sync gravam um único id sem colchetes.
type FlexUintIDs []uint

func (v FlexUintIDs) MarshalJSON() ([]byte, error) {
	if v == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]uint(v))
}

func (v *FlexUintIDs) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*v = FlexUintIDs{}
		return nil
	}
	if b[0] == '[' {
		var xs []uint
		if err := json.Unmarshal(b, &xs); err != nil {
			return err
		}
		*v = FlexUintIDs(xs)
		return nil
	}
	var n uint
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*v = FlexUintIDs{n}
	return nil
}
