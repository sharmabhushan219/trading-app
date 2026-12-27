# Trading Gate v0.59 — React error #130 hotfix

## Cause
The dashboard bundles React 16.0.0, but the frontend source used JSX fragment syntax (`<>...</>`). TypeScript compiled those fragments to `React.Fragment`. The bundled React 16.0 runtime does not export that component, so rendering those conditional sections can throw React error #130 (invalid element type / `undefined`).

## Fix
The four fragment groups in `frontend/src/main.tsx` now use ordinary `div.compat-group` wrappers. The stylesheet sets `.compat-group { display: contents; }` so the wrapper does not create a new layout box. The embedded `internal/webapp/web/app.js` has been rebuilt from the TypeScript source.

The hotfix intentionally does not change React/ReactDOM versions, Go code, PostgreSQL configuration, migrations, or stored data.

## Apply
From the v0.59 project root (the directory containing `go.mod`), extract this ZIP over the existing project:

```bash
unzip -o ~/Downloads/Trading_Gate_v0.59_react_130_hotfix.zip -d .
```

Then rebuild and run frontend checks:

```bash
cd frontend
npm run check
npm run build
cd ..
```

Stop the existing dashboard process with Ctrl+C, then restart:

```bash
go run ./cmd/tgweb --require-database
```

Open http://127.0.0.1:8090 and perform a hard refresh in the browser (Ctrl+Shift+R). Open **Market data** and confirm the 15 persisted synthetic records appear.

## Included regression test
A frontend contract test verifies that the compiled bundle contains no `React.Fragment` reference and that the compatibility wrapper style is present.

## Scope
This fixes the confirmed React runtime compatibility issue. It does not add live market data or broker connectivity. The Market data screen continues to read persisted PostgreSQL events.
