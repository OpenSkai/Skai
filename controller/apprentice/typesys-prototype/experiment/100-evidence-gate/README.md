# Experiment 100 · Verification coverage

Verification runs the 5,470 baseline cases followed by probes from the original function and saved intent. The verifier reads Go string and character literals, quoted intent phrases and tokens resembling paths or identifiers. It keeps up to 128 distinct seeds of at most 256 bytes, then adds variants such as a directory containing a file or a token with a numeric suffix. Act generates its candidate before the verifier derives these cases.

Inspect the verification handle's `samples.probes`, `samples.compared`, `samples.total` and `samples.original_varied`. A completed comparison records whether the original produced different outputs. Counterexamples use ASCII Go quoting to distinguish raw bytes from Unicode code points.

If all sampled results agree but the original always returns one value, the outcome is **inconclusive**. This also applies to deliberately constant functions. Build and apply require a recorded match with varied output and the exact candidate and staged inputs. A match remains finite evidence of agreement. It cannot establish the correctness of the intent.

Pre-100 approvals lack output-variation evidence. Reverify the existing candidate if it is still reusable. Old records remain available in history and the verifier marks legacy approvals. Compare `candidate_sha256` on newly generated or tested handles with the hash on build records. Existing binary files are left in place.

The eligibility check uses Go's default host build context for filename suffixes and build tags. It does not compile a package to determine eligibility. Package dependencies can still fail during native verification.
