# 0004 — Telemetry leaves generated apps by stdout logs and OTLP push only

- Status: Accepted
- Date: 2026-12-21

## Context

Generated Go, Rust, and Next.js apps need logs, metrics, and traces that any
backend can ingest. OpenTelemetry offers several ways out of the process:
- OTLP push for traces, metrics, and logs;
- a Prometheus pull endpoint for metrics;
- stdout for logs.

Every extra path has to be built and tested in three stacks. The non-OTLP
exporters are less mature: Go's Prometheus exporter and OTLP log exporter are
pre-1.0, and Rust's Prometheus exporter is beta.

## Decision

- **Logs** go to stdout as JSON lines only. They carry `trace_id` and `span_id`
  when tracing is active. There is no OTLP log export.
- **Traces and metrics** are pushed over OTLP only. There is no Prometheus
  `/metrics` endpoint or second listener.
- Export is off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set.

## Consequences

- Each stack has one export path to test.
- There is no extra port to keep off the public internet, and no `/metrics`
  route to exempt from rate limits.
- Short-lived processes (migrations, scheduled jobs, scale-to-zero instances)
  report their metrics before they exit.
- Prometheus users enable Prometheus 3's OTLP receiver or run an OpenTelemetry
  Collector. Existing scrape-only setups need that one change.
- A collector, not the app, ships logs. Log retention and routing stay
  platform concerns.
- Adding Prometheus pull or OTLP logs later is additive, but it needs a new
  ADR, and both stacks must keep producing identical metric names.

See [smokeforge-registry#33](https://github.com/BoatengPeter/smokeforge-registry/issues/33).
