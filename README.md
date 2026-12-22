# codemole

**codemole** is a CLI and desktop tool that traces an API endpoint or a function/method through your source code and generates sequence and class/flow diagrams.

---

## How it works

1. **Find** — Locates the entry point in the codebase. codemole supports two modes:
   - Endpoint mode: locate an HTTP handler using framework-specific patterns (Spring annotations, FastAPI decorators, Gin route registrations).
   - Function mode: locate a function or method by name inside a given class/package/module (see "Function mode" below).
2. **Parse** — For Java projects, launches an external Java parser (`java -jar java-parser.jar <source-root>`) as a subprocess. The parser performs AST analysis and writes a structured JSON document to stdout. codemole reads and deserializes this JSON into a unified Intermediate Representation (IR).
3. **Traverse** — Builds a call graph from the IR and performs a BFS walk starting from the matched handler/function, skipping symbols loaded from an SQLite database (stdlib, framework helpers).
4. **Generate** — Produces a Mermaid sequence diagram source and Graphviz DOT sources for class/flow/component/dependency diagrams.
5. **Render** — Uses built-in Go SVG renderers; calls `dot` (Graphviz) for class/flow diagrams when available, falling back to built-in rendering otherwise. Also writes self-contained HTML viewers with pan/zoom support.

For Java projects that use interfaces (Spring `@Controller` + implementation class, OpenAPI-generated stubs, Feign clients, etc.), codemole detects that the matched class is an interface, finds the concrete implementation, and builds the call graph from the real business logic. The same resolution is attempted when a function inside an interface is targeted.

---

## Supported languages and frameworks

| Language | Framework | Patterns recognized |
|----------|-----------|---------------------|
| `java`   | Spring Boot | `@GetMapping`, `@PostMapping`, `@PutMapping`, `@DeleteMapping`, `@PatchMapping`, class-level `@RequestMapping` prefix |
| `python` | FastAPI     | `@app.get/post/put/delete/patch(...)`, `@router.*(...)` |
| `go`     | Gin         | `r.GET/POST/PUT/DELETE/PATCH(...)`, named group routes |

---

## Prerequisites

