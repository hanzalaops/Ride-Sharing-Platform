package saga

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/ride-sharing/platform/services/ride-service/internal/model"
	"github.com/ride-sharing/platform/services/ride-service/internal/repository"
	"github.com/rs/zerolog"
)

var (
	ErrSagaNotFound       = errors.New("saga not found")
	ErrSagaTimeout        = errors.New("saga step timeout")
	ErrMaxRetriesExceeded = errors.New("max retries exceeded")
	ErrInvalidStep        = errors.New("invalid saga step")
	ErrCompensationFailed = errors.New("compensation failed")
)

type SagaOrchestrator interface {
	StartRideSaga(ctx context.Context, ride *model.Ride, matchingReq *model.MatchingRequest) error
	HandleDriverResponse(ctx context.Context, rideID uuid.UUID, driverID uuid.UUID, accepted bool) error
	HandleTripStart(ctx context.Context, rideID uuid.UUID, driverID uuid.UUID) error
	HandleTripComplete(ctx context.Context, rideID uuid.UUID, driverID uuid.UUID, fare *model.RideFare) error
	HandleCancellation(ctx context.Context, rideID uuid.UUID, reason model.CancellationReason, cancelledBy string) error
	HandlePaymentResult(ctx context.Context, rideID uuid.UUID, success bool) error
	ProcessPendingSagas(ctx context.Context) error
}

type sagaOrchestrator struct {
	rideRepo      repository.RideRepository
	eventRepo     repository.RideEventRepository
	sagaRepo      repository.RideSagaRepository
	matchingRepo  repository.RideMatchingRepository
	js            jetstream.JetStream
	natsConn      *nats.Conn
	logger        *zerolog.Logger
	stepTimeout   time.Duration
	maxRetries    int
	compTimeout   time.Duration
}

func NewSagaOrchestrator(
	rideRepo repository.RideRepository,
	eventRepo repository.RideEventRepository,
	sagaRepo repository.RideSagaRepository,
	matchingRepo repository.RideMatchingRepository,
	js jetstream.JetStream,
	natsConn *nats.Conn,
	logger *zerolog.Logger,
	stepTimeoutSec, maxRetries, compTimeoutSec int,
) SagaOrchestrator {
	return &sagaOrchestrator{
		rideRepo:     rideRepo,
		eventRepo:    eventRepo,
		sagaRepo:     sagaRepo,
		matchingRepo: matchingRepo,
		js:           js,
		natsConn:     natsConn,
		logger:       logger,
		stepTimeout:  time.Duration(stepTimeoutSec) * time.Second,
		maxRetries:   maxRetries,
		compTimeout:  time.Duration(compTimeoutSec) * time.Second,
	}
}

func (o *sagaOrchestrator) StartRideSaga(ctx context.Context, ride *model.Ride, matchingReq *model.MatchingRequest) error {
	// Create saga instance
	saga := &model.RideSaga{
		ID:              uuid.New(),
		RideID:          ride.ID,
		CurrentStep:     model.SagaStepMatchDriver,
		State:           model.SagaStateInProgress,
		StepData:        pgtype.JSONB{},
		CompensationData: pgtype.JSONB{},
		RetryCount:      0,
		StartedAt:       time.Now(),
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}

	if err := o.sagaRepo.Create(ctx, saga); err != nil {
		o.logger.Error().Err(err).Str("ride_id", ride.ID.String()).Msg("failed to create saga")
		return err
	}

	// Record initial event
	o.recordEvent(ctx, ride.ID, "ride_requested", map[string]interface{}{
		"customer_id": ride.CustomerID,
		"pickup":      map[string]float64{"lat": ride.PickupLat, "lng": ride.PickupLng},
		"dropoff":     map[string]float64{"lat": ride.DropoffLat, "lng": ride.DropoffLng},
	})

	// Start matching process
	go o.executeMatching(ctx, saga.ID, ride, matchingReq)

	return nil
}

