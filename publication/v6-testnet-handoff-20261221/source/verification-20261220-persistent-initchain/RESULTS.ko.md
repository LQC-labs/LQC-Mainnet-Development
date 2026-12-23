# Persistent four-validator TEST InitChain evidence

- Test: `genesis.TestSyntheticMultiValidatorPersistentCommitRestartBackupRestore`
- Scope: four independent temporary on-disk Cosmos DBs, each isolated in a separate Go test process. No network listeners, node processes, production Genesis signing, private keys, or gentx were used.
- Each DB ran synthetic TEST `InitChain`, first `FinalizeBlock`, and one TEST commit, then closed. The closed DB was reopened in place and separately copied/restored and reopened. Source and backup DB tree digests matched.
- All four databases agreed on Genesis SHA-256 `a56e8c4435f1cd5550f42ed4f41668dc8b56a6d755c05e88eb9027029659bc57`, first-state/commit AppHash `c87134fb78e24c7ce92d1a063b64f8c176da4024820c34886b76c73c2c5560cc`, commit version 1, block height 1, and four validator records (consensus public key digest, operator address, power and bonded status). Reopen and restore results matched their originating DBs.
- `genesis.TestSyntheticMultiValidatorTestGenesis` also passed its five malformed-input rejection cases and confirmed the separate offline InitChain/FinalizeBlock outputs.
- `app/pqc05wallet.TestPQC06CoreNativeOfflineIntegration` passed against the same four-validator synthetic TEST profile. It reads validator count/power and native asset fields and compares the SDK synthetic wallet query's TEST profile values. Its fixture commitment is explicitly not a chain identity or consensus proof.
- Both Go 1.25.9 (module baseline) and Go 1.26.11 runs passed the focused tests. Independent Go 1.25.9 `go vet` passed for `./genesis ./app/pqc05wallet`, with `pqc05cross pqc06cross` tags. See logs and exit files beside this report.

## Defect fixed

The first persistent DB test attempt passed the complete Genesis document as `RequestInitChain.AppStateBytes`; Core correctly rejected it because this field expects only the `app_state` JSON. The new test now passes `doc.AppState`. A follow-up query used an empty legacy context after Commit, which is not initialized at that lifecycle point; the test now creates an explicit next-block TEST context before reading staking state. These changes are confined to the new test harness and do not alter existing production or protection logic.

The baseline toolchain is the `go 1.25.9` declared by `source/go.mod`; the current alternate toolchain is Go 1.26.11. Neither result changes the official development state: 10/15 BLOCKED, PQC-06 BLOCKED, MAINNET NO-GO.
