# Circuit Weave

Circuit Weave is an embeddable circuit editor and step-by-step teaching toolkit. The Go package and CLI operate on the same project model as the browser renderer. Seven original examples include a switched LED, a four-layer board, an RC step response, a voltage divider, an XOR experiment, an eight-channel indicator board and a 555 oscillator.

## Try it

Use Go 1.24 or newer. The Go module has no external dependencies.

```sh
go run ./cmd/weave -gallery -out gallery.html
go run ./cmd/weave -example layers -steps -out layers.json
go run ./cmd/weave -example led -apply '[{"op":"set","id":"R1","value":470}]' -check
go run ./cmd/weave -example led -export kicad_pcb -out led.kicad_pcb
go run ./cmd/weave -in led.kicad_pcb -export easyeda_pcb -out led.json
```

Open `gallery.html` in a browser. It is self-contained and starts on the final result. Pick any row to jump directly to its completed state. Next plays a single action. Rapid clicks prepare independent animations without waiting for the previous one. Replay and navigation never run a model or modify a project.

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

Use `Apply` for transactional edits, `Check` for board checks, `Compare` for endpoint partitions, `MatchBOM` for material reconciliation and `Simulate` for measurements. Coordinates are millimetres and component parameters use SI units. Component IDs and pin numbers form references such as `R1.2`. Pin nets describe the intended circuit. Copper connectivity is checked independently.

`web.Files` contains browser ES modules. Serve it under a same-origin URL. Import `CircuitView` from `view.mjs` for an interactive canvas and `review` from `review.mjs` with `review.css` for a full player. Call `destroy()` when unmounting. `web.Gallery` produces a standalone HTML export. The library does not collect student identities, call model providers or require a cloud account.

## Browser execution

To run the same numerical core locally, build the Wasm adapter and load the matching Go runtime in an isolated web worker. The JS call returns plain data. The optional browser build is independent of the standalone read-only gallery.

```sh
GOOS=js GOARCH=wasm go build -trimpath -o weave.wasm ./cmd/wasm
go build -o weave ./cmd/weave
node web/wasm.test.mjs "$(go env GOROOT)/lib/wasm/wasm_exec.js" weave.wasm ./weave
```

After loading `wasm_exec.js`, import `start` from `web/wasm.mjs` and call `const engine = await start('/weave.wasm')`. Use `engine('example', {example:'bank'})`, `engine('inspect', {project})`, `engine('apply', {project,command})` and `engine('simulate', {project,stimulus})`. Call `engine.close()` to release the instance. The optional trigger accepts `{edge:'rising',level:3}` or a falling edge. Waveform navigation reads captured samples independently of step navigation.

## Compatibility and limits

| Input | Coverage |
|---|---|
| KiCad | Modern S-expression PCB, flat schematic, footprint and symbol library subsets. Schematic exports use embedded symbols and net labels. PCB exports use the 2024 schema. |
| EasyEDA Standard | Source JSON board and schematic subsets, including common library, pad, track, via, wire and label records. ZIP input accepts a matched board and schematic. |
| Teaching simulation | Finite switch resistances, fixed diode drops, lumped passives, clock and sine sources, idealized logic, threshold-based timer and simplified active devices. Physical mode checks connectivity first. |

The importer reports losses and rejects unsupported electrical structures where detected. Hierarchical KiCad sheets, repeated pads, arbitrary manufacturer libraries and advanced copper pours require additional mapping or review. Do not use a generated file for fabrication without reopening and checking it in the target EDA. Procedural 3D shapes are teaching approximations. The solver does not model arbitrary firmware or vendor-specific silicon.

## Test

```sh
go test -count=1 ./...
go vet ./...
node --test web/playback.test.mjs web/mesh.test.mjs web/measure.test.mjs web/indexed.test.mjs web/pcb.test.mjs
KICAD_CLI=/path/to/kicad-cli go test -run TestKiCadCLI -count=1
```

The optional KiCad suite reopens each example, verifies error-level ERC and DRC and compares the independently exported pin sets. The EasyEDA round-trip suite checks internal consistency. Compatibility with every version of the vendor editor is not implied.

Source specifications include [KiCad file formats](https://dev-docs.kicad.org/en/file-formats/) and [EasyEDA Standard](https://docs.easyeda.com/en/DocumentFormat/EasyEDA-Format-Standard/). See [LICENSE](LICENSE) for Apache-2.0 terms.
