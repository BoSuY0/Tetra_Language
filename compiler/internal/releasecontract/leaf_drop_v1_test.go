package releasecontract

import "testing"

func TestPartialLeafDropRequiresExactLeafAuthority(t *testing.T) {
	pool, root := bindingPoolForTest(t)
	original := bindingForTest(root.ID)
	descriptors := map[string]ReleaseDescriptorV1{}
	for _, descriptor := range pool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	if err := ValidateLeafDropV1(original, "right", descriptors); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"empty", "unknown", "missing-token", "missing-flag", "sibling-flag",
	} {
		t.Run(change, func(t *testing.T) {
			binding := original
			binding.DropFlags = append([]ReleaseDropFlagBindingV1(nil), original.DropFlags...)
			path := "right"
			switch change {
			case "empty":
				path = ""
			case "unknown":
				path = "right/unknown"
			case "missing-token":
				binding.Tokens = binding.Tokens[1:]
			case "missing-flag":
				binding.DropFlags = binding.DropFlags[1:]
			case "sibling-flag":
				binding.DropFlags[0].ValuePath = "left"
			}
			if err := ValidateLeafDropV1(binding, path, descriptors); err == nil {
				t.Fatal("partial drop accepted without exact initialized leaf authority")
			}
		})
	}
}
