# Circuit Weave

Circuit Weave is an embeddable circuit editor and step-by-step teaching toolkit. The Go package and CLI operate on the same project model as the browser renderer. Eight original examples include a switched LED, a four-layer board, an RC step response, a voltage divider, an XOR experiment, an eight-channel indicator board, a 555 oscillator and a clock divider.

## Try it

Use Go 1.24 or newer. The Go module has no external dependencies.

```sh
go run ./cmd/weave -gallery -out gallery.html
go run ./cmd/weave -example layers -steps -out layers.json
go run ./cmd/weave -example led -apply '[{"op":"set","id":"R1","value":470}]' -check
go run ./cmd/weave -example led -export kicad_pcb -out led.kicad_pcb
go run ./cmd/weave -in led.kicad_pcb -export easyeda_pcb -out led.json
```

Open `gallery.html` in a browser. It is self-contained and starts on the final result. Pick any row to jump directly to its completed state. Next plays a single action at half the speed of live editing. Cursor motion takes 1.30 seconds and the overlay finishes after 1.72 seconds. Rapid clicks prepare independent animations without waiting for the previous one. The copper selector isolates a single layer. Toggle layer names to combine layers, or restore all copper. The 2D and 3D views hide geometry on deselected faces, retain pads that pass through visible layers, and limit the displayed via barrel to the selected span. Replay and navigation never run a model or modify a project.

## Embed the core

```go
design := weave.Example("led")
history := weave.Start(design)
err := history.Record("student", "Set R1", weave.Command{
    Op: "set", ID: "R1", Value: 470,
}, nil)
if err != nil { return err }
input := weave.Stimulus{Switches: map[string]bool{"SW1": true}}
return history.Record("student", "Close SW1", weave.Command{Op: "simulate"}, &input)
```

Use `ValidateStimulus` to preflight a model, its input channels and sample budget without computing measurements. It does not guarantee convergence. Use `Apply` for transactional edits, `Check` for board checks, `Compare` for endpoint partitions, `MatchBOM` for material reconciliation and `Simulate` for measurements. Coordinates are millimetres and component parameters use SI units. Component IDs and pin numbers form references such as `R1.2`. Pin nets describe the intended circuit. Copper connectivity is checked independently.

`web.Files` contains browser ES modules. Serve it under a same-origin URL. Import `CircuitView` from `view.mjs` for an interactive canvas. Call `view.animate(tape, step, signal, {replay: true})` to use the same replay timing in a custom editor. Import `review` from `review.mjs` with `review.css` for a full player. Call `destroy()` when unmounting. `web.Gallery` produces a standalone HTML export. The library does not collect student identities, call model providers or require a cloud account.

## Building and replaying a lesson

Use `NewBuilder(target)` for an additive drawing lesson. Call `Add(stage, title, detail, command, indices...)` with zero-based object indices from the target. Set the outline, layers and rules before placing components. Define the networks after placing their terminals, and add each wire, via, track and zone once. A continuous path can group same-width segments from one net and layer. `Finish` accepts final check, simulation or inspection steps. Verify the complete tape before distributing it.

A tape with `build` stores a blank start and a final project, an appearance index for each feature, and a digest and revision per step. `Tape.At(n)` reconstructs a state and checks its digest. `projectAt(tape,n)` and `checkConstruction(tape)` support synchronous display in the browser. The browser checks the timeline and geometry. Use Go for full digest verification. Keep this tape read-only. To practice on a step, call `At(n)`, handle its error, then pass the resulting project to `Start`. Ordinary editable tapes still support `Record`, undo, redo and `Prefix`.

When the host restores a trusted snapshot, append a successful `restore` step with its project hash and any saved stimulus, solution and report. Increment the revision only if the project hash changes. `Step.IsRestore()` also recognizes undo and redo of that action. A restore that changes only switch settings or measurement results is still reversible. During playback, the restored step bounds the search for earlier measurements on the same revision.

