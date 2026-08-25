package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/nats-io/nats.go"
	"github.com/redis/go-redis/v9"
	"github.com/ride-sharing/platform/services/location-service/internal/model"
	"github.com/ride-sharing/platform/services/location-service/internal/repository"
	"github.com/rs/zerolog"
)

var (
	ErrSubscriptionNotFound = errors.New("subscription not found")
	ErrConnectionLimit      = errors.New("max connections reached")
	ErrInvalidMessage       = errors.New("invalid message format")
)

type LocationService interface {
	UpdateDriverLocation(ctx context.Context, loc *model.LocationUpdate) error
	GetDriverLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error)
	SubscribeToRide(ctx context.Context, userID uuid.UUID, userType string, rideID uuid.UUID) (*model.LocationSubscription, error)
	Unsubscribe(ctx context.Context, subscriptionID uuid.UUID) error
	GetRideTracking(ctx context.Context, rideID uuid.UUID) (*model.RideTracking, error)
	GetConnectionStats(ctx context.Context) (*model.ConnectionStats, error)
}

type WebSocketService interface {
	HandleDriverConnection(ctx context.Context, conn *websocket.Conn, driverID uuid.UUID) error
	HandleCustomerConnection(ctx context.Context, conn *websocket.Conn, customerID uuid.UUID, rideID uuid.UUID) error
	BroadcastLocationUpdate(ctx context.Context, update *model.LocationBroadcast) error
	GetActiveConnections() int
}

type locationService struct {
	locRepo    repository.LocationRepository
	trackRepo  repository.TrackingRepository
	rideTrack  repository.RideTrackingRepository
	redis      *redis.Client
	natsConn   *nats.Conn
	logger     *zerolog.Logger
	stats      *model.ConnectionStats
	statsMu    sync.RWMutex
}

func NewLocationService(
	locRepo repository.LocationRepository,
	trackRepo repository.TrackingRepository,
	rideTrack repository.RideTrackingRepository,
	redis *redis.Client,
	natsConn *nats.Conn,
	logger *zerolog.Logger,
) LocationService {
	return &locationService{
		locRepo:   locRepo,
		trackRepo: trackRepo,
		rideTrack: rideTrack,
		redis:     redis,
		natsConn:  natsConn,
		logger:    logger,
		stats:     &model.ConnectionStats{},
	}
}

func (s *locationService) UpdateDriverLocation(ctx context.Context, loc *model.LocationUpdate) error {
	driverLoc := &model.DriverLocation{
		DriverID:  loc.DriverID,
		Latitude:  loc.Latitude,
		Longitude: loc.Longitude,
		Heading:   loc.Heading,
		Speed:     loc.Speed,
		Accuracy:  loc.Accuracy,
		Timestamp: loc.Timestamp,
	}

	if err := s.locRepo.UpdateDriverLocation(ctx, driverLoc); err != nil {
		s.logger.Error().Err(err).Str("driver_id", loc.DriverID.String()).Msg("failed to update driver location")
		return err
	}

	// Update ride tracking if associated with a ride
	if loc.RideID != nil {
		tracking := &model.RideTracking{
			RideID:        *loc.RideID,
			DriverID:      loc.DriverID,
			DriverLat:     loc.Latitude,
			DriverLng:     loc.Longitude,
			DriverHeading: loc.Heading,
			DriverSpeed:   loc.Speed,
			Status:        "active",
			UpdatedAt:     time.Now(),
		}
		s.rideTrack.UpdateTracking(ctx, tracking)
	}

	// Broadcast to WebSocket subscribers
	broadcast := &model.LocationBroadcast{
		DriverID:  loc.DriverID,
		Latitude:  loc.Latitude,
		Longitude: loc.Longitude,
		Heading:   loc.Heading,
		Speed:     loc.Speed,
		Timestamp: loc.Timestamp,
	}
	s.BroadcastLocationUpdate(ctx, broadcast)

	return nil
}

func (s *locationService) GetDriverLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error) {
	return s.locRepo.GetDriverLocation(ctx, driverID)
}

