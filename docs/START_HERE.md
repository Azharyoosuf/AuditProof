# AuditProof v0.1.0-prototype — start here

This package contains runnable AuditProof executables and an **offline synthetic financial-evidence demo**. The demo starts no server, uses no database or AWS account, and needs no Go, Node, Python or AI-agent installation. The dashboard is embedded in the API executable, but the complete financial service requires the separate setup below.

## 1. Choose your platform

| Package suffix | Machine |
| --- | --- |
| darwin-arm64 | Apple Silicon Mac |
| linux-amd64 | x86-64 Linux, including an appropriate WSL2 Linux environment |
| linux-arm64 | ARM64 Linux |

Native Windows and Intel Mac executables are not supplied. Choose the package matching your machine. Cross-compilation is not proof that every target was run; read VERIFICATION.json for actual observed coverage. Linux binaries are built with CGO disabled. No Developer ID signing or notarization is supplied for macOS; downloaded-app security prompts have not been exercised by the local replay. Review the source/checksums and follow your operating system's normal approval procedure, or build the pinned source yourself.

## 2. Extract and run the offline demo

Keep the package files together. You need a POSIX shell and either `sha256sum` or `shasum`; the demo checks its files before executing the verifier. In a terminal, enter the extracted platform folder and run:

```sh
sh verify-demo.sh
```

For example, after downloading the macOS archive:

```sh
tar -xzf auditproof-v0.1.0-prototype-darwin-arm64.tar.gz
cd auditproof-v0.1.0-prototype-darwin-arm64
sh verify-demo.sh
```

The script verifies checksums and runs three checks:

1. The original synthetic evidence verifies: invoice INR10.00, payment INR4.00, variance INR6.00; approved review with one unresolved item.
2. Evidence with altered financial amounts is rejected. This expected rejection is a successful negative test.
3. The original evidence is rejected when the caller requires checkpoint cycle8 but the evidence covers cycle7.

The final line includes `DEMO PASS`. The original CLI output includes:

```text
Due=1000 paise; applied=400 paise; variance=600 paise. Approved=true; exceptions=1; unresolved=1.
```

Amounts are paise. Approval does not mean every discrepancy was resolved or that a professional audit opinion was issued. This fixture deliberately retains one `needs_information` exception.

## 3. Inspect the data and expectations

`demo/invoices.csv` and `demo/payments.csv` are the exact original bytes embedded in `demo/financial.json`. The public keyring, fixed caller expectations in TRUST_PINS.json and literal CLI arguments are separate from that bundle. This is a public synthetic fixture, not proof of independent real-customer trust distribution. There is no production private signing key in this package.

For a direct command without the wrapper:

```sh
./auditproof verify-financial \
  --bundle demo/financial.json \
  --tenant synthetic-finance-evidence \
  --run 019b0000-0000-7000-8000-000000000003 \
  --keyring demo/public-keyring.json \
  --policy-sha 0bf3b1111e65c6717d6a116e96842b07f98d0c05594587d72eb137353b65c880 \
  --min-cycle 7
```

Successful verification authenticates the selected historical assertions and recomputes their result within the trust model. It does not prove source truth, completeness, latest state, live retention, independent custody, or production readiness. Obtain real deployment pins independently rather than trusting an export's own claims.

## 4. Explore the full application

Read FULL_SERVICE_SETUP.md for prerequisites and pinned source runbooks. Four executables are supplied: `auditproof`, `auditproof-signer`, `auditproof-publisher` and `auditproof-vault`. The offline demo executes only `auditproof`; it is not a complete dashboard installation. The larger `samples/dashboard` dataset belongs to a different documented workflow and has its own oracle.

See RELEASE_NOTES.md, RELEASE_MANIFEST.json, BUILD_INFO.txt and VERIFICATION.json for identity, scope and limitations. LICENSE and THIRD_PARTY_NOTICES accompany the executables. The three diagrams are in docs/architecture.
