# AuditProof architecture diagrams

These are explanatory drawings of the implemented source at `3790a7f`, with a clearly labelled future AI/OWASP adapter. They are not runtime screenshots, deployment acceptance or security certification. Mermaid sources and vector SVGs are provided alongside the PNG previews.

## Components

![Components and responsibilities](architecture.png)

[Vector SVG](architecture.svg) · [Mermaid source](architecture.mmd)

The finance/report domain sits above the reusable integrity library inside the Go API process. PostgreSQL is the business/auth runtime store. Signing, publication and customer-retained trust material have separate capabilities; boxes do not imply one daemon per box. The vault executable is an operator CLI, while the API/publisher also use the vault library. The dashed AI adapter is planned, not an implemented scanner.

## Financial and report workflow

![Financial and report workflow](financial-workflow.png)

[Vector SVG](financial-workflow.svg) · [Mermaid source](financial-workflow.mmd)

The drawing shows an explicit review journey plus a distinct report-capture/version lane. Exports bind actual recorded state; approval is not a universal export prerequisite. Report state remains `unapproved` / `not_assessed`; reconciliation approval does not approve a report. Only JSON is the independently verifiable export; CSV is a derived view.

## Trust boundaries

![Trust and privilege boundaries](trust-boundaries.png)

[Vector SVG](trust-boundaries.svg) · [Mermaid source](trust-boundaries.mmd)

Signing private keys remain outside the API. Local signing/accepted journals are not WORM storage or proof of independent custody. HTTP tenant authorization is not database row-level isolation against a compromised application credential. Administrator rewrite/destruction, unanchored tails, policy/floor rollback, independent human custody and source truth remain explicit limits. Independently supplied public pins are required for a real verifier; the public package fixture is not independent production trust distribution.

SVG/PNG files use a curated layout of the same graph; Mermaid may choose a different layout. Mermaid retains boundary subgraphs and edge labels. The source renderer can regenerate SVG/Mermaid with Python3; its optional PNG output uses an installed Pillow package and available Arial or DejaVu Sans fonts. No font or renderer is downloaded by the script. Static figures need no browser or runtime script.