A user-confirmed `clear` command resets an editable project to the default outline, stack and rules, preserving the title and source notes. The previous board remains available in history. One undo restores its diagram, switch settings, existing measurement and design check. Redo returns to the blank board without those readings. The host must request confirmation, check the actor and guard against stale heads. A recording rejects an agent-initiated clear. For interactive wiring, expose `onLink(start,end,position)` on `CircuitView`. A drag starts on the nearest eligible pin. Use `connect` for symbols or `track` with `from`, `to`, `layer` and a path from the source pad centre to the destination centre. The latter assigns unconnected terminals and routes each leg together in a single reversible edit. Distinct existing nets cannot be implicitly merged. A drag over the body moves the component. Shift-drag pans.

## Browser execution

To run the same numerical core locally, build the Wasm adapter and load the matching Go runtime in an isolated web worker. The JS call returns plain data. The optional browser build is independent of the standalone read-only gallery.

```sh
GOOS=js GOARCH=wasm go build -trimpath -o weave.wasm ./cmd/wasm
go build -o weave ./cmd/weave
node web/wasm.test.mjs "$(go env GOROOT)/lib/wasm/wasm_exec.js" weave.wasm ./weave
```

After loading `wasm_exec.js`, import `start` from `web/wasm.mjs` and call `const engine = await start('/weave.wasm')`. Use `engine('example', {example:'bank'})`, `engine('inspect', {project})`, `engine('apply', {project,command})` and `engine('simulate', {project,stimulus})`. Call `engine.close()` to release the instance. The optional trigger accepts `{edge:'rising',level:3}` or a falling edge. Waveform navigation reads captured samples independently of step navigation.

## Components, reconstruction and routing

- `Library()` describes 28 teaching families, including a powered 16-channel non-inverting buffer with alternating input/output pins followed by VCC and GND. `Pack(part, source, license)` removes project identity and nets. The [component file schema](schema/package-v1.json) covers the JSON structure. `Package.Instantiate` also verifies geometry, port references, numeric limits and UTF-8 byte limits. A source and a license statement are required. Only distribute drawings you are allowed to share.
- `Part.Name` is an optional functional description alongside `ID`, `Label` and the footprint. The optional `light` value selects a red, green, amber, blue or white LED. Emission depends on simulated current. KiCad exports preserve these two optional fields as CWName and CWLight.
- A logical pin may have multiple physical landings. `Part.Pads()` returns all of them. `bind` maps a component to a supported behavioral model with an ordered list of pin numbers. Custom symbols and footprints remain editable without a model.
- `Reconstruct(project, bom)` preserves declared pin membership, groups symbols, routes orthogonal schematic connections and identifies missing information. `project.DiagramCommands(result.Project)` produces individual placement and graphical wire commands. A `wire` can only draw a net that already exists. Use `connect` to change logical connectivity. Ambiguous or dense connections can be drawn with paired net labels.
- `Optimize(project, preferVias)` tests candidate layouts and routes and rejects candidates that fail the implemented design checks. It handles small designs up to 80 components and 128 nets with further geometry limits. `refill` recomputes a teaching approximation of zone copper with keepouts and clearance. Board edits invalidate affected fills.
- A transient `Stimulus` may select up to four voltage channels including the primary probe. Use `channels` for the additional network names. `web/review.mjs` exports `readSample` and `waveCSV`. Measurements respect an optional rising or falling threshold. D and T flip-flops start low and use rising clock edges with active-high reset.
- `Thermal(project, stimulus, conditions)` estimates mean and peak dissipation from DC or a sampled transient. Specify ratings in W and V, ambient and limits in °C, and an effective assembly thermal resistance in °C/W. Linear derating uses ambient temperature. Missing thermal resistance leaves temperature unset. Ideal energy storage, LED light output, driver switching, board airflow and neighboring thermal paths need separate models. Check `Unmodeled` before interpreting the results.
- `Step.Analysis` can hold a read-only table of findings from an application. `reportTable` renders it in the browser. The first column is the reference. Each finding supplies the remaining cells. Use an empty array for a report with no findings. `Tape.Verify` checks report shape, probe data, time ordering and sample alignment. The report stays in the step history and does not change the design hash.
- The Wasm adapter also exposes `reconstruct`, `optimize`, `pack` and `instantiate`. See [the integration test](web/wasm.test.mjs) for request examples. Playback uses saved states and can show recorded task lists without executing any tool.

