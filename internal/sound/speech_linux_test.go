package sound

import "testing"

func TestListsVoice(t *testing.T) {
	const head = "                     NAME                 LANGUAGE                  VARIANT\n"
	for table, want := range map[string]bool{
		"":   false, // spd-say failed or is not there
		head: false,
		head + "                    dummy                       en                     none\n": false,
		head + "                Afrikaans                       af                     none\n": true,
	} {
		if got := listsVoice(table); got != want {
			t.Errorf("%q: %v", table, got)
		}
	}
}
