#!/usr/bin/env python3
"""Metrics of a simulated web shop, the custom example model's data (stack/models/custom/online-shop.yaml).

Every service gets requests every second; Prometheus scrapes /metrics every 15 s:
  shop_requests_total{service, code}                 requests, code "200" or "500"
  shop_request_duration_seconds_bucket{service, le}  latency histogram (histogram_quantile for the p95)
  shop_queue_messages{queue="orders"}                the order queue's backlog
  shop_cache_hit_ratio{service="cache"}              the cache's hit ratio, percent

Control (scripts/test/custom-demo.sh wraps it):
  GET  /services                                     every service's knobs, as JSON
  POST /services/<name>?state=healthy|degraded|unhealthy[&minutes=N]
  POST /services/<name>?errors=<percent>&latency=<p95 ms>&rate=<requests/s>[&minutes=N]
  POST /reset                                        every service healthy
A state sets the knobs to that state's values; minutes makes the service healthy again after N minutes.
Standard library only; the state lives in memory, so a restart makes everything healthy.
"""
import json
import math
import random
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

PORT = 9188

# Service: requests/s and healthy p95 latency (ms). The model's thresholds are 2.5x (Degraded) and 10x (Unhealthy)
# the healthy p95; the states below set 4x and 15x, so each lands well inside its band.
SERVICES = {
    # The user flows, measured where they enter the shop
    "checkout": (12, 250),
    "search": (25, 150),
    "reporting": (10, 400),
    # The services behind them
    "web": (40, 80),
    "orders-api": (15, 180),
    "catalog-api": (30, 120),
    "queue": (15, 20),
    "storage": (35, 30),
    "cache": (60, 4),
    "payment-gateway": (12, 200),
    "fraud-check": (12, 150),
    # The nested demo set (stack/models/custom/nested/): the leaf services of its models
    "chat-endpoint": (8, 600), "chat-gateway": (8, 120), "chat-model": (8, 1500),
    "partner-calls": (10, 200), "partner-app": (10, 150),
    "search-requests": (20, 250), "lookup-requests": (25, 150), "purchase-requests": (8, 350),
    "storefront-site": (40, 100), "storefront-app": (40, 90), "catalog-db": (35, 25), "storefront-mail": (5, 300),
    "gateway-search": (20, 180), "gateway-lookup": (25, 100), "gateway-orders": (10, 220), "gateway-app": (50, 70),
    "search-queries": (20, 120), "lookup-queries": (25, 60), "search-app": (45, 80),
    "order-baskets": (12, 90), "order-orders": (10, 160), "order-reports": (4, 500), "order-app": (26, 100),
    "catalog-app": (35, 60),
}
# Error rate (%) and latency factor per state; thresholds: Degraded > 1 %, Unhealthy > 5 %
STATES = {"healthy": (0.2, 1), "degraded": (3, 4), "unhealthy": (12, 15)}
# Gauges per state: queue backlog (Degraded > 500, Unhealthy > 2000), cache hit ratio (Degraded < 80, Unhealthy < 50)
QUEUE = {"healthy": 5, "degraded": 800, "unhealthy": 4000}
HIT_RATIO = {"healthy": 96, "degraded": 70, "unhealthy": 35}

# Latency buckets in seconds, 1-2-3-5-7.5 per decade from 1 ms to 75 s: close enough for histogram_quantile's
# interpolation to keep a healthy p95 well below the Degraded threshold
BUCKETS = [round(m * 10**e, 4) for e in range(-3, 2) for m in (1, 2, 3, 5, 7.5)]
# Lognormal spread: the p95 is exp(1.645 * SIGMA) times the median
SIGMA = 0.3
P95_FACTOR = math.exp(1.645 * SIGMA)

lock = threading.Lock()


class Service:
    def __init__(self, name, rate, p95):
        self.name = name
        self.base_p95 = p95
        self.ok = 0
        self.failed = 0
        self.due = 0.0  # failures owed at the error rate, so each minute's rate stays at the knob
        self.buckets = [0] * len(BUCKETS)
        self.count = 0
        self.sum = 0.0
        self.set_state("healthy", base_rate=rate)

    def set_state(self, state, base_rate=None):
        errors, factor = STATES[state]
        self.state = state
        self.errors = errors
        self.latency = self.base_p95 * factor
        if base_rate is not None:
            self.rate = base_rate
        self.until = None

    def knobs(self):
        return {
            "state": self.state,
            "errors": self.errors,
            "latency": self.latency,
            "rate": self.rate,
            "until": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(self.until)) if self.until else None,
        }

    def tick(self, seconds):
        # Requests this second (±20 %), the error rate's share of them failing (carried over, not drawn: at 10 req/s
        # random failures put a [1m] window outside its state's band), latency lognormal around the p95 knob
        n = max(0, round(self.rate * seconds * random.uniform(0.8, 1.2)))
        self.due += n * self.errors / 100
        failed = min(n, int(self.due))
        self.due -= failed
        self.failed += failed
        self.ok += n - failed
        median = self.latency / 1000 / P95_FACTOR
        for _ in range(n):
            d = median * math.exp(random.gauss(0, SIGMA))
            self.count += 1
            self.sum += d
            for i, le in enumerate(BUCKETS):
                if d <= le:
                    self.buckets[i] += 1