## Compatibility and limits

| Input | Coverage |
|---|---|
| KiCad | Modern S-expression PCB, schematic, footprint and symbol library subsets. A ZIP may contain a root schematic, its relative subsheets, a matching board and one KiCad S-expression netlist (`.net`) exported from the root. Local names are scoped to the instance. Repeated sheets need instance references. Exports flatten the schematic into one drawing with embedded symbols, wires and labels. PCB exports use the 2024 schema. |
| EasyEDA Standard | Standard edition source JSON, including common library, pad, track, via, arc, copper area, wire and label records. ZIP input accepts a matched board and schematic. Professional edition files are excluded. |
| Teaching simulation | Finite switch resistances, fixed diode drops, lumped passives, clock and sine sources, idealized logic, threshold-based timer and simplified active devices. Physical mode checks connectivity first. |

The KiCad reader preserves rotated rectangular, oval, rounded and chamfered pad geometry, selected rectangular-anchor extensions, copper offsets and castellated hole flags. A zone can store separate source fill islands as delta-encoded nanometre coordinates in `poured`. Only explicit filled polygons participate in source-pour connectivity. Geometry edits invalidate stored pours. The checker tests contact with traces and pads within its geometry budget. It does not implement every clearance, keepout, thermal relief or manufacturing test performed by a native editor. Physical simulation still requires verified fills. See the [KiCad pad format](https://dev-docs.kicad.org/en/file-formats/sexpr-intro/index.html).

The importer reports losses and rejects unsupported electrical structures where detected. KiCad hierarchy import is limited to 64 expanded instances, 16 levels and local archive members. Bus drawings need a companion `.net` exported with `kicad-cli sch export netlist` from the same drawing revision. The importer checks the root filename and pin membership, then displays the resolved endpoints. It does not preserve bus artwork or prove a netlist is current. Unsupported sheet references and conflicting global nets require resolution in the source editor. Pinless artwork is reported and omitted. Arbitrary manufacturer libraries and production copper pours need additional review. Do not use a generated file for fabrication without reopening and checking it in the target EDA. Procedural 3D shapes are teaching approximations. The solver does not model arbitrary firmware or vendor-specific silicon.

## Test

```sh
go test -count=1 ./...
go vet ./...
node --test web/playback.test.mjs web/mesh.test.mjs web/measure.test.mjs web/indexed.test.mjs web/pcb.test.mjs
KICAD_CLI=/path/to/kicad-cli go test -run 'TestKiCadCLI|TestEasyEDAIndependentReader' -count=1
KICAD_DEMOS=/path/to/kicad/demos go test -run TestVendorSamples -count=1
KICAD_SHEETS=/path/to/schematic-fixtures go test -run TestVendorSheetNetlists -count=1
KICAD_PAIR_ZIP=/path/to/eight-layer-hierarchy.zip go test -run TestKiCadVerifiedPair -count=1
```

The optional KiCad suite reopens both source and reconstructed examples, runs error-level ERC and DRC and compares the independently exported pin sets. KiCad 10 can independently import the generated EasyEDA Standard PCB files. This does not verify the vendor editor. For a hierarchy fixture, put each root and its local child drawings in a separate directory with a reference `.net` generated by `kicad-cli sch export netlist`. Vendor examples stay outside this repository.

Source specifications include [KiCad file formats](https://dev-docs.kicad.org/en/file-formats/) and [EasyEDA Standard](https://docs.easyeda.com/en/DocumentFormat/EasyEDA-Format-Standard/). See [LICENSE](LICENSE) for Apache-2.0 terms.