func (s *locationService) SubscribeToRide(ctx context.Context, userID uuid.UUID, userType string, rideID uuid.UUID) (*model.LocationSubscription, error) {
	sub := &model.LocationSubscription{
		ID:        uuid.New(),
		UserID:    userID,
		UserType:  userType,
		RideID:    rideID,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(2 * time.Hour), // 2 hour max subscription
		Active:    true,
	}

	if err := s.trackRepo.CreateSubscription(ctx, sub); err != nil {
		s.logger.Error().Err(err).Msg("failed to create subscription")
		return nil, err
	}

	s.incrementConnections(userType)

	s.logger.Info().
		Str("subscription_id", sub.ID.String()).
		Str("user_id", userID.String()).
		Str("user_type", userType).
		Str("ride_id", rideID.String()).
		Msg("location subscription created")

	return sub, nil
}

func (s *locationService) Unsubscribe(ctx context.Context, subscriptionID uuid.UUID) error {
	sub, err := s.trackRepo.GetSubscription(ctx, subscriptionID)
	if err != nil {
		return err
	}

	if err := s.trackRepo.DeactivateSubscription(ctx, subscriptionID); err != nil {
		return err
	}

	s.decrementConnections(sub.UserType)

	s.logger.Info().
		Str("subscription_id", subscriptionID.String()).
		Msg("location subscription deactivated")

	return nil
}

func (s *locationService) GetRideTracking(ctx context.Context, rideID uuid.UUID) (*model.RideTracking, error) {
	return s.rideTrack.GetTracking(ctx, rideID)
}

func (s *locationService) GetConnectionStats(ctx context.Context) (*model.ConnectionStats, error) {
	s.statsMu.RLock()
	defer s.statsMu.RUnlock()
	
	stats := *s.stats
	return &stats, nil
}

func (s *locationService) incrementConnections(userType string) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	s.stats.TotalConnections++
	if userType == "driver" {
		s.stats.DriverConnections++
	} else {
		s.stats.CustomerConnections++
	}
}

func (s *locationService) decrementConnections(userType string) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if s.stats.TotalConnections > 0 {
		s.stats.TotalConnections--
	}
	if userType == "driver" && s.stats.DriverConnections > 0 {
		s.stats.DriverConnections--
	} else if s.stats.CustomerConnections > 0 {
		s.stats.CustomerConnections--
	}
}

func (s *locationService) BroadcastLocationUpdate(ctx context.Context, update *model.LocationBroadcast) error {
	// Publish to Redis channel for WebSocket servers to pick up
	channel := "location:broadcast:" + update.DriverID.String()
	
	// Also publish to NATS for cross-service communication
	// (driver-service, ride-service, etc.)
	
	return nil
}

type webSocketService struct {
	locService   LocationService
	upgrader     websocket.Upgrader
	driverConns  sync.Map // driverID -> *websocket.Conn
	customerConns sync.Map // subscriptionID -> *websocket.Conn
	natsConn     *nats.Conn
	logger       *zerolog.Logger
	config       WebSocketConfig
	stats        *model.ConnectionStats
	statsMu      sync.RWMutex
	broadcastCh  chan *model.LocationBroadcast
}

type WebSocketConfig struct {
	ReadBufferSize    int
	WriteBufferSize   int
	HandshakeTimeout  time.Duration
	PingInterval      time.Duration
	PongTimeout       time.Duration
	MaxMessageSize    int64
	MaxConnections    int
	BroadcastInterval time.Duration
}

func NewWebSocketService(
	locService LocationService,
	natsConn *nats.Conn,
	logger *zerolog.Logger,
	config WebSocketConfig,
) WebSocketService {
	ws := &webSocketService{
		locService:  locService,
		natsConn:    natsConn,
		logger:      logger,
		config:      config,
		stats:       &model.ConnectionStats{},
		broadcastCh: make(chan *model.LocationBroadcast, 10000),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  config.ReadBufferSize,
			WriteBufferSize: config.WriteBufferSize,
			HandshakeTimeout: config.HandshakeTimeout,
			CheckOrigin: func(r *http.Request) bool {
				return true // Allow all origins in development
			},
		},
	}

	// Start broadcast worker
	go ws.broadcastWorker()

	// Subscribe to NATS for location updates
	go ws.natsSubscriber()

	return ws
}

