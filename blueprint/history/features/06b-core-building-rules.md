# Feature 6b: Core building rules

- **From build-plan:** feature 6b, Core building rules
- **Type:** Feature sub-item
- **Parent:** Feature 6, Core turn economy
- **Status:** complete
- **Branch:** `feature/6b-core-building-rules`

## Goal

Let the Go engine validate and apply legal road, settlement, and city builds during a human seat's action phase, using base-game costs and rules. Route those accepted actions through the existing Laravel turn-command boundary and persist them as replayable public board changes.

## Design reference

Use the existing board renderer and the [Illustrated board prototype](../../prototypes/illustrated-board.html) as the reference for piece legibility. The prototype's [theme tokens](../../prototypes/theme.css) document the board direction. Reuse the production app's existing seat colors and board styles; this feature adds a city piece and build-event descriptions without redesigning either board appearance.

## In scope

- Add deterministic Go transitions for building one road, settlement, or city per command, with the base-game resource costs and piece limits.
- Enforce normal-turn action phase, active-seat, topology, connectivity, distance, occupancy, ownership, affordability, and piece-supply rules in Go.
- Extend the existing Go and Laravel turn-command contracts with the three build command types and their typed location payloads.
- Persist accepted build commands, public events, state, snapshots, and cursors atomically through the existing owner-scoped Laravel endpoint.
- Render cities distinctly from settlements on replayed board frames and give the build events readable history descriptions.
- Extend the real Compose observer smoke to persist and display at least one legal, affordable build through React, Laravel, Go, and PostgreSQL.

## Out of scope

- Browser controls for choosing and submitting builds. Feature 7b adds the first human core-turn controls.
- AI build decisions or AI turn continuation. Feature 10 and Feature 11 own those paths.
- Bank or port trading, player trading, development cards, robber resolution, scoring, Longest Road, or match completion.
- A legal-build-options endpoint. The engine validates submitted locations; this feature does not add a separate endpoint for enumerating candidates.
- Modeling a finite resource bank. Build commands deduct costs from the active player's holdings; resource supply shortages remain outside this slice.
- A database migration, new service, dependency, or broad observer redesign.

## Build loop

Build one step at a time, never the whole feature at once.

1. Plan mode lays out the step before any code.
2. The AI implements just that step.
3. It verifies the step and shows the actual diff, not full files, and the evidence; you read it and review that step.
4. You may approve the generated step and optionally request its checkpoint commit. Approval given before the work was presented, or for another step, cannot approve it.
5. Approval or a commit alone does not start the next step. Explicitly request continuation to build one next step, then review its diff separately. `/complete` owns the feature-level commit.

## Build steps