| Dependency | Required for | Minimum version |
|------------|-------------|-----------------|
| [Go](https://go.dev/dl/) | Building the CLI and Windows desktop client | 1.26.0 |
| [Java JDK](https://adoptium.net/) | Analyzing Java projects (`--lang java`) | 17 |
| [Maven](https://maven.apache.org/) | Building the Java parser jar (one-time) | 3.6 |
| [Graphviz](https://graphviz.org/) | Class/flow diagram SVG (optional) | any recent |

Java 17+ is needed to analyze Java projects. Maven is needed only when building the Java parser JAR. Python is needed for Python normalization. The Go normalizer is bundled in release packages as `go-normalize.exe`, so Go is not a parser runtime prerequisite for packaged Go analysis. Graphviz is optional; built-in Go renderers are used as fallback. The desktop client is Windows-only.

---

## Installation

Build and package locally with Go; these workflows use cached Go modules only and do not install toolchains or download dependencies:

```powershell
$env:GOPROXY = 'off'
go test ./...
go build ./...
New-Item -ItemType Directory -Force target/release | Out-Null
go build -o target/release/codemole.exe ./cmd/codemole
```

For a Windows release package, use `make package` (requires GNU Make). It includes the CLI, Windows desktop and manifest, Python normalizer source, Go normalizer source and `go-normalize.exe`; if the Java parser JAR has already been built, it is included too. Build it first with `make java-parser` to include it. Java analysis requires Java 17+ and that JAR; Python analysis requires Python 3. Go analysis runs the bundled normalizer without a Go installation. The package preserves the `parsers/python/` and `parsers/go/` layout for source fallback. No parser implementation is changed by packaging.

For a Windows executable-only build without parser payloads, use:

```powershell
$env:GOPROXY = 'off'; $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
go build -o target/release/codemole.exe ./cmd/codemole
go build -o target/release/codemole-desktop.exe ./cmd/codemole-desktop
Copy-Item codemole-desktop.exe.manifest target/release/codemole-desktop.exe.manifest
```

Keep both executables together: the CLI launches its sibling desktop client, and runtime data is resolved relative to the executable. The Common Controls 6 manifest sidecar is required adjacent to `codemole-desktop.exe` for the Windows UI. Launch the CLI with no arguments to open the desktop; explicit arguments stay in CLI mode. In a source checkout without a sibling CLI binary, the desktop fallback runs `go run ./cmd/codemole -- ...`.

`make install` installs the CLI to Go's `GOBIN`; on Windows it also installs the desktop client and manifest sidecar. `scripts/install.ps1` / `scripts/install.sh` install the CLI from cached Go modules. On Windows, `scripts/install-all.ps1` also installs the desktop and manifest sidecar; `scripts/install-all.sh` installs the CLI only because the desktop is Windows-only. These scripts do not download toolchains. Use `make java-parser` to build the separate Java parser when required.

---

## Usage

codemole now supports two entry points:

- CLI mode: pass arguments to `codemole`
- Desktop frontend: run `codemole` without arguments, or launch `codemole-desktop` directly

### CLI mode

```text
codemole --lang <LANG> [--endpoint <PATH> | --funcion <NAME>]
         [--path <DIR>] [--output <DIR>] [--db <FILE>]
         [--java-parser <JAR>] [--clase <NAME>] [--paquete <NAME>] [--modulo <NAME>]
```

The CLI requires exactly one tracing mode:

- `--endpoint` to trace an HTTP handler
- `--funcion` to trace a specific function or method

Run the CLI directly during development:

```bash
go run ./cmd/codemole --lang java --endpoint /api/users --path ./my-spring-project
```

### Desktop frontend

When `codemole` is executed without arguments, it tries to launch the companion desktop binary `codemole-desktop` from the same directory.

```bash
# Build both Windows binaries and the manifest sidecar
make package

# Launch the desktop frontend from the built binary pair
./target/release/codemole.exe
```

The Go desktop target is Windows-only (`CGO_ENABLED=0`). On Windows, keep `codemole.exe`, `codemole-desktop.exe`, and `codemole-desktop.exe.manifest` in the same directory.

Inside the desktop app you can:

- Select language: `java`, `python`, `go`
- Select tracing mode: endpoint or function
- Apply one of the built-in templates. These labels appear exactly as shown in the UI:
  - `Spring - Endpoint`
  - `Spring - Funcion`
  - `FastAPI - Endpoint`
  - `FastAPI - Funcion`
  - `Gin - Endpoint`
  - `Gin - Funcion`
- Fill the mode-specific fields:
  - Java function mode: `--clase` and `--paquete`
  - Python function mode: `--clase` and `--modulo`
  - Go function mode: `--modulo`
- Configure optional paths for `--output`, `--db`, and `--java-parser`
- Run codemole and inspect stdout/stderr in the integrated log panel

If you pass arguments to `codemole`, it stays in CLI mode and does not open the desktop frontend.

### Options

| Flag | Description | Notes |
|------|-------------|-------|
| `--lang` | Language/framework: `java` \| `python` \| `go` | required |
| `--endpoint` | API endpoint to trace, e.g. `/api/users` | Mutually exclusive with `--funcion`. Use for endpoint-mode tracing |
| `--funcion` | Function or method name to trace | Mutually exclusive with `--endpoint`. Use for function-mode tracing |
| `--clase` | Class name (used with `--funcion` for Java and Python) | Required for Java and Python when using `--funcion` |
| `--paquete` | Package name (used with `--funcion` for Java) | Required for Java when using `--funcion` |
| `--modulo` | Module name (used with `--funcion` for Python and Go) | Required for Python and Go when using `--funcion` |
| `--path` | Root directory of the source code to analyze | `.` (current dir) |
| `--output` | Base output directory; a sub-folder named after the endpoint or function is created inside | OS temp dir |
| `--db` | Path to the skip-symbols SQLite database (created on first run) | `<exe-dir>/symbols.db` |
| `--java-parser` | Path to `java-parser.jar` (used for CFG-enriched Java sequence diagrams) | `./parsers/java/target/java-parser.jar` |

### Examples

Endpoint mode:

```bash
# Java / Spring Boot (endpoint mode)
codemole --lang java \
         --endpoint /api/users \
         --path ./my-spring-project \
         --java-parser ./parsers/java/target/java-parser.jar \
         --output ./diagrams

# Python / FastAPI (endpoint mode)
codemole --lang python --endpoint /items/{id} --path ./my-fastapi-project --output ./diagrams

# Go / Gin (endpoint mode)
codemole --lang go --endpoint /health --path ./my-gin-project --output ./diagrams
```

Function mode (finds a specific function/method instead of an HTTP handler):

```bash
# Java: require --clase and --paquete
codemole --lang java --funcion getUserById --clase UserController --paquete com.example.users --path ./my-spring-project

# Python: require --clase and --modulo
codemole --lang python --funcion get_item --clase ItemService --modulo services.items --path ./my-fastapi-project

# Go: require --modulo (module/directory name)
codemole --lang go --funcion GetHealth --modulo handlers --path ./my-gin-project
```

Path parameters are treated as wildcards in endpoint mode — `/items/{id}` matches `/items/{item_id}` in FastAPI or `/items/:id` in Gin.

Output is written to `<output>/<slug>/` where `slug` is derived from the endpoint or the function label.

---

## Debugging and troubleshooting

### Database management

codemole stores skip-symbols in SQLite so you can tweak traversal behavior without recompiling.

```powershell
# Open the database with your preferred SQLite client
sqlite3 ".\target\release\symbols.db"

# Show Java skip-symbols
SELECT symbol FROM skip_symbols
WHERE language_id = (SELECT id FROM languages WHERE name = 'java')
ORDER BY symbol;

# Remove a symbol so it can appear in diagrams
DELETE FROM skip_symbols
WHERE language_id = (SELECT id FROM languages WHERE name = 'java')
AND symbol = 'collect';
```

### Information to collect when debugging

If you still need help, capture these three artifacts:

```powershell
# Run codemole to inspect graph size and generated sequence source
target\release\codemole.exe --lang java --endpoint TicketCreationXML --path "C:\path\to\project"
Get-Content "output\TicketCreationXML\diagrams\sequence.md"
```

Those three outputs are usually enough to distinguish between detection issues, skip-symbol filtering, and definition-resolution failures.

---

### Function mode — validation rules and behavior

- If `--funcion` is provided, `--endpoint` must not be present (they are mutually exclusive).
- Java:
  - When `--endpoint` is used, `--funcion`, `--clase` and `--paquete` must not be provided.
  - When `--funcion` is used, `--clase` and `--paquete` are required and `--modulo` is invalid.
  - `find_function` locates a Java file whose `package` declaration matches `--paquete`, finds the `class` named by `--clase`, and returns the requested method definition.
- Python:
  - When `--endpoint` is used, `--funcion`, `--clase` and `--modulo` must not be provided.
  - When `--funcion` is used, both `--clase` and `--modulo` are required.
  - `find_function` locates the module by file stem matching `--modulo`, finds the class definition named by `--clase` (top-level class) and the `def` inside it.
- Go:
  - When `--endpoint` is used, `--funcion` and `--modulo` must not be combined with endpoint route parameters (finder enforces separation).
  - When `--funcion` is used, `--modulo` is required and `--clase`/`--paquete` are invalid.
  - `find_function` searches Go files inside the directory matching `--modulo` and matches either free functions (`func Name(`) or receiver methods (`func (r *Type) Name(`).

Everything else in the processing pipeline (call graph construction, BFS traversal, diagram generation and rendering) remains unchanged.

---

## Output files

Each run writes the following files inside the output sub-folder (diagram sources are stored in a `diagrams/` subfolder):

| File | Contents |
|------|----------|
| `diagrams/sequence.md` | Mermaid `sequenceDiagram` source |
| `diagrams/classflow.dot` | Graphviz DOT digraph — class diagram (Java) or call-flow (Python/Go) |
| `diagrams/component.dot` | Graphviz DOT digraph — component/module diagram |
| `diagrams/dependency.dot` | Graphviz DOT digraph — package dependency diagram |
| `diagrams/dependency_metrics.txt` | Dependency coupling/cohesion metrics |
| `sequence.svg` | Rendered SVG — sequence diagram (built-in renderer) |
| `classflow.svg` | Rendered SVG — class diagram or call-flow (`dot` if available, else built-in) |
| `component.svg` | Rendered SVG — component diagram |
| `dependency.svg` | Rendered SVG — dependency diagram |
| `sequenceViewer.html` | Self-contained HTML viewer with embedded SVG and pan/zoom |
| `classflowViewer.html` | Self-contained HTML viewer with embedded SVG and pan/zoom |
| `componentViewer.html` | Self-contained HTML viewer with embedded SVG and pan/zoom |
| `dependencyViewer.html` | Self-contained HTML viewer with embedded SVG and pan/zoom |
| `svg-pan-zoom.min.js` | Pan/zoom library used by the viewers |

---

## Project structure

```
codemole/
├── go.mod
├── cmd/
│   ├── codemole/                 # CLI and sibling desktop launcher
│   └── codemole-desktop/         # Windows-only desktop client
├── internal/                     # Go application, parser orchestration, DB and output
├── codemole-desktop.exe.manifest # Common Controls 6 activation manifest sidecar
├── viewer/
│   ├── viewer.html              # HTML viewer template (embedded at compile time)
│   └── svg-pan-zoom.min.js      # Pan/zoom library (embedded at compile time)
├── parsers/
│   ├── java/
│   │   ├── pom.xml               # Maven-built Java parser
│   │   └── src/main/java/        # Java AST/CFG parser implementation
│   ├── python/                   # Python normalizer
│   └── go/                       # Go normalizer
├── scripts/                     # Offline/local prerequisite checks and install helpers
├── Makefile                     # Go build/package/test and language-local parser targets
└── README.md
```

---

## Limitations

- Regex-based parsing — does not handle heavily minified, generated, or macro-expanded code.
- Indirect calls (reflection, dynamic dispatch beyond interface resolution) are not traced.
- Multi-module Maven/Gradle projects: implementations in a different module/jar than the interface may fall back to the interface location.
- Python: only top-level `def`/`async def` functions and class methods defined in top-level classes are traced by function-mode heuristics.
- Go: most free functions and simple receiver methods are matched; complex build systems or generated code may not be discovered by the simple directory-based module match.
