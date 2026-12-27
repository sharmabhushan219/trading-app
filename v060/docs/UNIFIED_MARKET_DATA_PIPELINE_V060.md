# Unified Market Data Pipeline — Architecture v0.60

## Architecture

```text
                         provider-neutral inputs
                       /                         \\
       QuoteStreamProvider                 HistoricalCandleSource
          (quote snapshots)                   (OHLCV candles)
                 |                                  |
                 +----------- adapters -------------+
                                   |
                         internal/marketpipe
                       Event + validation + clock
                                   |
                             marketpipe.Sink
                                   |
                     PostgreSQL persistence adapter
                         /                       \\
                 market_events                  candles
                  (QUOTE)                 (HISTORICAL_CANDLE)
```

The pipeline is deliberately independent of GORM and Gin. `internal/marketpipe` depends only on the market-data contracts and stream-provider interface. The PostgreSQL adapter is in a child package and implements the pipeline sink interface. This keeps domain normalization testable without a database.

## Time semantics

- `exchange_time` is the source-market timestamp.
- Quote `received_at` is retained from the normalized quote.
- Historical candle `received_at` is assigned by the local pipeline clock when that candle is published.
- Historical candle timestamps use the existing canonical candle-start convention.
- Historical requests use a half-open range: `From` inclusive, `To` exclusive.

## Validation and delivery semantics

The stream path validates every quote as it arrives and serializes sink callbacks. It rejects provider output for instruments that were not requested. A provider or sink error stops ingestion when the provider honors callback errors; the pipeline also preserves the callback error if a provider returns without propagating it.

The historical path fetches a bounded provider response, validates all candles before the first write, rejects instrument/interval mismatches and duplicate timestamps, sorts by timestamp, then publishes in chronological order. The sink performs one persistence call per event; a database failure after earlier writes can therefore produce a partial import. The returned `Result` reports both read and published counts.

## Persistence mapping

| Canonical event kind | PostgreSQL destination | Persistence behavior |
|---|---|---|
| `QUOTE` | `market_events` | Append normalized quote event and JSONB payload |
| `HISTORICAL_CANDLE` | `candles` | Insert final historical candle; existing identity is not overwritten |

Quote-derived candle aggregation remains a separate transformation from quote events and keeps `volume_status=UNAVAILABLE`. This is distinct from historical candles whose volume is supplied by their source.

## Extension points

New read-only providers can implement the existing `QuoteStreamProvider` or `HistoricalCandleSource` interfaces and reuse the same pipeline. New sinks can implement `marketpipe.Sink` without changing provider packages. No order interface exists in this contract.
