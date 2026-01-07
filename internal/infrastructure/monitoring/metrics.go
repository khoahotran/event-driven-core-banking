package monitoring

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Business Metrics
	MoneyInTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "banking_money_in_total",
		Help: "Total amount of money deposited",
	})
	MoneyOutTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "banking_money_out_total",
		Help: "Total amount of money withdrawn",
	})
	FraudDetectedTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "banking_fraud_detected_total",
		Help: "Total number of fraud incidents detected",
	})

	// HTTP Metrics
	HttpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Duration of HTTP requests",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path", "status"})
)

// Middleware for Gin
func PrometheusMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		timer := prometheus.NewTimer(prometheus.ObserverFunc(func(v float64) {
			status := strconv.Itoa(c.Writer.Status())
			HttpRequestDuration.WithLabelValues(c.Request.Method, c.FullPath(), status).Observe(v)
		}))
		defer timer.ObserveDuration()
		c.Next()
	}
}
