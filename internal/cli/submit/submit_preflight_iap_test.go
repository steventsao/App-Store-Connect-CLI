package submit

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rudrankriyam/App-Store-Connect-CLI/internal/asc"
)

func iapResource(id, name, productID, state string) asc.Resource[asc.InAppPurchaseV2Attributes] {
	return asc.Resource[asc.InAppPurchaseV2Attributes]{
		ID: id,
		Attributes: asc.InAppPurchaseV2Attributes{
			Name:      name,
			ProductID: productID,
			State:     state,
		},
	}
}

func TestWriteIAPPreflightWarnings_ReadyToSubmit(t *testing.T) {
	var buf bytes.Buffer
	iaps := []asc.Resource[asc.InAppPurchaseV2Attributes]{
		iapResource("iap-1", "Remove Ads", "com.app.removeads", "READY_TO_SUBMIT"),
	}

	writeIAPPreflightWarnings(&buf, iaps, "asc review submit")
	out := buf.String()

	for _, want := range []string{
		"READY_TO_SUBMIT",
		"Remove Ads",
		"asc web review iaps attach",
		"FIRST_NON_CONSUMABLE_MUST_BE_SUBMITTED_ON_VERSION",
		"asc review submit",
		"asc iap submit",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected READY_TO_SUBMIT warning to contain %q, got:\n%s", want, out)
		}
	}
}

func TestWriteIAPPreflightWarnings_MissingMetadata(t *testing.T) {
	var buf bytes.Buffer
	iaps := []asc.Resource[asc.InAppPurchaseV2Attributes]{
		iapResource("iap-2", "Pro Unlock", "com.app.pro", "MISSING_METADATA"),
	}

	writeIAPPreflightWarnings(&buf, iaps, "asc review submit")
	out := buf.String()

	if !strings.Contains(out, "MISSING_METADATA") {
		t.Fatalf("expected MISSING_METADATA warning, got:\n%s", out)
	}
	if !strings.Contains(out, "Pro Unlock") {
		t.Fatalf("expected IAP label in warning, got:\n%s", out)
	}
	if !strings.Contains(out, "asc validate iap") {
		t.Fatalf("expected `asc validate iap` remediation, got:\n%s", out)
	}
	if strings.Contains(out, "asc web review iaps attach") {
		t.Fatalf("MISSING_METADATA should not print the attach hint, got:\n%s", out)
	}
}

func TestWriteIAPPreflightWarnings_NoActionableStatesIsSilent(t *testing.T) {
	var buf bytes.Buffer
	iaps := []asc.Resource[asc.InAppPurchaseV2Attributes]{
		iapResource("iap-3", "Approved IAP", "com.app.ok", "APPROVED"),
		iapResource("iap-4", "In Review IAP", "com.app.rev", "WAITING_FOR_REVIEW"),
	}

	writeIAPPreflightWarnings(&buf, iaps, "asc review submit")

	if buf.Len() != 0 {
		t.Fatalf("expected no output for non-actionable states, got:\n%s", buf.String())
	}
}

func TestWriteIAPPreflightWarnings_DefaultsRetryCommand(t *testing.T) {
	var buf bytes.Buffer
	iaps := []asc.Resource[asc.InAppPurchaseV2Attributes]{
		iapResource("iap-5", "Coins", "com.app.coins", "READY_TO_SUBMIT"),
	}

	writeIAPPreflightWarnings(&buf, iaps, "")

	if !strings.Contains(buf.String(), "asc review submit") {
		t.Fatalf("expected empty retry command to default to `asc review submit`, got:\n%s", buf.String())
	}
}

func TestIAPPreflightLabel_Fallbacks(t *testing.T) {
	tests := []struct {
		name string
		iap  asc.Resource[asc.InAppPurchaseV2Attributes]
		want string
	}{
		{"prefers name", iapResource("id-1", "Nice Name", "com.app.p", "READY_TO_SUBMIT"), "Nice Name"},
		{"falls back to product id", iapResource("id-2", "", "com.app.p", "READY_TO_SUBMIT"), "com.app.p"},
		{"falls back to id", iapResource("id-3", "", "", "READY_TO_SUBMIT"), "id-3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := iapPreflightLabel(tc.iap); got != tc.want {
				t.Fatalf("iapPreflightLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}