- [x] **Step 1 - Go road build transition** - add the typed road-build command and its immutable domain transition. A road costs 1 lumber and 1 brick, occupies one empty board edge, and must share an endpoint with the active seat's own road or settlement/city. That connection endpoint cannot be an opponent's building; a road may end at an opponent building at its far endpoint, but it cannot continue through that vertex. Respect the 15-road supply limit. *Done when:* Go tests cover legal connection from an own building and road, a legal road that ends at an opponent building from the player's side, blocked continuation beyond an opponent building, unknown and occupied edges, insufficient resources, piece exhaustion, wrong seat/phase, deterministic event output, and unchanged input state on rejection.
- [x] **Step 2 - Go settlement and city transitions** - add settlement placement and city upgrade transitions. A settlement costs 1 lumber, 1 brick, 1 wool, and 1 grain; it must be on an empty vertex that is an endpoint of at least one own road, have no settlement or city at a vertex one edge away, and respect the 5-settlement supply. A city costs 2 grain and 3 ore, replaces the active seat's settlement at the same vertex, returns that settlement piece to its supply, and respects the 4-city supply. *Done when:* Go tests cover legal and illegal placement, distance and connectivity, wrong ownership, insufficient resources, piece limits, settlement-to-city replacement, available settlement-piece return, deterministic events, and no mutation after rejected commands.
- [x] **Step 3 - Versioned Go turn-command contract** - accept and serialize the three typed build commands through `/v1/turns/command`, preserving the existing roll and end-turn behavior and `turn-command-v1` envelope. *Done when:* HTTP tests cover each valid payload, missing or extra payload fields, malformed IDs, wrong seat, wrong phase, unsupported command types, ordered public event payloads, and the unchanged response contract for existing commands.
- [x] **Step 4 - Owner-scoped Laravel build persistence** - extend the existing turn request, engine-client contract checks, and `TurnCommandService` to pass and persist typed payloads. Matching idempotency retries must compare the submitted build payload; rejected, stale, unavailable, or malformed commands must write no partial history. *Done when:* Laravel feature tests cover all command payload shapes, owner isolation, active human-seat derivation, engine rejection or unavailability, invalid engine responses, payload-aware idempotency and key conflicts, stale sequences, transaction rollback, atomic state/event/snapshot updates, and resource privacy.
- [x] **Step 5 - Build replay presentation** - pass state-v3 city positions from the replay projection into `BoardSvg`, render them as a distinct piece using existing board styling, and describe each build event using only public seat and location data. *Done when:* browser coverage proves a city replaces its settlement visually, roads and settlements still render in Classic and Illustrated modes, build events have readable descriptions, and no private resource inventory appears in public event text.
- [x] **Step 6 - Real-stack build smoke** - extend `scripts/compose-observer-smoke.sh` with a deterministic, resource-backed legal build submitted through the real turn-command API. *Done when:* the smoke proves the API response, ordered command/event history, updated state-v3 snapshot, owner resource view, and replayed board all agree across React, Laravel, Go, and PostgreSQL, then removes the temporary game and revokes its token.

## Files / areas

- `services/game-engine/internal/execution/` - typed build commands, legality, costs, state transitions, and domain tests. Prefer a focused building file over further growth of `turns.go` if it keeps the transition logic reviewable.
- `services/game-engine/internal/httpapi/turn_commands.go` and its tests - request payload decoding, command dispatch, and versioned event serialization.
- `apps/api/app/Http/Requests/Api/V1/SubmitTurnCommandRequest.php` - command-specific payload validation.
- `apps/api/app/Services/TurnCommandService.php` and `GameEngineClient.php` - payload forwarding, engine response validation, idempotency comparison, and atomic persistence.
- `apps/api/tests/Feature/GameTurnCommandTest.php` and `GameEngineClientTest.php` - authorization, validation, persistence, rejection, and contract coverage.
- `apps/web/src/features/replay/GameObserver.tsx` and `publicReplayState.ts` - build-event descriptions and replay player structures.
- `apps/web/src/features/board/BoardSvg.tsx` and `apps/web/src/App.css` - city rendering that follows the current piece treatment.
- `apps/web/e2e/game-observer.spec.ts` and `scripts/compose-observer-smoke.sh` - replay rendering and real-stack evidence.

## Data / contracts

- Keep canonical state at `state-v3`. It already carries each player's resources, settlements, roads, and cities; no schema migration or new inventory fields are needed. Derive remaining physical pieces from the existing structure arrays.
- Keep the owner-facing endpoint `POST /api/v1/games/{game}/turn-commands`, response envelope `turn-command-v1`, Go endpoint `/v1/turns/command`, and replay envelope `replay-v1`. Add command variants without changing existing roll or end-turn payloads.
- The owner-facing request retains `expected_command_sequence`, a required `Idempotency-Key` header, `command_type`, and `payload`. Sequences remain decimal strings in the Laravel API. The command endpoint accepts build payloads only for the matching build command type; roll and end-turn continue to require `{}`.
- Build command payloads are strict JSON objects:
  - `build_road.v1`: `{ "road_edge_id": "edge:..." }`
  - `build_settlement.v1`: `{ "settlement_vertex_id": "vertex:..." }`
  - `upgrade_city.v1`: `{ "settlement_vertex_id": "vertex:..." }`
