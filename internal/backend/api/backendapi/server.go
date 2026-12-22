package backendapi

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/backend/services/backendsvc"
	"hivesense/internal/models"
	"hivesense/internal/pb"
)

type SessionStore interface {
	CreateSession(ctx context.Context, userID int64) (string, error)
	UserID(ctx context.Context, token string) (int64, error)
}

type Server struct {
	pb.UnimplementedBackendServiceServer
	svc      *backendsvc.Service
	sessions SessionStore
}

func NewServer(svc *backendsvc.Service, sessions SessionStore) *Server {
	return &Server{svc: svc, sessions: sessions}
}

func (s *Server) Authenticate(ctx context.Context) (int64, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return 0, status.Error(codes.Unauthenticated, "no metadata")
	}
	vals := md.Get("authorization")
	if len(vals) == 0 {
		return 0, status.Error(codes.Unauthenticated, "missing authorization header")
	}
	token := strings.TrimPrefix(vals[0], "Bearer ")
	if token == vals[0] {
		return 0, status.Error(codes.Unauthenticated, "expected Bearer token")
	}
	userID, err := s.sessions.UserID(ctx, token)
	if err != nil {
		return 0, status.Error(codes.Unauthenticated, "invalid or expired session")
	}
	return userID, nil
}

func mapError(err error) error {
	switch {
	case errors.Is(err, backendsvc.ErrInvalidCredentials):
		return status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, backendsvc.ErrNotOwner):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, backendsvc.ErrHiveNotFound),
		errors.Is(err, backendsvc.ErrDeviceNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, backendsvc.ErrInvalidEmail),
		errors.Is(err, backendsvc.ErrWeakPassword),
		errors.Is(err, backendsvc.ErrInvalidConfig),
		errors.Is(err, backendsvc.ErrInvalidDeviceType):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func parseUUID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, status.Error(codes.InvalidArgument, "invalid uuid: "+s)
	}
	return id, nil
}

