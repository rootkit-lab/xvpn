package provision

import "testing"

func TestValidateMongoFilterJSON(t *testing.T) {
	if err := ValidateMongoFilterJSON(""); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMongoFilterJSON(`{"a":1}`); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMongoFilterJSON(`[]`); err == nil {
		t.Fatal("array should fail")
	}
	if err := ValidateMongoFilterJSON(`{"$where":"1"}`); err == nil {
		t.Fatal("$where should fail")
	}
	if err := ValidateMongoFilterJSON(`{"x":{"$function":{}}}`); err == nil {
		t.Fatal("$function should fail")
	}
}
