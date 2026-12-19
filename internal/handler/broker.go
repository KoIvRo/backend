package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/segmentio/kafka-go"
)

type Notifier struct {
	writer *kafka.Writer
	logger *slog.Logger
}

func NewNotifierFromEnv(logger *slog.Logger) *Notifier {
	brokers := os.Getenv("KAFKA_BROKERS")
	if brokers == "" {
		brokers = "kafka:9092"
	}
	topic := os.Getenv("KAFKA_TOPIC")
	if topic == "" {
		topic = "signups"
	}
	return NewNotifier(brokers, topic, logger)
}
func NewNotifier(brokers, topic string, logger *slog.Logger) *Notifier {
	return &Notifier{writer: &kafka.Writer{Addr: kafka.TCP(brokers), Topic: topic, Balancer: &kafka.LeastBytes{}}, logger: logger}
}
func (n *Notifier) Publish(ctx context.Context, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		n.logger.Error("kafka_message_encode_failed", "event", "kafka_message_encode_failed", "error", err)
		return
	}
	if err := n.writer.WriteMessages(ctx, kafka.Message{Value: data}); err != nil {
		n.logger.Error("kafka_publish_failed", "event", "kafka_publish_failed", "error", err)
	}
}
func RunNotifier(ctx context.Context, brokers, topic string, logger *slog.Logger) {
	for i := 0; i < 30; i++ {
		conn, err := kafka.DialContext(ctx, "tcp", brokers)
		if err == nil {
			_ = conn.Close()
			break
		}
		logger.Warn("kafka_not_ready", "event", "kafka_not_ready", "error", err)
		time.Sleep(time.Second)
	}
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     []string{brokers},
		Topic:       topic,
		Partition:   0,
		MinBytes:    1,
		MaxBytes:    10e6,
		StartOffset: kafka.FirstOffset,
	})
	defer r.Close()
	logger.Info("notifier_started", "event", "notifier_started", "topic", topic)
	for {
		msg, err := r.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logger.Error("kafka_read_failed", "event", "kafka_read_failed", "error", err)
			continue
		}
		logger.Info("signup_event_received", "event", "signup_event_received", "message", string(msg.Value))
	}
}
func RunNotifierFromEnv() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	RunNotifier(context.Background(), os.Getenv("KAFKA_BROKERS"), os.Getenv("KAFKA_TOPIC"), logger)
}