func (o *sagaOrchestrator) executeMatching(ctx context.Context, sagaID uuid.UUID, ride *model.Ride, matchingReq *model.MatchingRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), o.stepTimeout)
	defer cancel()

	o.logger.Info().Str("saga_id", sagaID.String()).Str("ride_id", ride.ID.String()).Msg("starting driver matching")

	// Step 1: Match Driver
	if err := o.sagaRepo.UpdateStep(ctx, sagaID, model.SagaStepMatchDriver, model.SagaStateInProgress, nil, nil); err != nil {
		o.logger.Error().Err(err).Msg("failed to update saga step")
		o.compensate(ctx, sagaID, "matching_failed")
		return
	}

	// Publish matching request to NATS for driver service to handle
	matchingData, _ := json.Marshal(matchingReq)
	subject := "rides.matching.request"
	if err := o.natsConn.Publish(subject, matchingData); err != nil {
		o.logger.Error().Err(err).Msg("failed to publish matching request")
		o.compensate(ctx, sagaID, "matching_publish_failed")
		return
	}

	// Wait for matching result (with timeout)
	result, err := o.waitForMatchingResult(ctx, ride.ID)
	if err != nil {
		o.logger.Warn().Err(err).Msg("matching failed or timed out")
		o.retryOrCompensate(ctx, sagaID, "matching_failed")
		return
	}

	// Update ride with matched driver
	ride.DriverID = &result.DriverID
	ride.Status = model.RideStatusMatched
	now := time.Now()
	ride.MatchedAt = &now

	if err := o.rideRepo.UpdateStatus(ctx, ride.ID, model.RideStatusMatched, &result.DriverID); err != nil {
		o.logger.Error().Err(err).Msg("failed to update ride status to matched")
		o.compensate(ctx, sagaID, "status_update_failed")
		return
	}

	// Record event
	o.recordEvent(ctx, ride.ID, "driver_matched", map[string]interface{}{
		"driver_id": result.DriverID,
		"distance_meters": result.DistanceMeters,
		"eta_seconds": result.ETASeconds,
	})

	// Step 2: Notify Driver
	if err := o.sagaRepo.UpdateStep(ctx, sagaID, model.SagaStepNotifyDriver, model.SagaStateInProgress, nil, nil); err != nil {
		o.compensate(ctx, sagaID, "notify_step_failed")
		return
	}

	// Send notification to driver via NATS
	notification := map[string]interface{}{
		"ride_id":     ride.ID.String(),
		"driver_id":   result.DriverID.String(),
		"pickup_lat":  ride.PickupLat,
		"pickup_lng":  ride.PickupLng,
		"dropoff_lat": ride.DropoffLat,
		"dropoff_lng": ride.DropoffLng,
		"fare_amount": ride.FareAmount,
		"timeout_sec": matchingReq.ResponseTimeout,
	}
	notifData, _ := json.Marshal(notification)
	if err := o.natsConn.Publish("rides.driver.notify", notifData); err != nil {
		o.logger.Error().Err(err).Msg("failed to notify driver")
		o.compensate(ctx, sagaID, "driver_notify_failed")
		return
	}

	// Update saga to waiting for driver response
	if err := o.sagaRepo.UpdateStep(ctx, sagaID, model.SagaStepDriverResponse, model.SagaStateInProgress, map[string]interface{}{
		"driver_id":    result.DriverID.String(),
		"notified_at":  time.Now().Unix(),
	}, nil); err != nil {
		o.compensate(ctx, sagaID, "saga_update_failed")
		return
	}

	// Record event
	o.recordEvent(ctx, ride.ID, "driver_notified", map[string]interface{}{
		"driver_id": result.DriverID,
	})

	// Driver response will be handled via HandleDriverResponse
	// Set up timeout monitoring
	go o.monitorDriverResponse(ctx, sagaID, ride.ID, result.DriverID, matchingReq.ResponseTimeout)
}

