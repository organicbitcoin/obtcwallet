package waddrmgr

import (
	"testing"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/stretchr/testify/require"
)

// Scans only expose public addresses. Repeating one must not retain an
// additional managed address per row until the next unlock.
func TestActiveAddressScansDoNotQueueDerivations(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	var all, internal []string
	err = walletdb.Update(db, func(tx walletdb.ReadWriteTx) error {
		ns := tx.ReadWriteBucket(waddrmgrNamespaceKey)
		external, err := scope.NextExternalAddresses(ns, 0, 3)
		if err != nil {
			return err
		}
		change, err := scope.NextInternalAddresses(ns, 0, 2)
		if err != nil {
			return err
		}
		for _, addr := range append(external, change...) {
			all = append(all, addr.Address().String())
			if addr.Internal() {
				internal = append(internal, addr.Address().String())
			}
		}
		return nil
	})
	require.NoError(t, err)
	require.Len(t, internal, 2)
	require.Len(t, all, 5)

	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		for i := 0; i < 3; i++ {
			queued := len(scope.deriveOnUnlock)
			var got []string
			collect := func(a btcutil.Address) error {
				got = append(got, a.String())
				return nil
			}
			if err := mgr.ForEachRelevantActiveAddress(ns, collect); err != nil {
				return err
			}
			require.ElementsMatch(t, all, got)

			got = nil
			if err := scope.ForEachInternalActiveAddress(ns, collect); err != nil {
				return err
			}
			require.ElementsMatch(t, internal, got)
			require.Len(t, scope.deriveOnUnlock, queued)

			// Cover repeated locked scans and an unlocked pass.
			if i == 1 {
				if err := mgr.Unlock(ns, privPassphrase); err != nil {
					return err
				}
			}
		}
		return nil
	})
	require.NoError(t, err)
	require.Empty(t, scope.deriveOnUnlock)
}

// Callbacks that receive a ManagedAddress can keep it for later use.
func TestAccountScanRetainsManagedAddresses(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	err = walletdb.Update(db, func(tx walletdb.ReadWriteTx) error {
		ns := tx.ReadWriteBucket(waddrmgrNamespaceKey)
		_, err := scope.NextExternalAddresses(ns, 0, 2)
		return err
	})
	require.NoError(t, err)
	var kept []ManagedAddress
	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		err := scope.ForEachAccountAddress(ns, 0, func(a ManagedAddress) error {
			kept = append(kept, a)
			return nil
		})
		if err != nil {
			return err
		}
		return mgr.Unlock(ns, privPassphrase)
	})
	require.NoError(t, err)
	require.Len(t, kept, 2)
	for _, addr := range kept {
		require.NotEmpty(t, addr.(*managedAddress).privKeyEncrypted)
	}
}

// Both import paths hold the root and scope locks. An earlier import must
// move the rescan start back in memory and on disk, while a later import
// must preserve it. Public scans must not consume existing pending work.
func TestImportRescanStartBlock(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	var expected []string
	err = walletdb.Update(db, func(tx walletdb.ReadWriteTx) error {
		ns := tx.ReadWriteBucket(waddrmgrNamespaceKey)
		start := BlockStamp{Height: 40}
		if err := putStartBlock(ns, &start); err != nil {
			return err
		}
		mgr.syncState.startBlock = start

		pending, err := scope.DeriveFromKeyPath(ns, DerivationPath{Index: 7})
		if err != nil {
			return err
		}
		pub := pending.(ManagedPubKeyAddress).PubKey()
		addr, err := scope.ImportPublicKey(ns, pub, &BlockStamp{Height: 30})
		if err != nil {
			return err
		}
		expected = append(expected, addr.Address().String())
		require.EqualValues(t, 30, mgr.syncState.startBlock.Height)

		for _, test := range []struct {
			opcode byte
			height int32
		}{
			{txscript.OP_1, 20},
			{txscript.OP_2, 35},
		} {
			script, err := scope.ImportWitnessScript(
				ns, []byte{test.opcode},
				&BlockStamp{Height: test.height}, 0, false,
			)
			if err != nil {
				return err
			}
			expected = append(expected, script.Address().String())
			require.EqualValues(t, 20, mgr.syncState.startBlock.Height)
		}
		return nil
	})
	require.NoError(t, err)

	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		start, err := FetchStartBlock(ns)
		if err != nil {
			return err
		}
		require.Equal(t, mgr.syncState.startBlock, *start)
		queued := len(scope.deriveOnUnlock)
		require.Positive(t, queued)

		var got []string
		err = mgr.ForEachActiveAddress(ns, func(a btcutil.Address) error {
			got = append(got, a.String())
			return nil
		})
		if err != nil {
			return err
		}
		require.ElementsMatch(t, expected, got)
		require.Len(t, scope.deriveOnUnlock, queued)
		return mgr.Unlock(ns, privPassphrase)
	})
	require.NoError(t, err)
	require.Empty(t, scope.deriveOnUnlock)
}
