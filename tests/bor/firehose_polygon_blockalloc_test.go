//go:build integration
// +build integration

package bor

import (
	"bytes"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A hard fork that installs code through Bor's BlockAlloc (Ahmedabad, Uburu, Salvador) does it while
// finalizing its fork block, outside of any transaction. On a block that is not a sprint start, there is no
// state-sync transaction open at that point, so each installed code is a block-level code change. This uses
// the Sweeper code the mainnet Salvador fork installs on its five accounts.
func TestFirehose_BlockAllocCodeChanges(t *testing.T) {
	t.Parallel()

	const forkBlock = 6
	require.False(t, IsSprintStart(forkBlock), "fork block must not be a sprint start")

	mainnet := params.BorMainnetChainConfig.Bor
	salvadorAlloc, ok := mainnet.BlockAlloc[mainnet.SalvadorBlock.String()].(map[string]interface{})
	require.True(t, ok, "mainnet Salvador BlockAlloc entry")
	require.Len(t, salvadorAlloc, 5)

	expectedCode := make(map[common.Address][]byte, len(salvadorAlloc))
	for addr, raw := range salvadorAlloc {
		account, ok := raw.(map[string]interface{})
		require.True(t, ok)
		code, ok := account["code"].(string)
		require.True(t, ok)
		expectedCode[common.HexToAddress(addr)] = common.FromHex(code)
	}

	h := newFirehoseHarness(t, firehoseHarnessOptions{
		BlockAlloc: map[string]interface{}{"6": salvadorAlloc},
	})
	h.AdvanceTo(forkBlock + 1)

	for _, num := range []uint64{forkBlock - 1, forkBlock + 1} {
		assert.Empty(t, h.FirehoseBlock(num).CodeChanges, "block %d is not the fork block", num)
	}

	block := h.FirehoseBlock(forkBlock)
	assert.Empty(t, block.TransactionTraces, "the code changes are not attached to any transaction")
	assert.Empty(t, block.BalanceChanges, "accounts with no balance keep a zero balance, no balance change")
	require.Len(t, block.CodeChanges, len(expectedCode))

	for _, change := range block.CodeChanges {
		addr := common.BytesToAddress(change.Address)
		code, found := expectedCode[addr]
		require.True(t, found, "unexpected code change on %s", addr)

		assert.Empty(t, change.OldCode, "%s had no code before the fork", addr)
		assert.True(t, bytes.Equal(code, change.NewCode), "%s gets the Sweeper code", addr)
		assert.Equal(t, crypto.Keccak256(code), change.NewHash, "%s new code hash", addr)
		assert.NotZero(t, change.Ordinal)
		delete(expectedCode, addr)
	}
	assert.Empty(t, expectedCode, "every account of the fork gets a code change")
}
