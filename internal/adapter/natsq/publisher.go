package natsq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"telemetry/internal/domain"
)

type Publisher struct{ js jetstream.JetStream }

func NewPublisher(js jetstream.JetStream) *Publisher { return &Publisher{js: js} }

func (p *Publisher) PublishGyroscope(ctx context.Context, g domain.Gyroscope) error {
	return p.publish(ctx, gyroscope, g.DeviceID, g.Timestamp, g)
}

func (p *Publisher) PublishGPS(ctx context.Context, g domain.GPS) error {
	return p.publish(ctx, gps, g.DeviceID, g.Timestamp, g)
}

func (p *Publisher) PublishPhoto(ctx context.Context, ph domain.Photo) error {
	return p.publish(ctx, photo, ph.DeviceID, ph.Timestamp, ph)
}

func (p *Publisher) publish(ctx context.Context, kind, deviceID string, ts time.Time, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ctx, span := tracer.Start(ctx, "publish "+kind, trace.WithSpanKind(trace.SpanKindProducer))
	defer span.End()

	msg := &nats.Msg{Subject: subject(kind), Data: data, Header: nats.Header{}}
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(msg.Header))

	msgID := fmt.Sprintf("%s|%s|%d", kind, deviceID, ts.UnixNano())
	if _, err := p.js.PublishMsg(ctx, msg, jetstream.WithMsgID(msgID)); err != nil {
		span.SetStatus(codes.Error, err.Error())
		return fmt.Errorf("%w: publish %s: %v", domain.ErrUnavailable, kind, err)
	}
	return nil
}
