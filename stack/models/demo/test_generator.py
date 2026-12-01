"""Tests for the metrics generator: python3 -m unittest discover stack/models/demo"""
import json
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer

import generator as g


def p95(service):
    """The p95 in ms as Prometheus' histogram_quantile estimates it from the buckets (linear in the bucket)."""
    rank = 0.95 * service.count
    lower, below = 0.0, 0
    for le, c in zip(g.BUCKETS, service.buckets):
        if c >= rank:
            return (lower + (le - lower) * (rank - below) / (c - below)) * 1000
        lower, below = le, c
    return lower * 1000


def run(name, state, seconds=60):
    """A fresh service in a state for a minute (the signals' [1m] window): its error rate (%) and p95 (ms)."""
    rate, base = g.SERVICES[name]
    s = g.Service(name, rate, base)
    s.set_state(state)
    for _ in range(seconds):
        s.tick(1)
    return s.failed * 100 / (s.ok + s.failed), p95(s), base


class StatesTest(unittest.TestCase):
    # The model's thresholds (stack/models/custom/online-shop.yaml): errors 1 % and 5 %, latency 2.5x and 10x the
    # healthy p95. Every service's state lands inside its band.
    def test_healthy(self):
        for name in g.SERVICES:
            errors, latency, base = run(name, "healthy")
            self.assertLess(errors, 1, name)
            self.assertLess(latency, 2.5 * base, name)

    def test_degraded(self):
        for name in g.SERVICES:
            errors, latency, base = run(name, "degraded")
            self.assertTrue(1 < errors < 5, f"{name}: {errors:.1f} %")
            self.assertTrue(2.5 * base < latency < 10 * base, f"{name}: {latency:.0f} ms")

    def test_unhealthy(self):
        for name in g.SERVICES:
            errors, latency, base = run(name, "unhealthy")
            self.assertGreater(errors, 5, name)
            self.assertGreater(latency, 10 * base, name)


class ControlTest(unittest.TestCase):
    def setUp(self):
        for s in g.services.values():
            s.set_state("healthy")
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), g.Handler)
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()

    def post(self, path):
        with urllib.request.urlopen(urllib.request.Request(self.url + path, method="POST")) as r:
            return json.load(r)

    def test_state_and_knobs(self):
        self.assertEqual(self.post("/services/checkout?state=unhealthy&minutes=5")["checkout"]["state"], "unhealthy")
        self.assertEqual(g.services["checkout"].errors, 12)
        self.assertIsNotNone(g.services["checkout"].until)
        knobs = self.post("/services/web?errors=7&latency=900")["web"]
        self.assertEqual((knobs["state"], knobs["errors"], knobs["latency"]), ("custom", 7, 900))
        self.post("/reset")
        self.assertEqual({s.state for s in g.services.values()}, {"healthy"})

    def test_rejects(self):
        for path in (
            "/services/nope?state=healthy",
            "/services/web?state=broken",
            "/services/web?errors=150",
            "/services/web?latency=nan",
        ):
            with self.assertRaises(urllib.error.HTTPError, msg=path):
                self.post(path)

    def test_metrics(self):
        g.services["queue"].set_state("unhealthy")
        g.services["cache"].tick(1)
        with urllib.request.urlopen(self.url + "/metrics") as r:
            text = r.read().decode()
        self.assertIn('shop_requests_total{service="cache",code="200"}', text)
        self.assertIn('shop_request_duration_seconds_bucket{service="cache",le="+Inf"}', text)
        backlog = next(line for line in text.splitlines() if line.startswith("shop_queue_messages{"))
        self.assertGreater(float(backlog.split()[-1]), 2000)


if __name__ == "__main__":
    unittest.main()
