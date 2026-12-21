package remotessh

import (
	"context"
	"time"
)

const (
	DefaultKeepAliveInterval         = 30 * time.Second
	DefaultKeepAliveTimeout          = 15 * time.Second
	DefaultKeepAliveFailureThreshold = 2
)

type RequestSender interface {
	SendRequest(name string, wantReply bool, payload []byte) (bool, []byte, error)
	Close() error
}

type KeepAliveOptions struct {
	Interval         time.Duration
	Timeout          time.Duration
	FailureThreshold int
}

func MonitorKeepAlive(ctx context.Context, sender RequestSender, options KeepAliveOptions, onFailure func(error)) {
	interval := options.Interval
	if interval <= 0 {
		interval = DefaultKeepAliveInterval
	}
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = DefaultKeepAliveTimeout
	}
	failureThreshold := options.FailureThreshold
	if failureThreshold <= 0 {
		failureThreshold = DefaultKeepAliveFailureThreshold
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	failures := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			result := make(chan error, 1)
			go func() {
				_, _, err := sender.SendRequest("keepalive@openssh.com", true, nil)
				result <- err
			}()
			var err error
			select {
			case <-ctx.Done():
				return
			case <-time.After(timeout):
				// SSH serializes global requests. A stuck request cannot be
				// retried on this transport; closing it unblocks SendRequest.
				if ctx.Err() == nil {
					_ = sender.Close()
					if onFailure != nil {
						onFailure(context.DeadlineExceeded)
					}
				}
				return
			case err = <-result:
			}
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				failures = 0
				continue
			}
			failures++
			if failures >= failureThreshold {
				if onFailure != nil {
					onFailure(err)
				}
				return
			}
		}
	}
}
