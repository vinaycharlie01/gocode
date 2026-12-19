package uri

import (
	"encoding/json"
	"testing"
)

func TestFile(t *testing.T) {
	b, err := json.Marshal(File("/home/u/ext"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"$mid":1,"scheme":"file","path":"/home/u/ext"}`; got != want {
		t.Errorf("File = %s, want %s", got, want)
	}
	if got := File("C:/x").Path; got != "/C:/x" {
		t.Errorf("drive path = %q, want /C:/x", got)
	}
}
