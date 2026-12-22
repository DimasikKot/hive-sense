package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
)

const (
	Topic         = "hive-telemetry-raw"
	ConsumerGroup = "hive-brain-workers"
)

type EventProcessor interface {
	ProcessEvent(ctx context.Context, event TelemetryEvent) error
}

type Consumer struct {
	reader *kafka.Reader
	svc    EventProcessor
}

func NewConsumer(brokers []string, topic string, svc EventProcessor) *Consumer {
	return &Consumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:        brokers,
			GroupID:        ConsumerGroup,
			Topic:          topic,
			StartOffset:    kafka.LastOffset,
			MinBytes:       1,
			MaxBytes:       1 << 20,
			CommitInterval: time.Second,
		}),
		svc: svc,
	}
}

func (c *Consumer) Run(ctx context.Context) {
	defer c.reader.Close()
	log.Printf("analytics consumer started, group=%s", ConsumerGroup)
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("fetch message: %v", err)
			time.Sleep(time.Second)
			continue
		}

		if err := c.ProcessMessage(ctx, msg.Value); err != nil {
			if errors.Is(err, ErrInvalidEvent) {

				log.Printf("skip invalid message at offset %d: %v", msg.Offset, err)
				if err := c.reader.CommitMessages(ctx, msg); err != nil {
					log.Printf("commit invalid message: %v", err)
				}
				continue
			}

			log.Printf("process event: %v", err)
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			log.Printf("commit offset %d: %v", msg.Offset, err)
		}
	}
}

func (c *Consumer) ProcessMessage(ctx context.Context, value []byte) error {
	var event TelemetryEvent
	if err := json.Unmarshal(value, &event); err != nil {
		return fmt.Errorf("unmarshal telemetry event: %w", ErrInvalidEvent)
	}
	return c.svc.ProcessEvent(ctx, event)
}
