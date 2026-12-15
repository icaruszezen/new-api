package service

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/setting"
	"github.com/stretchr/testify/require"
)

func TestCreateWaffoPancakeCheckoutSessionRequiresStoreID(t *testing.T) {
	originalStoreID := setting.WaffoPancakeStoreID
	t.Cleanup(func() {
		setting.WaffoPancakeStoreID = originalStoreID
	})

	setting.WaffoPancakeStoreID = "   "
	_, err := CreateWaffoPancakeCheckoutSession(context.Background(), &WaffoPancakeCreateSessionParams{
		BuyerIdentity:           "new-api-user-1",
		OrderMerchantExternalID: "WAFFO_PANCAKE-1",
	})
	require.EqualError(t, err, "missing Waffo Pancake store id")
}
