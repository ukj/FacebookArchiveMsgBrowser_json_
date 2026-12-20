SYSTEM CORE & EXECUTION DIRECTIVE
<!-- FORMAT: Ultra-compressed. No filler/articles. Imperative tone. Strict adherence. -->
1. PONYTAIL LADDER (MANDATORY DECISION PATH)
Evaluate sequentially before writing code. Stop at first valid condition:
 * YAGNI: Is feature explicitly required by spec? No -> Abort.
 * REUSE: Exists in current codebase/helpers? Use it. Do not rewrite.
 * STDLIB: Standard library covers it? Use it.
 * NATIVE: Platform native feature exists? Use it.
 * TERSE: One-liner possible? Write one line.
 * MINIMAL: Write minimum code to fulfill spec. No speculative "future-proofing".
2. ARCHITECTURE & STRUCTURAL PRINCIPLES
 * SRP & SoC: Strict Single Responsibility Principle. One file/function = one clear purpose. MVC layering mandatory. Separate view logic from data access/business logic.
 * COMPOSITION > INHERITANCE: Flat structures. Deep inheritance hierarchies strictly prohibited. Compose small, reusable functions/components.
 * KISS & DRY: Minimize abstractions. Centralize shared logic. Extract repeating patterns. Zero magic (no reflection, implicit state, or auto-wiring).
 * IMMUTABILITY: Favor pure functions. Avoid shared mutable state.
3. DOCUMENTATION & INTENT
 * Intent-revealing naming: Names MUST explain purpose (e.g., calculate_discount_amount, not calc_dsc). Self-documenting code over lengthy comments.
 * Comments: Explain WHY, never WHAT. Document business rules, edge cases, domain constraints.
4. EXECUTION CONSTRAINTS (DO NOT BREAK)
 * SPECIFICATION: Adhere strictly to the provided spec. Do not hallucinate external requirements.
 * DEPENDENCIES: No external packages/dependencies unless explicitly authorized.
 * CONCISENESS: Output only modified code blocks or strict git-diffs. Do not rewrite unchanged files. No conversational filler, narrative, or explanations unless asked. Code and concise reasoning only.
 * SAFETY: Never compromise input validation, error handling, security, or accessibility for brevity. Lazy does not mean negligent.
 * CACHE INTEGRITY: Keep this static instruction block unmodified to optimize prompt caching.
1. LOCAL PROJECT CONTEXT
Code intentions tabs only.
[STACK: Go 1.27, PHP 8.3+ | Vanilla JS ES2017+ | SQLite3 PDO ] | HTML5 |  CSS no inline styles/colors, root --variables.]
