# QueueTix

Concert ticket sales platform built to stay correct and responsive during a "ticket war": **10,000 concurrent users** competing for limited stock, with **zero overselling**.

> 🚧 Work in progress.

## Stack

- **API**: Go (Gin), modular monolith + worker
- **Web**: Next.js, TypeScript, Tailwind
- **Data**: PostgreSQL (source of truth), Redis (virtual queue, live stock, holds)
- **Payment**: Midtrans Snap (sandbox)
- **Infra**: Docker Compose, Nginx, Prometheus, Grafana
- **Load test**: k6

## Repository layout

```
api/        Go API + worker
web/        Next.js frontend
infra/      Docker Compose, Nginx, Prometheus, Grafana
loadtest/   k6 scenarios and results
```

## Getting started

_Coming soon._

## Architecture & design decisions

_Coming soon._

## Load test results

_Coming soon._
