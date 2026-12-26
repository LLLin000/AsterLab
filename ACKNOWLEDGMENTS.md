# Acknowledgments & Third-Party Credits

AsterLab is built on open-source engineering and design ideas from the broader software community. We gratefully acknowledge the following projects and authors whose architecture, interaction design, or libraries directly informed or power AsterLab and AsterNous:

## Harness UX & Interaction Design Inspirations

- **Alma** ([`yetone/alma`](https://github.com/yetone/alma)) — Inspired our multi-session drawer tab strip, muted-earth context window ring & threshold popover, subagent capsule with in-place breadcrumb drill-down, 2-second inline `Copy → ✓` feedback morph, and calm workspace ergonomics.
- **Tern** ([`stencil-hq/tern`](https://github.com/stencil-hq/tern)) — Inspired our calm 5-state per-session attention model (`Idle / Working / Waiting / Done / Error`), non-intrusive overlay sheets, and floating composer island grammar.
- **oh-my-pi (OMP)** ([`can1357/oh-my-pi`](https://github.com/can1357/oh-my-pi)) — Inspired our agent harness execution ergonomics, 500 ms approval-arming guard, dual steering/follow-up message queues, and curated slash-command surface.

## Core Runtime, UI & Ecosystem Dependencies

- **Go** ([`golang/go`](https://github.com/golang/go), BSD-3-Clause) — Core language and standard library powering AsterLab, AsterCore, AsterUI, and AsterNous.
- **MyGo** ([`egoist/mygo`](https://github.com/egoist/mygo)) — Native cross-platform Pure-Go GPU UI runtime for desktop and mobile.
- **Lucide Icons** ([`lucide-icons/lucide`](https://github.com/lucide-icons/lucide), ISC) — Monochrome crisp vector icon set.
- **Eino** ([`cloudwego/eino`](https://github.com/cloudwego/eino), Apache-2.0) — Go LLM orchestration primitives used inside AsterNous.

For full Go module dependency lists and license notices, refer to `prototypes/mygo-run/go.mod` and `docs/release/LICENSES.txt`.
