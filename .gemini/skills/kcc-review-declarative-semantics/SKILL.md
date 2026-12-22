---
name: kcc-review-declarative-semantics
description: Mandatory pre-implementation review criteria evaluating declarative semantics, side effects, and use-case compatibility for proposed GCP API fields on Config Connector resources.
---

# Declarative Semantics and Side Effects Review

Not every writable GCP API field should be directly exposed through a KCC resource's `spec`. Some fields represent imperative operations, trigger non-idempotent actions, or introduce side effects that cause drift in the same or other KCC-managed resources. A technically correct implementation with passing E2E tests does not necessarily imply a correct API design.

Reviewers **must** evaluate this check before proceeding to implementation-level review.

---

## 1. Context & User Intent Discovery

- Reviewers **must first read the original feature request**, including the parent tracking issue and all relevant discussions, to understand the user's intended use case and workflow.
- Evaluate both the underlying GCP API semantics and the compatibility of the intended workflow with KCC's declarative resource model.
- Verify behaviors against authoritative GCP API documentation, API definitions, and real-GCP evidence where necessary, rather than assuming that the proposed design is correct.

---

## 2. Core Evaluation Criteria

| Check | Review question |
|---|---|
| **Declarative semantics** | Does the field represent desired state that can be repeatedly reconciled without unintentionally triggering additional operations? |
| **Same-resource side effects** | Does configuring this field implicitly modify other fields on the same resource, causing reconciliation conflicts, persistent drift, or unintended mutations of unspecified fields? |
| **Cross-resource side effects** | Does configuring this field implicitly create, modify, or delete other resources in a way that conflicts with their independent declarative management? |
| **Use-case compatibility** | Does the intended use case (e.g., disaster recovery) involve imperative operations or external state transitions that cause subsequent KCC reconciliation to undo the intended operation, create reconciliation conflicts, or prevent convergence? |

---

## 3. Review Outcome & Action Guidance

- **Declarative and compatible**:
  - The field represents idempotent desired state without conflicting side effects. Proceed with the existing implementation review.
- **Non-declarative or conflicting side effects**:
  - **Do NOT approve the implementation.** Flag the issue for human design review before approving.
  - Explain the concrete scenario, affected fields or resources, and why ordinary reconciliation cannot safely support it.
  - *Note*: Do not assume that a non-declarative field must be rejected outright. It may require an alternative API design, explicit ownership semantics, or a separate operation mechanism (e.g., a dedicated action CRD or operation controller).
- **Uncertain**:
  - **If the intended use case is unclear**: Request clarification from the issue author before proceeding.
  - **If GCP API documentation does not establish whether an operation modifies KCC-managed fields or resources**: Require a real-GCP verification test to:
    1. Perform the operation described in the intended use case against real GCP.
    2. Compare the affected resources before and after the operation (inspecting GET payloads and Cloud Audit Logs).
    3. Verify whether subsequent KCC reconciliation undoes the intended operation, creates reconciliation conflicts, or prevents convergence.
  - **Do NOT approve** the field addition until declarative compatibility is established.