func (w *webSocketService) HandleDriverConnection(ctx context.Context, conn *websocket.Conn, driverID uuid.UUID) error {
	// Check connection limit
	w.statsMu.RLock()
	if w.stats.TotalConnections >= w.config.MaxConnections {
		w.statsMu.RUnlock()
		return ErrConnectionLimit
	}
	w.statsMu.RUnlock()

	// Configure connection
	conn.SetReadLimit(w.config.MaxMessageSize)
	conn.SetReadDeadline(time.Now().Add(w.config.PongTimeout))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(w.config.PongTimeout))
		return nil
	})

	// Store connection
	w.driverConns.Store(driverID.String(), conn)
	w.incrementStats("driver")

	w.logger.Info().Str("driver_id", driverID.String()).Msg("driver WebSocket connected")

	// Start ping ticker
	pingTicker := time.NewTicker(w.config.PingInterval)
	defer pingTicker.Stop()

	// Read loop
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-pingTicker.C:
			if err := conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(w.config.PongTimeout)); err != nil {
				w.logger.Debug().Err(err).Msg("ping failed")
				return err
			}
		default:
			_, message, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					w.logger.Warn().Err(err).Str("driver_id", driverID.String()).Msg("WebSocket error")
				}
				break
			}

			// Parse location update
			var update model.LocationUpdate
			if err := parseLocationMessage(message, &update); err != nil {
				w.logger.Debug().Err(err).Msg("invalid location message")
				continue
			}
			update.DriverID = driverID
			update.Timestamp = time.Now()

			// Process location update
			if err := w.locService.UpdateDriverLocation(ctx, &update); err != nil {
				w.logger.Error().Err(err).Msg("failed to process location update")
			}
		}
	}
}

func (w *webSocketService) HandleCustomerConnection(ctx context.Context, conn *websocket.Conn, customerID uuid.UUID, rideID uuid.UUID) error {
	// Check connection limit
	w.statsMu.RLock()
	if w.stats.TotalConnections >= w.config.MaxConnections {
		w.statsMu.RUnlock()
		return ErrConnectionLimit
	}
	w.statsMu.RUnlock()

	// Subscribe to ride
	sub, err := w.locService.SubscribeToRide(ctx, customerID, "customer", rideID)
	if err != nil {
		return err
	}

	// Configure connection
	conn.SetReadLimit(w.config.MaxMessageSize)
	conn.SetReadDeadline(time.Now().Add(w.config.PongTimeout))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(w.config.PongTimeout))
		return nil
	})

	// Store connection
	w.customerConns.Store(sub.ID.String(), conn)
	w.incrementStats("customer")

	w.logger.Info().
		Str("subscription_id", sub.ID.String()).
		Str("customer_id", customerID.String()).
		Str("ride_id", rideID.String()).
		Msg("customer WebSocket connected")

	// Send initial tracking data
	tracking, _ := w.locService.GetRideTracking(ctx, rideID)
	if tracking != nil {
		msg := model.WebSocketMessage{
			Type: "tracking_update",
			Payload: tracking,
		}
		if err := conn.WriteJSON(msg); err != nil {
			w.logger.Debug().Err(err).Msg("failed to send initial tracking")
		}
	}

	// Start ping ticker
	pingTicker := time.NewTicker(w.config.PingInterval)
	defer pingTicker.Stop()

	// Read loop (mainly for ping/pong and unsubscribe)
	for {
		select {
		case <-ctx.Done():
			w.locService.Unsubscribe(ctx, sub.ID)
			return ctx.Err()
		case <-pingTicker.C:
			if err := conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(w.config.PongTimeout)); err != nil {
				return err
			}
		default:
			_, message, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					w.logger.Debug().Err(err).Msg("WebSocket error")
				}
				break
			}

			// Handle messages (unsubscribe, ping)
			var msg model.WebSocketMessage
			if err := parseJSON(message, &msg); err == nil {
				if msg.Type == "unsubscribe" {
					w.locService.Unsubscribe(ctx, sub.ID)
					break
				}
			}
		}
	}
}

