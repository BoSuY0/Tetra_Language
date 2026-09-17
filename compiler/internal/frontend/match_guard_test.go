package frontend

import "testing"

func TestMatchGuardBareIdentifier(t *testing.T) {
	for _, guard := range []string{"enabled", "(enabled)", "(enabled) == true", "!enabled"} {
		for _, body := range []string{
			"    match value:\n        case 1 if " + guard + ":\n            return 1\n",
			"    return match value:\n    case 1 if " + guard + ":\n        1\n",
			"    return catch read():\n    case Failure.bad if " + guard + ":\n        1\n",
		} {
			_, err := Parse([]byte("func f(value: Int, enabled: Bool) -> Int:\n" + body))
			if err != nil {
				t.Fatalf("%s: %v", body, err)
			}
		}
	}
}