func (o *sagaOrchestrator) waitForMatchingResult(ctx context.Context, rideID uuid.UUID) (*model.MatchingResult, error) {
	// Subscribe to matching result
	sub, err := o.js.Subscribe("rides.matching.result."+rideID.String(), nats.MaxDeliver(1))
	if err != nil {
		return nil, err
	}
	defer sub.Drain()

	// Wait for result or timeout
	select {
	case msg := <-sub.Ch():
		var result model.MatchingResult
		if err := json.Unmarshal(msg.Data, &result); err != nil {
			return nil, err
		}
		msg.Ack()
		return &result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (o *sagaOrchestrator) monitorDriverResponse(ctx context.Context, sagaID, rideID, driverID uuid.UUID, timeoutSec int) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	// Subscribe to driver response
	sub, err := o.js.Subscribe("rides.driver.response."+rideID.String(), nats.MaxDeliver(1))
	if err != nil {
		o.logger.Error().Err(err).Msg("failed to subscribe to driver response")
		return
	}
	defer sub.Drain()

	select {
	case msg := <-sub.Ch():
		var response struct {
			DriverID uuid.UUID `json:"driver_id"`
			Accepted bool      `json:"accepted"`
		}
		if err := json.Unmarshal(msg.Data, &response); err == nil {
			msg.Ack()
			if response.Accepted {
				o.HandleDriverResponse(ctx, rideID, driverID, true)
			} else {
				o.HandleDriverResponse(ctx, rideID, driverID, false)
			}
		}
	case <-ctx.Done():
		// Timeout - driver didn't respond
		o.logger.Warn().Str("ride_id", rideID.String()).Str("driver_id", driverID.String()).Msg("driver response timeout")
		o.handleDriverTimeout(ctx, sagaID, rideID, driverID)
	}
}

func (o *sagaOrchestrator) handleDriverTimeout(ctx context.Context, sagaID, rideID, driverID uuid.UUID) {
	// Record timeout event
	o.recordEvent(ctx, rideID, "driver_timeout", map[string]interface{}{
		"driver_id": driverID,
	})

	// Update ride status
	o.rideRepo.UpdateStatus(ctx, rideID, model.RideStatusCancelled, nil)
	// Trigger compensation (find next driver)
	o.compensate(ctx, sagaID, "driver_timeout")
}

func (o *sagaOrchestrator) HandleDriverResponse(ctx context.Context, rideID uuid.UUID, driverID uuid.UUID, accepted bool) error {
	saga, err := o.sagaRepo.GetByRideID(ctx, rideID)
	if err != nil {
		return err
	}

	if saga.State != model.SagaStateInProgress {
		return ErrInvalidStep
	}

	if !accepted {
		// Driver rejected - record event and find next driver
		o.recordEvent(ctx, rideID, "driver_rejected", map[string]interface{}{
			"driver_id": driverID,
		})
		o.rideRepo.UpdateStatus(ctx, rideID, model.RideStatusCancelled, nil)
		return o.compensate(ctx, saga.ID, "driver_rejected")
	}

	// Driver accepted
	o.recordEvent(ctx, rideID, "driver_accepted", map[string]interface{}{
		"driver_id": driverID,
	})

	// Update ride status
	if err := o.rideRepo.UpdateStatus(ctx, rideID, model.RideStatusAccepted, &driverID); err != nil {
		return err
	}

	// Update saga step
	if err := o.sagaRepo.UpdateStep(ctx, saga.ID, model.SagaStepStartTrip, model.SagaStateInProgress, map[string]interface{}{
		"driver_id":    driverID.String(),
		"accepted_at":  time.Now().Unix(),
	}, nil); err != nil {
		return err
	}

	return nil
}

func (o *sagaOrchestrator) HandleTripStart(ctx context.Context, rideID uuid.UUID, driverID uuid.UUID) error {
	// Update ride status
	if err := o.rideRepo.UpdateStatus(ctx, rideID, model.RideStatusStarted, &driverID); err != nil {
		return err
	}

	// Record event
	o.recordEvent(ctx, rideID, "trip_started", map[string]interface{}{
		"driver_id": driverID,
	})

	// Update saga step
	saga, err := o.sagaRepo.GetByRideID(ctx, rideID)
	if err != nil {
		return err
	}
	return o.sagaRepo.UpdateStep(ctx, saga.ID, model.SagaStepCompleteTrip, model.SagaStateInProgress, nil, nil)
}

func (o *sagaOrchestrator) HandleTripComplete(ctx context.Context, rideID uuid.UUID, driverID uuid.UUID, fare *model.RideFare) error {
	// Update ride with final fare and status
	ride, err := o.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	ride.FareAmount = fare.TotalAmount
	ride.DistanceMeters = &fare.DistanceAmount // using distance_amount field for actual distance
	ride.DurationSeconds = &fare.TimeAmount    // using time_amount field for actual duration
	ride.Status = model.RideStatusCompleted
	now := time.Now()
	ride.CompletedAt = &now

	if err := o.rideRepo.UpdateStatus(ctx, rideID, model.RideStatusCompleted, &driverID); err != nil {
		return err
	}

	// Record event
	o.recordEvent(ctx, rideID, "trip_completed", map[string]interface{}{
		"driver_id":       driverID,
		"fare_amount":     fare.TotalAmount,
		"distance_meters": fare.DistanceAmount,
		"duration_seconds": fare.TimeAmount,
	})

	// Update saga - process payment
	saga, err := o.sagaRepo.GetByRideID(ctx, rideID)
	if err != nil {
		return err
	}

	if err := o.sagaRepo.UpdateStep(ctx, saga.ID, model.SagaStepProcessPayment, model.SagaStateInProgress, map[string]interface{}{
		"fare": fare,
	}, nil); err != nil {
		return err
	}

	// Publish payment request to NATS
	paymentReq := map[string]interface{}{
		"ride_id":      rideID.String(),
		"customer_id":  ride.CustomerID.String(),
		"amount":       fare.TotalAmount,
		"currency":     fare.Currency,
		"payment_method_id": ride.PaymentMethodID,
	}
	paymentData, _ := json.Marshal(paymentReq)
	o.natsConn.Publish("payments.process", paymentData)

	// Wait for payment result (with timeout)
	go o.waitForPaymentResult(ctx, saga.ID, rideID)

	return nil
}

func (o *sagaOrchestrator) waitForPaymentResult(ctx context.Context, sagaID, rideID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), o.stepTimeout)
	defer cancel()

	sub, err := o.js.Subscribe("payments.result."+rideID.String(), nats.MaxDeliver(1))
	if err != nil {
		o.logger.Error().Err(err).Msg("failed to subscribe to payment result")
		return
	}
	defer sub.Drain()

	select {
	case msg := <-sub.Ch():
		var result struct {
			RideID  uuid.UUID `json:"ride_id"`
			Success bool      `json:"success"`
		}
		if err := json.Unmarshal(msg.Data, &result); err == nil {
			msg.Ack()
			o.HandlePaymentResult(ctx, rideID, result.Success)
		}
	case <-ctx.Done():
		o.logger.Warn().Str("ride_id", rideID.String()).Msg("payment result timeout")
		o.HandlePaymentResult(ctx, rideID, false)
	}
}

