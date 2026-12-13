package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
)

const (
	topicMovie   = "movie-events"
	topicUser    = "user-events"
	topicPayment = "payment-events"
)

type eventResponse struct {
	Status    string      `json:"status"`
	Partition int         `json:"partition"`
	Offset    int64       `json:"offset"`
	Event     interface{} `json:"event"`
}

func main() {
	brokers := strings.Split(getenv("KAFKA_BROKERS", "localhost:9092"), ",")
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	writers := map[string]*kafka.Writer{
		topicMovie:   newWriter(brokers, topicMovie),
		topicUser:    newWriter(brokers, topicUser),
		topicPayment: newWriter(brokers, topicPayment),
	}
	defer func() {
		for _, w := range writers {
			_ = w.Close()
		}
	}()

	go consumeTopic(ctx, brokers, topicMovie)
	go consumeTopic(ctx, brokers, topicUser)
	go consumeTopic(ctx, brokers, topicPayment)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/events/health", handleHealth)
	mux.HandleFunc("/api/events/movie", makeProduceHandler(writers[topicMovie], topicMovie))
	mux.HandleFunc("/api/events/user", makeProduceHandler(writers[topicUser], topicUser))
	mux.HandleFunc("/api/events/payment", makeProduceHandler(writers[topicPayment], topicPayment))

	port := getenv("PORT", "8082")
	log.Printf("Starting events microservice on port %s (brokers=%v)", port, brokers)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func newWriter(brokers []string, topic string) *kafka.Writer {
	return &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.LeastBytes{},
		RequiredAcks: kafka.RequireOne,
		Async:        false,
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"status": true})
}

func makeProduceHandler(writer *kafka.Writer, topic string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		var payload interface{}
		if err := json.Unmarshal(body, &payload); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		msg := kafka.Message{
			Value: body,
			Time:  time.Now(),
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		if err := writer.WriteMessages(ctx, msg); err != nil {
			log.Printf("failed to write to %s: %v", topic, err)
			http.Error(w, "failed to publish event", http.StatusBadGateway)
			return
		}

		resp := eventResponse{
			Status:    "success",
			Partition: msg.Partition,
			Offset:    msg.Offset,
			Event:     payload,
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(resp)
		log.Printf("produced event to %s partition=%d offset=%d", topic, msg.Partition, msg.Offset)
	}
}

func consumeTopic(ctx context.Context, brokers []string, topic string) {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          topic,
		GroupID:        "events-service-" + topic,
		MinBytes:       1,
		MaxBytes:       10e6,
		CommitInterval: time.Second,
		StartOffset:    kafka.FirstOffset,
	})
	defer reader.Close()

	log.Printf("consumer started for topic %s", topic)
	for {
		m, err := reader.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("consumer error on %s: %v", topic, err)
			time.Sleep(time.Second)
			continue
		}
		log.Printf("consumed from %s partition=%d offset=%d value=%s",
			topic, m.Partition, m.Offset, string(m.Value))
	}
}
