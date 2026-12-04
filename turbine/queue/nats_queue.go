package queue

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
)

type NATSStorage struct {
	nc     *nats.Conn
	js     nats.JetStreamContext
	stream string
	logger *slog.Logger
	poll   time.Duration
}

func NewNATSStorage(url string, streamName string, logger *slog.Logger) (*NATSStorage, error) {
	nc, err := nats.Connect(url)
	if err != nil {
		return nil, fmt.Errorf("nats connect: %w", err)
	}

	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("nats jetstream: %w", err)
	}

	if _, err := js.AddStream(&nats.StreamConfig{
		Name:     streamName,
		Subjects: []string{streamName + ".>"},
		Storage:  nats.FileStorage,
		MaxAge:   7 * 24 * time.Hour,
	}); err != nil {
		nc.Close()
		return nil, fmt.Errorf("nats jetstream stream setup (is JetStream enabled on the server?): %w", err)
	}

	return &NATSStorage{
		nc:     nc,
		js:     js,
		stream: streamName,
		logger: logger,
		poll:   time.Second,
	}, nil
}

func (s *NATSStorage) Close() {
	s.nc.Close()
}

func (s *NATSStorage) subjectFor(queue string) string {
	if queue == "" {
		return s.stream + ".>"
	}
	return s.stream + "." + queue
}

func (s *NATSStorage) queueFromSubject(subject string) string {
	parts := strings.SplitN(subject, ".", 2)
	if len(parts) < 2 {
		return "default"
	}
	return parts[1]
}

func (s *NATSStorage) Push(job Job) error {
	if job.Queue == "" {
		job.Queue = "default"
	}
	if job.MaxAttempts == 0 {
		job.MaxAttempts = 3
	}

	h := make(nats.Header)
	h.Set("X-Job-Type", job.Type)
	h.Set("X-Max-Attempts", strconv.Itoa(job.MaxAttempts))

	_, err := s.js.PublishMsg(&nats.Msg{
		Subject: s.subjectFor(job.Queue),
		Header:  h,
		Data:    job.Payload,
	})
	if err != nil {
		return fmt.Errorf("nats push: %w", err)
	}
	return nil
}

func (s *NATSStorage) PushDelayed(job Job, delay time.Duration) error {
	if job.Queue == "" {
		job.Queue = "default"
	}
	if job.MaxAttempts == 0 {
		job.MaxAttempts = 3
	}

	h := make(nats.Header)
	h.Set("X-Job-Type", job.Type)
	h.Set("X-Max-Attempts", strconv.Itoa(job.MaxAttempts))
	h.Set("X-Deliver-At", strconv.FormatInt(time.Now().Add(delay).Unix(), 10))

	_, err := s.js.PublishMsg(&nats.Msg{
		Subject: s.subjectFor(job.Queue),
		Header:  h,
		Data:    job.Payload,
	})
	if err != nil {
		return fmt.Errorf("nats push delayed: %w", err)
	}
	return nil
}

func (s *NATSStorage) Poll(ctx context.Context, queueFilter string, handler func(Job) error) {
	subject := s.subjectFor(queueFilter)

	sub, err := s.js.QueueSubscribe(subject, s.stream, func(msg *nats.Msg) {
		defer func() {
			if rec := recover(); rec != nil {
				if s.logger != nil {
					s.logger.Error("nats job handler panic", "recover", rec)
				}
				msg.Nak()
			}
		}()

		if s.handleDelayed(msg) {
			return
		}

		job := s.msgToJob(msg)

		if err := handler(job); err != nil {
			s.handleFailure(msg, job)
		} else {
			msg.Ack()
		}
	}, nats.ManualAck(), nats.AckWait(5*time.Minute))

	if err != nil {
		if s.logger != nil {
			s.logger.Error("nats jetstream subscribe (is JetStream enabled?)", "error", err)
		}
		return
	}

	<-ctx.Done()
	sub.Drain()
	sub.Unsubscribe()
}

func (s *NATSStorage) handleDelayed(msg *nats.Msg) bool {
	deliverAt := msg.Header.Get("X-Deliver-At")
	if deliverAt == "" {
		return false
	}
	t, err := strconv.ParseInt(deliverAt, 10, 64)
	if err != nil {
		return false
	}
	if t > time.Now().Unix() {
		delay := time.Duration(t-time.Now().Unix()) * time.Second
		msg.NakWithDelay(delay)
		return true
	}
	return false
}

func (s *NATSStorage) handleFailure(msg *nats.Msg, job Job) {
	meta, err := msg.Metadata()
	if err != nil {
		msg.Nak()
		return
	}

	if int(meta.NumDelivered) >= job.MaxAttempts {
		msg.Term()
		if s.logger != nil {
			s.logger.Error("job failed permanently",
				"type", job.Type,
				"deliveries", meta.NumDelivered,
				"max_attempts", job.MaxAttempts,
			)
		}
		dlqSubject := s.stream + ".dlq." + job.Queue
		s.js.PublishMsg(&nats.Msg{
			Subject: dlqSubject,
			Header:  msg.Header,
			Data:    msg.Data,
		})
	} else {
		msg.Nak()
	}
}

func (s *NATSStorage) msgToJob(msg *nats.Msg) Job {
	queue := s.queueFromSubject(msg.Subject)
	jobType := msg.Header.Get("X-Job-Type")
	maxAttempts, _ := strconv.Atoi(msg.Header.Get("X-Max-Attempts"))
	if maxAttempts == 0 {
		maxAttempts = 3
	}

	id := ""
	if meta, err := msg.Metadata(); err == nil {
		id = fmt.Sprintf("%d", meta.Sequence.Stream)
	}

	return Job{
		ID:          id,
		Queue:       queue,
		Type:        jobType,
		Payload:     msg.Data,
		MaxAttempts: maxAttempts,
	}
}

func (s *NATSStorage) Len(queue string) (int, error) {
	info, err := s.js.StreamInfo(s.stream)
	if err != nil {
		return 0, fmt.Errorf("nats stream info: %w", err)
	}
	if queue != "" {
		return int(info.State.Subjects[s.subjectFor(queue)]), nil
	}
	return int(info.State.Msgs), nil
}