services = {name: Service(name, *v) for name, v in SERVICES.items()}


def simulate():
    last = time.monotonic()
    while True:
        time.sleep(1)
        now = time.monotonic()
        with lock:
            for s in services.values():
                if s.until and time.time() >= s.until:
                    s.set_state("healthy")
                s.tick(now - last)
        last = now


def metrics():
    out = [
        "# HELP shop_requests_total Requests served, by service and status code.",
        "# TYPE shop_requests_total counter",
    ]
    with lock:
        for s in services.values():
            out.append(f'shop_requests_total{{service="{s.name}",code="200"}} {s.ok}')
            out.append(f'shop_requests_total{{service="{s.name}",code="500"}} {s.failed}')
        out += [
            "# HELP shop_request_duration_seconds Request latency, by service.",
            "# TYPE shop_request_duration_seconds histogram",
        ]
        for s in services.values():
            for le, c in zip(BUCKETS, s.buckets):
                out.append(f'shop_request_duration_seconds_bucket{{service="{s.name}",le="{le:g}"}} {c}')
            out.append(f'shop_request_duration_seconds_bucket{{service="{s.name}",le="+Inf"}} {s.count}')
            out.append(f'shop_request_duration_seconds_sum{{service="{s.name}"}} {s.sum:.6f}')
            out.append(f'shop_request_duration_seconds_count{{service="{s.name}"}} {s.count}')
        # A custom state (knobs set manually) keeps the gauges healthy
        backlog = QUEUE.get(services["queue"].state, QUEUE["healthy"])
        hits = HIT_RATIO.get(services["cache"].state, HIT_RATIO["healthy"])
    out += [
        "# HELP shop_queue_messages Messages waiting in the queue.",
        "# TYPE shop_queue_messages gauge",
        f'shop_queue_messages{{queue="orders"}} {round(backlog * random.uniform(0.8, 1.2))}',
        "# HELP shop_cache_hit_ratio Cache hits, percent of lookups.",
        "# TYPE shop_cache_hit_ratio gauge",
        f'shop_cache_hit_ratio{{service="cache"}} {hits + random.uniform(-2, 2):.1f}',
    ]
    return "\n".join(out) + "\n"


class Handler(BaseHTTPRequestHandler):
    def reply(self, code, body, content_type="application/json"):
        data = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def state(self):
        with lock:
            return json.dumps({n: s.knobs() for n, s in services.items()}, indent=2) + "\n"

    def do_GET(self):
        path = urlparse(self.path).path
        if path == "/metrics":
            self.reply(200, metrics(), "text/plain; version=0.0.4")
        elif path in ("/", "/services"):
            self.reply(200, self.state())
        else:
            self.reply(404, '{"error": "not found"}\n')

    def do_POST(self):
        url = urlparse(self.path)
        q = {k: v[-1] for k, v in parse_qs(url.query).items()}
        if url.path == "/reset":
            with lock:
                for s in services.values():
                    s.set_state("healthy")
            return self.reply(200, self.state())
        name = url.path.removeprefix("/services/")
        if not url.path.startswith("/services/") or name not in services:
            return self.reply(404, json.dumps({"error": f"unknown service {name!r}", "services": list(services)}) + "\n")
        try:
            state = q.get("state", "").lower()
            if state and state not in STATES:
                raise ValueError(f"state must be one of {', '.join(STATES)}")
            knobs = {k: float(q[k]) for k in ("errors", "latency", "rate", "minutes") if k in q}
            if any(not 0 <= v < math.inf for v in knobs.values()) or knobs.get("errors", 0) > 100:
                raise ValueError("errors is 0-100; latency, rate and minutes not negative")
        except ValueError as e:
            return self.reply(400, json.dumps({"error": str(e)}) + "\n")
        with lock:
            s = services[name]
            if state:
                s.set_state(state)
            for k in ("errors", "latency", "rate"):
                if k in knobs:
                    setattr(s, k, knobs[k])
            if not state and {"errors", "latency"} & knobs.keys():
                s.state = "custom"
            s.until = time.time() + knobs["minutes"] * 60 if knobs.get("minutes") else None
        self.reply(200, json.dumps({name: s.knobs()}, indent=2) + "\n")

    def log_message(self, fmt, *args):
        # Only the control calls, not every scrape
        if not self.path.startswith("/metrics"):
            super().log_message(fmt, *args)


if __name__ == "__main__":
    threading.Thread(target=simulate, daemon=True).start()
    print(f"custom-demo: http://0.0.0.0:{PORT}/metrics, control at /services", flush=True)
    ThreadingHTTPServer(("", PORT), Handler).serve_forever()