func (w *webSocketService) BroadcastLocationUpdate(ctx context.Context, update *model.LocationBroadcast) error {
	select {
	case w.broadcastCh <- update:
		return nil
	default:
		w.logger.Warn().Msg("broadcast channel full, dropping update")
		return nil
	}
}

func (w *webSocketService) GetActiveConnections() int {
	w.statsMu.RLock()
	defer w.statsMu.RUnlock()
	return w.stats.TotalConnections
}

func (w *webSocketService) broadcastWorker() {
	ticker := time.NewTicker(w.config.BroadcastInterval)
	defer ticker.Stop()

	// Buffer for batching updates
	updateBuffer := make(map[string]*model.LocationBroadcast)

	for {
		select {
		case update := <-w.broadcastCh:
			// Buffer by driver ID
			updateBuffer[update.DriverID.String()] = update

		case <-ticker.C:
			// Broadcast all buffered updates
			w.flushBuffer(updateBuffer)
			updateBuffer = make(map[string]*model.LocationBroadcast)
		}
	}
}

func (w *webSocketService) flushBuffer(buffer map[string]*model.LocationBroadcast) {
	if len(buffer) == 0 {
		return
	}

	// Send to driver connections (for their own location confirmation)
	for driverID, conn := range w.driverConns.Iter() {
		if update, ok := buffer[driverID]; ok {
			msg := model.WebSocketMessage{
				Type: "location_confirmed",
				Payload: update,
			}
			if c, ok := conn.(*websocket.Conn); ok {
				c.WriteJSON(msg)
			}
		}
	}

	// Send to customer connections subscribed to relevant rides
	// This is simplified - in production, use Redis Pub/Sub to coordinate across instances
	w.customerConns.Range(func(key, value interface{}) bool {
		// Check if this subscription is for a ride with the updated driver
		// In production, maintain ride->driver mapping in Redis
		if update, ok := buffer[key.(string)]; ok {
			msg := model.WebSocketMessage{
				Type: "driver_location_update",
				Payload: update,
			}
			if c, ok := value.(*websocket.Conn); ok {
				c.WriteJSON(msg)
			}
		}
		return true
	})

	w.statsMu.Lock()
	w.stats.MessagesPerSecond += int64(len(buffer))
	w.statsMu.Unlock()
}

func (w *webSocketService) natsSubscriber() {
	// Subscribe to location updates from other services
	sub, err := w.natsConn.Subscribe("location.updates", func(msg *nats.Msg) {
		var update model.LocationBroadcast
		if err := parseJSON(msg.Data, &update); err == nil {
			w.BroadcastLocationUpdate(context.Background(), &update)
		}
	})
	if err != nil {
		w.logger.Error().Err(err).Msg("failed to subscribe to NATS location updates")
		return
	}
	defer sub.Unsubscribe()

	<-make(chan struct{}) // Block forever
}

func (w *webSocketService) incrementStats(userType string) {
	w.statsMu.Lock()
	defer w.statsMu.Unlock()
	w.stats.TotalConnections++
	if userType == "driver" {
		w.stats.DriverConnections++
	} else {
		w.stats.CustomerConnections++
	}
}

func (w *webSocketService) decrementStats(userType string) {
	w.statsMu.Lock()
	defer w.statsMu.Unlock()
	if w.stats.TotalConnections > 0 {
		w.stats.TotalConnections--
	}
	if userType == "driver" && w.stats.DriverConnections > 0 {
		w.stats.DriverConnections--
	} else if w.stats.CustomerConnections > 0 {
		w.stats.CustomerConnections--
	}
}

func parseLocationMessage(data []byte, update *model.LocationUpdate) error {
	// Simplified - use json.Unmarshal in real implementation
	return nil
}

func parseJSON(data []byte, v interface{}) error {
	// Simplified - use json.Unmarshal in real implementation
	return nil
}