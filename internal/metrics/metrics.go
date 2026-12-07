// Package metrics keeps the service's Prometheus metrics: HTTP requests, ERiC calls and ERiC's job queue.
package metrics

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Results of an ERiC call.
const (
	ResultOK        = "ok"
	ResultRejected  = "rejected"
	ResultFailed    = "failed"
	ResultCancelled = "cancelled"
)

// maxCodes bounds the code label of eric_rest_data_set_results_total; codes seen after that count as "other".
const maxCodes = 100

// Metrics is safe for concurrent use. A nil *Metrics records nothing.
type Metrics struct {
	registry *prometheus.Registry

	requests        *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
	calls           *prometheus.CounterVec
	callDuration    *prometheus.HistogramVec
	dataSetResults  *prometheus.CounterVec
	waiting         prometheus.Gauge
	running         prometheus.Gauge
	waited          prometheus.Histogram

	mu    sync.Mutex
	codes map[int32]bool
}

func New() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "eric_rest_http_requests_total",
			Help: "HTTP requests by route, method and status.",
		}, []string{"route", "method", "status"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "eric_rest_http_request_duration_seconds",
			Help:    "Time to answer an HTTP request, by route and method.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60},
		}, []string{"route", "method"}),
		calls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "eric_rest_eric_calls_total",
			Help: "ERiC calls by operation and result: ok, rejected (ERiC returned an error code), failed or cancelled (the request ended while the call waited in the queue).",
		}, []string{"operation", "result"}),
		callDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "eric_rest_eric_call_duration_seconds",
			Help:    "Time an ERiC call took, waiting in the queue included, by operation.",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60},
		}, []string{"operation"}),
		dataSetResults: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "eric_rest_data_set_results_total",
			Help: "Return codes of ERiC's processing of a data set on the /data-sets routes; 0 is success.",
		}, []string{"code"}),
		waiting: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "eric_rest_eric_queue_waiting",
			Help: "ERiC jobs waiting for ERiC's thread.",
		}),
		running: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "eric_rest_eric_queue_running",
			Help: "ERiC jobs running, 0 or 1.",
		}),
		waited: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "eric_rest_eric_queue_wait_seconds",
			Help:    "Time an ERiC job waited in the queue before it ran or was given up.",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60},
		}),
		codes: map[int32]bool{},
	}
	m.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.requests, m.requestDuration, m.calls, m.callDuration, m.dataSetResults, m.waiting, m.running, m.waited,
	)
	return m
}

// Handler serves the metrics in Prometheus' text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Request counts one answered HTTP request. route is the matched pattern, never the raw path.
func (m *Metrics) Request(route, method string, status int, d time.Duration) {
	if m == nil {
		return
	}
	m.requests.WithLabelValues(route, method, strconv.Itoa(status)).Inc()
	m.requestDuration.WithLabelValues(route, method).Observe(d.Seconds())
}

// Call counts one ERiC call.
func (m *Metrics) Call(operation, result string, d time.Duration) {
	if m == nil {
		return
	}
	m.calls.WithLabelValues(operation, result).Inc()
	m.callDuration.WithLabelValues(operation).Observe(d.Seconds())
}

// DataSetResult counts one return code of ERiC's processing of a data set.
func (m *Metrics) DataSetResult(code int32) {
	if m == nil {
		return
	}
	label := "other"
	m.mu.Lock()
	if m.codes[code] || len(m.codes) < maxCodes {
		m.codes[code] = true
		label = strconv.FormatInt(int64(code), 10)
	}
	m.mu.Unlock()
	m.dataSetResults.WithLabelValues(label).Inc()
}

// Enqueued, Started, Abandoned and Finished follow a job through ERiC's queue; they make Metrics an eric.Observer.
func (m *Metrics) Enqueued() {
	if m != nil {
		m.waiting.Inc()
	}
}

func (m *Metrics) Started(waited time.Duration) {
	if m != nil {
		m.waiting.Dec()
		m.running.Inc()
		m.waited.Observe(waited.Seconds())
	}
}

func (m *Metrics) Abandoned(waited time.Duration) {
	if m != nil {
		m.waiting.Dec()
		m.waited.Observe(waited.Seconds())
	}
}

func (m *Metrics) Finished() {
	if m != nil {
		m.running.Dec()
	}
}