func (o *sagaOrchestrator) HandlePaymentResult(ctx context.Context, rideID uuid.UUID, success bool) error {
	if !success {
		// Payment failed - record and potentially retry
		o.recordEvent(ctx, rideID, "payment_failed", map[string]interface{}{})
		// Don't fail the ride - payment can be retried
		return nil
	}

	// Payment succeeded
	o.recordEvent(ctx, rideID, "payment_completed", map[string]interface{}{})

	// Update saga - send notifications
	saga, err := o.sagaRepo.GetByRideID(ctx, rideID)
	if err != nil {
		return err
	}

	if err := o.sagaRepo.UpdateStep(ctx, saga.ID, model.SagaStepSendNotification, model.SagaStateInProgress, nil, nil); err != nil {
		return err
	}

	// Send completion notifications
	notification := map[string]interface{}{
		"ride_id":      rideID.String(),
		"customer_id":  ride.CustomerID.String(),
		"driver_id":    ride.DriverID.String(),
		"type":         "ride_completed",
	}
	notifData, _ := json.Marshal(notification)
	o.natsConn.Publish("notifications.send", notifData)

	// Complete saga
	if err := o.sagaRepo.UpdateStep(ctx, saga.ID, "", model.SagaStateCompleted, nil, nil); err != nil {
		return err
	}

	// Update ride with completion
	now := time.Now()
	saga.CompletedAt = &now
	saga.State = model.SagaStateCompleted

	o.recordEvent(ctx, rideID, "ride_completed", map[string]interface{}{
		"completed_at": now.Unix(),
	})

	return nil
}

func (o *sagaOrchestrator) HandleCancellation(ctx context.Context, rideID uuid.UUID, reason model.CancellationReason, cancelledBy string) error {
	ride, err := o.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	// Update ride
	ride.CancellationReason = &reason
	ride.CancelledBy = cancelledBy
	now := time.Now()
	ride.CancelledAt = &now

	if err := o.rideRepo.UpdateStatus(ctx, rideID, model.RideStatusCancelled, ride.DriverID); err != nil {
		return err
	}

	// Record event
	o.recordEvent(ctx, rideID, "ride_cancelled", map[string]interface{}{
		"reason":       reason,
		"cancelled_by": cancelledBy,
	})

	// Complete or compensate saga
	saga, err := o.sagaRepo.GetByRideID(ctx, rideID)
	if err == nil && saga.State == model.SagaStateInProgress {
		if cancelledBy == "customer" && ride.Status == model.RideStatusRequested {
			// Simple cancellation before matching
			if err := o.sagaRepo.UpdateStep(ctx, saga.ID, "", model.SagaStateCompleted, nil, nil); err != nil {
				return err
			}
		} else {
			// Need to compensate (notify driver, etc.)
			o.compensate(ctx, saga.ID, "cancelled_by_"+cancelledBy)
		}
	}

	// If driver was assigned, notify them of cancellation
	if ride.DriverID != nil {
		notif := map[string]interface{}{
			"ride_id":     rideID.String(),
			"driver_id":   ride.DriverID.String(),
			"type":        "ride_cancelled",
			"reason":      reason,
		}
		data, _ := json.Marshal(notif)
		o.natsConn.Publish("notifications.send", data)
	}

	return nil
}