func hiveToProto(h models.Hive) *pb.Hive {
	return &pb.Hive{
		Id:        h.ID.String(),
		UserId:    h.UserID,
		Name:      h.Name,
		Location:  h.Location,
		IsActive:  h.IsActive,
		CreatedAt: h.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func deviceToProto(d models.Device) *pb.Device {
	out := &pb.Device{
		Id:     d.ID.String(),
		Serial: d.Serial,
		Type:   d.Type,
		Status: d.Status,
	}
	if d.HiveID != nil {
		out.HiveId = d.HiveID.String()
	}
	if d.LastSeenAt != nil {
		out.LastSeenAt = d.LastSeenAt.UTC().Format(time.RFC3339)
	}
	return out
}

func configToProto(c models.HiveConfig) *pb.HiveConfig {
	return &pb.HiveConfig{
		HiveId:          c.HiveID.String(),
		TempMinC:        c.TempMinC,
		TempMaxC:        c.TempMaxC,
		HumidityMinPct:  c.HumidityMinPct,
		HumidityMaxPct:  c.HumidityMaxPct,
		WeightDropKg:    c.WeightDropKg,
		SendIntervalSec: int32(c.SendIntervalSec),
	}
}

func alertToProto(a analyticspg.Alert) *pb.Alert {
	return &pb.Alert{
		Id:        a.ID,
		HiveId:    a.HiveID.String(),
		Type:      a.Type,
		Severity:  a.Severity,
		Message:   a.Message,
		Status:    a.Status,
		CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *Server) ValidateDevice(ctx context.Context, req *pb.ValidateDeviceRequest) (*pb.ValidateDeviceResponse, error) {
	hiveID, deviceID, err := s.svc.ValidateDeviceToken(ctx, req.GetToken())
	if err != nil {
		return &pb.ValidateDeviceResponse{Valid: false}, nil
	}
	device, err := s.svc.DeviceByID(ctx, deviceID)
	if err != nil {
		return &pb.ValidateDeviceResponse{Valid: false}, nil
	}
	s.svc.TouchDevice(ctx, deviceID)
	resp := &pb.ValidateDeviceResponse{
		Valid:      true,
		DeviceId:   deviceID.String(),
		DeviceType: device.Type,
	}
	if hiveID != uuid.Nil {
		resp.HiveId = hiveID.String()
	}
	return resp, nil
}

func (s *Server) GetDeviceConfig(ctx context.Context, req *pb.GetDeviceConfigRequest) (*pb.HiveConfig, error) {
	var hiveID uuid.UUID
	if req.GetDeviceId() != "" {
		deviceID, err := parseUUID(req.GetDeviceId())
		if err != nil {
			return nil, err
		}
		device, err := s.svc.DeviceByID(ctx, deviceID)
		if err != nil {
			return nil, status.Error(codes.NotFound, "device not found")
		}
		if device.HiveID == nil {
			return nil, status.Error(codes.FailedPrecondition, "device is not bound to a hive")
		}
		hiveID = *device.HiveID
	} else if req.GetHiveId() != "" {
		var err error
		hiveID, err = parseUUID(req.GetHiveId())
		if err != nil {
			return nil, err
		}
	} else {
		return nil, status.Error(codes.InvalidArgument, "device_id or hive_id is required")
	}

	cfg, err := s.svc.HiveConfigByID(ctx, hiveID)
	if err != nil {
		return nil, status.Error(codes.NotFound, "hive config not found")
	}
	return configToProto(cfg), nil
}

func (s *Server) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.AuthResponse, error) {
	user, err := s.svc.RegisterUser(ctx, req.GetEmail(), req.GetPassword(), req.GetFullName())
	if err != nil {
		return nil, mapError(err)
	}
	token, err := s.sessions.CreateSession(ctx, user.ID)
	if err != nil {
		return nil, status.Error(codes.Internal, "create session")
	}
	return &pb.AuthResponse{Token: token, UserId: user.ID, Email: user.Email, FullName: user.FullName}, nil
}

func (s *Server) Login(ctx context.Context, req *pb.LoginRequest) (*pb.AuthResponse, error) {
	user, err := s.svc.LoginUser(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, mapError(err)
	}
	token, err := s.sessions.CreateSession(ctx, user.ID)
	if err != nil {
		return nil, status.Error(codes.Internal, "create session")
	}
	return &pb.AuthResponse{Token: token, UserId: user.ID, Email: user.Email, FullName: user.FullName}, nil
}

func (s *Server) CreateHive(ctx context.Context, req *pb.CreateHiveRequest) (*pb.Hive, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	hive, err := s.svc.CreateHive(ctx, userID, req.GetName(), req.GetLocation())
	if err != nil {
		return nil, mapError(err)
	}
	return hiveToProto(hive), nil
}

func (s *Server) ListHives(ctx context.Context, _ *pb.ListHivesRequest) (*pb.ListHivesResponse, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	hives, err := s.svc.ListHives(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	out := &pb.ListHivesResponse{}
	for _, h := range hives {
		out.Hives = append(out.Hives, hiveToProto(h))
	}
	return out, nil
}

func (s *Server) RegisterDevice(ctx context.Context, req *pb.RegisterDeviceRequest) (*pb.RegisterDeviceResponse, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	_ = userID
	device, token, err := s.svc.RegisterDevice(ctx, req.GetSerial(), req.GetToken(), req.GetType())
	if err != nil {
		return nil, mapError(err)
	}
	return &pb.RegisterDeviceResponse{Device: deviceToProto(device), Token: token}, nil
}

func (s *Server) BindDevice(ctx context.Context, req *pb.BindDeviceRequest) (*pb.Device, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	deviceID, err := parseUUID(req.GetDeviceId())
	if err != nil {
		return nil, err
	}
	hiveID, err := parseUUID(req.GetHiveId())
	if err != nil {
		return nil, err
	}
	device, err := s.svc.BindDevice(ctx, userID, deviceID, hiveID)
	if err != nil {
		return nil, mapError(err)
	}
	return deviceToProto(device), nil
}

func (s *Server) ListDevices(ctx context.Context, req *pb.ListDevicesRequest) (*pb.ListDevicesResponse, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	var devices []models.Device
	if req.GetHiveId() != "" {
		hiveID, err := parseUUID(req.GetHiveId())
		if err != nil {
			return nil, err
		}
		if err := s.svc.CheckHiveOwner(ctx, userID, hiveID); err != nil {
			return nil, mapError(err)
		}
		devices, err = s.svc.DevicesByHive(ctx, hiveID)
	} else {
		devices, err = s.svc.DevicesByUser(ctx, userID)
	}
	if err != nil {
		return nil, mapError(err)
	}
	out := &pb.ListDevicesResponse{}
	for _, d := range devices {
		out.Devices = append(out.Devices, deviceToProto(d))
	}
	return out, nil
}

func (s *Server) GetHiveConfig(ctx context.Context, req *pb.GetHiveConfigRequest) (*pb.HiveConfig, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	hiveID, err := parseUUID(req.GetHiveId())
	if err != nil {
		return nil, err
	}
	cfg, err := s.svc.GetHiveConfig(ctx, userID, hiveID)
	if err != nil {
		return nil, mapError(err)
	}
	return configToProto(cfg), nil
}

func (s *Server) UpdateHiveConfig(ctx context.Context, req *pb.UpdateHiveConfigRequest) (*pb.HiveConfig, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	hiveID, err := parseUUID(req.GetHiveId())
	if err != nil {
		return nil, err
	}
	cfg, err := s.svc.UpdateHiveConfig(ctx, userID, models.HiveConfig{
		HiveID:          hiveID,
		TempMinC:        req.GetTempMinC(),
		TempMaxC:        req.GetTempMaxC(),
		HumidityMinPct:  req.GetHumidityMinPct(),
		HumidityMaxPct:  req.GetHumidityMaxPct(),
		WeightDropKg:    req.GetWeightDropKg(),
		SendIntervalSec: int(req.GetSendIntervalSec()),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return configToProto(cfg), nil
}

func (s *Server) ListAlerts(ctx context.Context, req *pb.ListAlertsRequest) (*pb.ListAlertsResponse, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	hiveID, err := parseUUID(req.GetHiveId())
	if err != nil {
		return nil, err
	}
	alerts, err := s.svc.ListAlerts(ctx, userID, hiveID, int(req.GetLimit()))
	if err != nil {
		return nil, mapError(err)
	}
	out := &pb.ListAlertsResponse{}
	for _, a := range alerts {
		out.Alerts = append(out.Alerts, alertToProto(a))
	}
	return out, nil
}

func (s *Server) GetHiveState(ctx context.Context, req *pb.GetHiveStateRequest) (*pb.HiveState, error) {
	userID, err := s.Authenticate(ctx)
	if err != nil {
		return nil, err
	}
	hiveID, err := parseUUID(req.GetHiveId())
	if err != nil {
		return nil, err
	}
	snap, err := s.svc.GetHiveState(ctx, userID, hiveID)
	if err != nil {
		return nil, mapError(err)
	}
	out := &pb.HiveState{
		HiveId:    snap.HiveID.String(),
		UpdatedAt: snap.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if snap.TemperatureC != nil {
		out.TemperatureC = snap.TemperatureC
	}
	if snap.HumidityPct != nil {
		out.HumidityPct = snap.HumidityPct
	}
	if snap.WeightKg != nil {
		out.WeightKg = snap.WeightKg
	}
	return out, nil
}