- Build actions are accepted only in `phase: normal_turn`, `turn_phase: action`, for the active human seat owned by the authenticated user. They are unavailable during `awaiting_roll`, `robber_required`, setup, or an AI seat's turn. Multiple successful build commands may occur during one action phase, each as its own command and snapshot.
- A legal transition deducts its exact cost and updates one player's structure arrays atomically. A city upgrade removes its vertex from `settlements` and adds it to `cities`. Failed transitions leave the input state unchanged.
- Each successful build emits one public, ordered event with the acting seat and board location, and no resource balance or private resource delta:
  - `road_built.v1`: `{ "seat_number": n, "road_edge_id": "edge:..." }`
  - `settlement_built.v1`: `{ "seat_number": n, "settlement_vertex_id": "vertex:..." }`
  - `city_upgraded.v1`: `{ "seat_number": n, "settlement_vertex_id": "vertex:..." }`
- Road, settlement, and city costs and piece limits follow the [official CATAN base-game rules](https://www.catan.com/sites/default/files/2021-07/catan-25th-rules_eng-200313.pdf). Settlement distance checks include both settlements and cities: no occupied building vertex may be one edge away from the proposed settlement. A new settlement vertex must be an endpoint of an own road. A road's connection endpoint must touch the player's existing road or own settlement/city and cannot be occupied by an opponent's building; an opponent building at the other endpoint blocks future continuation through that vertex.
- `GameReplayProjection` already exposes public road, settlement, and city locations in state-v3 frames and keeps resources in the viewer-private projection. Preserve that boundary; do not expose canonical state or resource totals through public build events.
- Scoring and awards are intentionally not updated here. Feature 10 owns victory scoring and Longest Road.

## Testing

- Go: add domain coverage for all build costs, board-topology legality, piece limits, multiple actions in one action phase, deterministic ordered events, and rejected transitions without mutation. Run `cd services/game-engine && go test ./...`.
- Go HTTP: cover typed payload schemas, malformed requests, command/seat/phase errors, and serialization for each new public event.
- Laravel: add feature coverage for exact payload validation, owner-scoped lookup, server-derived seat and state, engine rejection or protocol failure, payload-aware idempotency, stale sequence conflicts, transaction rollback, atomic persistence, and privacy. Run `cd apps/api && composer test` and `cd apps/api && vendor/bin/pint --dirty --format agent` after PHP changes.
- React: add focused observer/board browser coverage for event descriptions, city rendering, and preserving Classic and Illustrated appearances. Run `cd apps/web && npm run lint`, `cd apps/web && npm run build`, and the focused Playwright observer tests.
- Integration: run `COMPOSE_FILE=compose.yaml:compose.dev.yaml scripts/compose-observer-smoke.sh` after extending it to persist a funded legal build through the live stack.
- No manual build-control walkthrough is available until Feature 7b adds the human action UI; the Compose smoke covers the command path in this slice.

## Notes for the AI

- Go remains the only authority for game legality, costs, piece limits, resource deductions, state transitions, and events. Laravel validates transport and authorization, then persists Go-approved transitions. React renders the projected state and never infers legal build locations from SVG geometry.
- Derive the acting seat from the owner-scoped game and authenticated seat relation. Never accept a seat, seed, canonical state, resource count, or dice result from the caller.
- Preserve event ordering, idempotency, transaction rollback, and the owner-only resource projection. Do not include remaining resources or resource-spend balances in public events.
- Reject malformed current structure state rather than applying a build over unknown or duplicated vertex/edge IDs. A vertex cannot simultaneously hold a settlement and a city.
- Keep browser action controls, build-option enumeration, AI policy, bank/port trading, player trading, robber handling, scoring, and match completion for their planned features.
- Before changing Laravel code, read `apps/api/AGENTS.md` and follow its relevant Laravel Boost instructions.