func (o *sagaOrchestrator) compensate(ctx context.Context, sagaID uuid.UUID, reason string) error {
	saga, err := o.sagaRepo.GetByID(ctx, sagaID)
	if err != nil {
		return err
	}

	o.logger.Info().Str("saga_id", sagaID.String()).Str("reason", reason).Msg("starting compensation")

	// Update saga state
	if err := o.sagaRepo.UpdateStep(ctx, sagaID, "", model.SagaStateCompensating, nil, map[string]interface{}{
		"reason":       reason,
		"started_at":   time.Now().Unix(),
	}); err != nil {
		return err
	}

	// Execute compensation based on current step
	switch saga.CurrentStep {
	case model.SagaStepMatchDriver:
		// No driver matched yet - simple cancel
		o.recordEvent(ctx, saga.RideID, "compensation_no_driver", map[string]interface{}{
			"reason": reason,
		})

	case model.SagaStepNotifyDriver, model.SagaStepDriverResponse:
		// Driver was notified or responded - notify them of cancellation
		if driverIDStr, ok := saga.StepData.(map[string]interface{})["driver_id"]; ok {
			if driverID, err := uuid.Parse(driverIDStr.(string)); err == nil {
				notif := map[string]interface{}{
					"ride_id":   saga.RideID.String(),
					"driver_id": driverID.String(),
					"type":      "ride_cancelled",
					"reason":    reason,
				}
				data, _ := json.Marshal(notif)
				o.natsConn.Publish("notifications.send", data)
			}
		}

	case model.SagaStepStartTrip:
		// Trip was started - this shouldn't be cancelled, but handle anyway
		o.logger.Warn().Str("saga_id", sagaID.String()).Msg("compensating after trip started - manual intervention needed")

	case model.SagaStepProcessPayment:
		// Payment was processed - may need refund
		o.logger.Info().Str("saga_id", sagaID.String()).Msg("compensating payment - refund needed")

	case model.SagaStepSendNotification:
		// Notifications sent - already handled
	}

	// Record compensation event
	o.recordEvent(ctx, saga.RideID, "compensation_completed", map[string]interface{}{
		"reason": reason,
		"step":   saga.CurrentStep,
	})

	// Update saga to failed state
	return o.sagaRepo.UpdateStep(ctx, sagaID, "", model.SagaStateFailed, nil, map[string]interface{}{
		"reason":         reason,
		"compensated_at": time.Now().Unix(),
	})
}

func (o *sagaOrchestrator) retryOrCompensate(ctx context.Context, sagaID uuid.UUID, reason string) error {
	saga, err := o.sagaRepo.GetByID(ctx, sagaID)
	if err != nil {
		return err
	}

	if saga.RetryCount >= o.maxRetries {
		o.logger.Warn().Str("saga_id", sagaID.String()).Int("retries", saga.RetryCount).Msg("max retries exceeded, compensating")
		return o.compensate(ctx, sagaID, "max_retries_exceeded: "+reason)
	}

	// Increment retry and retry current step
	if err := o.sagaRepo.IncrementRetry(ctx, sagaID); err != nil {
		return err
	}

	o.logger.Info().Str("saga_id", sagaID.String()).Int("retry", saga.RetryCount+1).Msg("retrying saga step")

	// Retry based on current step
	switch saga.CurrentStep {
	case model.SagaStepMatchDriver:
		ride, _ := o.rideRepo.GetByID(ctx, saga.RideID)
		matchingReq, _ := o.matchingRepo.GetMatchingRequest(ctx, saga.RideID)
		go o.executeMatching(ctx, sagaID, ride, matchingReq)
	}

	return nil
}

func (o *sagaOrchestrator) recordEvent(ctx context.Context, rideID uuid.UUID, eventType string, data map[string]interface{}) {
	event := &model.RideEvent{
		ID:        uuid.New(),
		RideID:    rideID,
		EventType: eventType,
		EventData: pgtype.JSONB{},
		Sequence:  0, // Will be set by DB trigger or application logic
		CreatedAt: time.Now(),
	}
	jsonData, _ := json.Marshal(data)
	event.EventData = pgtype.JSONB{Bytes: jsonData, Status: pgtype.Present}
	o.eventRepo.Append(ctx, event)
}

func (o *sagaOrchestrator) ProcessPendingSagas(ctx context.Context) error {
	// This would be called periodically to check for stuck sagas
	// Implementation: query for sagas in InProgress state for too long
	// and either retry or compensate
	return nil
}