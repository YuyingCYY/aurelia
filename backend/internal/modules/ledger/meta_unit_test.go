package ledger

import "testing"

func TestValidTypesAndDefaultSeeds(t *testing.T) {
	for _, at := range []string{"CASH", "BANK", "CREDIT_CARD", "BROKERAGE", "LOAN"} {
		if !validAccountTypes[at] {
			t.Fatalf("expected account type %q to be valid", at)
		}
	}
	if validAccountTypes["CRYPTO"] {
		t.Fatal("expected unsupported account type to be rejected")
	}

	if len(defaultCategories) < 10 {
		t.Fatalf("expected at least 10 default categories, got %d", len(defaultCategories))
	}
	for _, c := range defaultCategories {
		if c.name == "" || !validCategoryTypes[c.ctype] {
			t.Fatalf("invalid default category seed: %+v", c)
		}
	}
}
