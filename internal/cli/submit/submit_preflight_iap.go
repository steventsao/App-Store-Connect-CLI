package submit

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/rudrankriyam/App-Store-Connect-CLI/internal/asc"
)

// runSubmissionIAPPreflight warns when in-app purchases sit in READY_TO_SUBMIT
// (or MISSING_METADATA) and would be silently left out of the app version
// review. It mirrors runSubmissionSubscriptionPreflight for the
// inAppPurchasesV2 surface.
//
// Apple's public REST API cannot attach a first-time in-app purchase to a
// version review (POST /v1/inAppPurchaseSubmissions returns
// STATE_ERROR.FIRST_NON_CONSUMABLE_MUST_BE_SUBMITTED_ON_VERSION), so a first
// IAP left in READY_TO_SUBMIT ships a version whose paywall has no live
// product. This advisory points the user at `asc web review iaps attach`,
// which routes through the iris endpoint the App Store Connect website uses.
// Like the subscription preflight, it never blocks the submission.
func runSubmissionIAPPreflight(ctx context.Context, client *asc.Client, appID string, requestTimeout time.Duration, retryCommand string) {
	iaps, warning := fetchIAPPreflightItems(ctx, client, appID, requestTimeout)
	if warning != "" {
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintf(os.Stderr, "Warning: in-app purchase preflight could not check in-app purchases: %s.\n", warning)
		return
	}
	if len(iaps) == 0 {
		return
	}

	writeIAPPreflightWarnings(os.Stderr, iaps, retryCommand)
}

// writeIAPPreflightWarnings classifies the app's in-app purchases by state and
// writes any advisory warnings. It is separated from the network fetch so the
// formatting can be unit tested without a live client.
func writeIAPPreflightWarnings(w io.Writer, iaps []asc.Resource[asc.InAppPurchaseV2Attributes], retryCommand string) {
	var readyToSubmit []string
	var missingMetadata []string

	for _, iap := range iaps {
		state := strings.ToUpper(strings.TrimSpace(iap.Attributes.State))
		label := iapPreflightLabel(iap)

		switch state {
		case "READY_TO_SUBMIT":
			readyToSubmit = append(readyToSubmit, label)
		case "MISSING_METADATA":
			missingMetadata = append(missingMetadata, label)
		}
	}

	if len(missingMetadata) > 0 {
		fmt.Fprintln(w, "")
		fmt.Fprintln(w, "Warning: the following in-app purchases are MISSING_METADATA and will not be included in review:")
		for _, name := range missingMetadata {
			fmt.Fprintf(w, "  - %s\n", name)
		}
		fmt.Fprintln(w, "Run `asc validate iap` for details on what's missing.")
	}

	if len(readyToSubmit) > 0 {
		fmt.Fprintln(w, "")
		fmt.Fprintln(w, "Warning: the following in-app purchases are READY_TO_SUBMIT but are not automatically included in this submission:")
		for _, name := range readyToSubmit {
			fmt.Fprintf(w, "  - %s\n", name)
		}
		fmt.Fprintf(
			w,
			"If this is their first review, Apple's public API cannot attach them (POST /v1/inAppPurchaseSubmissions returns STATE_ERROR.FIRST_NON_CONSUMABLE_MUST_BE_SUBMITTED_ON_VERSION). Attach each one with `asc web review iaps attach --app \"APP_ID\" --iap-id \"IAP_ID\" --confirm` before retrying `%s`.\n",
			normalizeSubmissionRetryCommand(retryCommand),
		)
		fmt.Fprintln(w, "For subsequent reviews, use `asc iap submit --iap-id \"IAP_ID\" --confirm`.")
	}
}

func iapPreflightLabel(iap asc.Resource[asc.InAppPurchaseV2Attributes]) string {
	if name := strings.TrimSpace(iap.Attributes.Name); name != "" {
		return name
	}
	if productID := strings.TrimSpace(iap.Attributes.ProductID); productID != "" {
		return productID
	}
	return strings.TrimSpace(iap.ID)
}

func fetchIAPPreflightItems(ctx context.Context, client *asc.Client, appID string, requestTimeout time.Duration) ([]asc.Resource[asc.InAppPurchaseV2Attributes], string) {
	firstCtx, firstCancel := submitPreflightRequestContext(ctx, requestTimeout)
	resp, err := client.GetInAppPurchasesV2(firstCtx, appID, asc.WithIAPLimit(200))
	firstCancel()
	if err != nil {
		return nil, subscriptionPreflightSkipReason(err, "in-app purchases")
	}

	paginated, err := asc.PaginateAll(ctx, resp, func(_ context.Context, nextURL string) (asc.PaginatedResponse, error) {
		pageCtx, pageCancel := submitPreflightRequestContext(ctx, requestTimeout)
		defer pageCancel()
		return client.GetInAppPurchasesV2(pageCtx, appID, asc.WithIAPNextURL(nextURL))
	})
	if err != nil {
		return nil, subscriptionPreflightSkipReason(err, "in-app purchases")
	}

	typed, ok := paginated.(*asc.InAppPurchasesV2Response)
	if !ok {
		return nil, fmt.Sprintf("received unexpected in-app purchases response type %T", paginated)
	}
	return typed.Data, ""
}
